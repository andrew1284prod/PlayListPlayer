package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
)

type bbox struct{ X, Y, W, H int }

func (b *bbox) contains(x, y int) bool {
	return b != nil && x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H
}

type hoverTarget struct {
	Kind  string
	Index int
}

type discDrag struct {
	Angle    float64
	Total    float64
	Moved    bool
	StartPos float64
	Duration float64
}

type resTheme struct {
	c           ThemeColors
	fg          tcell.Color
	muted       tcell.Color
	accent      tcell.Color
	accent2     tcell.Color
	warn        tcell.Color
	record      tcell.Color
	recordDark  tcell.Color
	recordLight tcell.Color
	label       tcell.Color
	labelC      tcell.Color
	sheenC      tcell.Color
	bgDark      tcell.Color
	grad        []tcell.Color // 24 diagonal steps
}

type waveResult struct {
	Path string
	Raw  []float64
}
type dlResult struct {
	Kind  string
	Key   string
	Entry Entry
	Path  string
	Ctx   []Entry
	Idx   int
}

type App struct {
	conf                   Config
	lang                   string
	initialURL             string
	screenName             string // "player" | "settings"
	screen                 tcell.Screen
	theme                  resTheme
	engine                 *AudioEngine
	engineErr              string
	viz                    *Visualizer
	angle                  float64
	sphereYaw              float64
	statusMsg              string
	statusUntil            time.Time
	attempts               map[retryKey]int
	lastTitle              string
	smoothed               []float64
	peaks                  []float64
	hover                  *hoverTarget
	dragging               *discDrag
	waveDragging           bool
	volumeDragging         bool
	lastMouseBtns          tcell.ButtonMask
	seekBBox               *bbox
	btnPrev                *bbox
	btnPlay                *bbox
	btnNext                *bbox
	exitBBox               *bbox
	linkBBox               *bbox
	settingsBBox           *bbox
	recordBBox             *bbox
	waveformBBox           *bbox
	progressBBox           *bbox
	queueBBox              *bbox
	volumeBBox             *bbox
	setRowBBoxes           []*bbox
	setCatBBoxes           []*bbox
	setDialogOptionBBoxes  []*bbox
	settingsIndex          int
	settingsCat            int
	settingsDialog         *settingsDialog
	saveAt                 time.Time
	saveCount              int
	saveErr                string
	showHelp               bool
	showLink               bool
	linkBuffer             []rune
	linkMode               string
	linkErr                string
	linkLaunchBBox         *bbox
	linkChoiceVideoBBox    *bbox
	linkChoicePlaylistBBox *bbox
	singleMode             bool
	singlePending          bool
	showLog                bool
	logScroll              int
	logs                   []string
	focused                bool
	vizBars                []int
	vizLevels              []float64
	vizSource              string
	logFile                *os.File
	// browse/playback state
	queue            []Entry
	queueHistory     []Entry
	mode             string
	listContext      []Entry
	contextIndex     int
	current          *Entry
	mpdPlaylist      []Entry
	plAt             time.Time
	plPos            int
	plHasPos         bool
	plRunning        bool
	queueCursor      int
	queueScroll      int
	waveformRaw      []float64
	waveformFor      string
	waveCacheKey     string
	waveCache        []int
	mutePrev         *int
	initialPlayed    bool
	eofHandledAt     time.Time
	dlMu             sync.Mutex
	dlCond           *sync.Cond
	dlJobs           []*dlJob
	dlActive         string
	dlActivePriority int
	dlActiveKind     string
	dlCancel         context.CancelFunc
	dlActiveJobs     map[string]*dlActiveState
	downloads        []*dlItem
	shuffleOrder     []int
	waveCh           chan waveResult
	dlCh             chan dlResult
	expandCh         chan expandResult
	metaCh           chan videoMeta
	metaPending      map[string]bool
	videoTitles      map[string]videoMeta
	plCh             chan []Entry
	lastClickIdx     int
	lastClickAt      time.Time
	quitRequested    bool
	w, h             int
	gradCacheKey     string
}

type retryKey struct {
	Pos  int
	Path string
}

var playModes = []string{"list", "loop", "shuffle", "stop", "queue"}

func NewApp(conf Config, initialURL string, startSettings bool) *App {
	a := &App{
		conf: conf, lang: conf.Lang, initialURL: initialURL,
		screenName: "player", viz: NewVisualizer(), angle: 0.7, sphereYaw: 0.5,
		attempts: map[retryKey]int{}, smoothed: make([]float64, nBands), peaks: make([]float64, nBands),
		mode: "list", waveCh: make(chan waveResult, 4),
		dlCh: make(chan dlResult, 8), expandCh: make(chan expandResult, 4),
		metaCh: make(chan videoMeta, 8), metaPending: map[string]bool{}, videoTitles: map[string]videoMeta{},
		plCh: make(chan []Entry, 4), plPos: -1,
		focused: true, vizSource: "demo", dlActivePriority: -1,
	}
	a.dlCond = sync.NewCond(&a.dlMu)
	for i := 0; i < 4; i++ {
		go a.dlWorker()
	}
	if startSettings {
		a.screenName = "settings"
	}
	a.setupTheme(conf.Theme)
	// log file (truncated per launch, like reference)
	logDir := filepath.Join(cacheDir(), "logs")
	if os.MkdirAll(logDir, 0o755) == nil {
		if f, err := os.OpenFile(filepath.Join(logDir, "console.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
			a.logFile = f
		}
	}
	a.restoreSnapshot()
	a.log("start " + BuildName)
	return a
}

func (a *App) t(key string) string { return tr(a.lang, key) }

func (a *App) log(msg string) {
	line := fmt.Sprintf("%s %s", time.Now().Format("15:04:05"), msg)
	a.logs = append(a.logs, line)
	if len(a.logs) > 800 {
		a.logs = a.logs[len(a.logs)-800:]
	}
	if a.logFile != nil {
		_, _ = a.logFile.WriteString(line + "\n")
	}
}

func (a *App) setStatus(msg string, secs int) {
	a.statusMsg = msg
	a.statusUntil = time.Now().Add(time.Duration(secs) * time.Second)
}

func (a *App) save() {
	_ = a.conf.save()
	a.setStatus(a.t("saved"), 3)
}

func hexColor(h string) tcell.Color {
	r, g, b := parseHex(h)
	return tcell.NewRGBColor(int32(r), int32(g), int32(b))
}

func (a *App) setupTheme(name string) { a.setupThemeFor(name, a.conf.AccentOverride) }

func (a *App) setupThemeFor(name string, override string) {
	c := themeColors(name)
	if ov, ok := accentOverrides[override]; ok {
		c.Accent, c.Accent2 = ov[0], ov[1]
	}
	rt := resTheme{
		c: c, fg: hexColor(c.Fg), muted: hexColor(c.Muted), accent: hexColor(c.Accent),
		accent2: hexColor(c.Accent2), warn: hexColor(c.Warn), record: hexColor(c.Record),
		recordLight: hexColor(c.RecordLight), label: hexColor(c.Label), bgDark: hexColor(c.Bg),
	}
	rt.recordDark = hexColor(mixHex(c.Record, c.Fg, 0.28))
	rt.labelC = hexColor(mixHex(c.Accent, c.Bg, 0.35))
	rt.sheenC = hexColor(mixHex(c.RecordLight, "#ffffff", 0.45))
	steps := 24
	mid := mixHex(c.Bg, c.Accent, 0.18)
	rt.grad = make([]tcell.Color, steps)
	for i := 0; i < steps; i++ {
		t := float64(i) / float64(steps-1)
		var g string
		if t < 0.5 {
			g = mixHex(c.Bg, mid, t*2)
		} else {
			g = mixHex(mid, c.Bg2, (t-0.5)*2)
		}
		rt.grad[i] = hexColor(g)
	}
	a.theme = rt
}

func (a *App) gradColor(x, y int) tcell.Color {
	if a.conf.GradStyle == "none" || len(a.theme.grad) == 0 {
		return a.theme.bgDark
	}
	steps := len(a.theme.grad)
	var idx int
	if a.conf.GradStyle == "vertical" {
		idx = y * steps / maxInt(1, a.h)
	} else {
		idx = (x + y) * steps / maxInt(1, a.w+a.h)
	}
	if idx >= steps {
		idx = steps - 1
	}
	if idx < 0 {
		idx = 0
	}
	return a.theme.grad[idx]
}

func (a *App) cell(x, y int, ch rune, fg tcell.Color, bold bool) {
	a.cellBg(x, y, ch, fg, a.gradColor(x, y), bold)
}

func (a *App) cellBg(x, y int, ch rune, fg, bg tcell.Color, bold bool) {
	if x < 0 || y < 0 || x >= a.w || y >= a.h {
		return
	}
	style := tcell.StyleDefault.Foreground(fg).Background(bg)
	if bold {
		style = style.Bold(true)
	}
	a.screen.SetCell(x, y, style, ch)
}

func runeLen(s string) int { return len([]rune(s)) }

func (a *App) text(x, y int, s string, fg tcell.Color, bold bool) {
	for _, r := range s {
		a.cell(x, y, r, fg, bold)
		x++
	}
}

func (a *App) textMax(x, y int, s string, fg tcell.Color, bold bool, maxW int) {
	if maxW <= 0 {
		return
	}
	r := []rune(s)
	if len(r) > maxW {
		if maxW == 1 {
			r = []rune("…")
		} else {
			r = append(r[:maxW-1], '…')
		}
	}
	for i, ch := range r {
		a.cell(x+i, y, ch, fg, bold)
	}
}

func (a *App) textCenter(y int, s string, fg tcell.Color, bold bool, maxW int) {
	r := []rune(s)
	if len(r) > maxW {
		if maxW <= 1 {
			r = []rune("…")
		} else {
			r = append(r[:maxW-1], '…')
		}
	}
	x := (a.w - len(r)) / 2
	if x < 0 {
		x = 0
	}
	for i, ch := range r {
		a.cell(x+i, y, ch, fg, bold)
	}
}

func (a *App) zoneColor(zone int) tcell.Color {
	switch zone {
	case zoneDark:
		return a.theme.recordDark
	case zoneLight, zoneSphere:
		return a.theme.recordLight
	case zoneLabel:
		return a.theme.labelC
	case zoneSheen:
		return a.theme.sheenC
	case zoneMarker:
		return a.theme.accent2
	case zoneHole:
		return a.theme.fg
	}
	return a.theme.fg
}

type snapshotData struct {
	Queue        []Entry `json:"queue"`
	QueueHistory []Entry `json:"queue_history"`
	Mode         string  `json:"mode"`
	Volume       int     `json:"volume"`
	Current      string  `json:"current"`
}

func (a *App) snapshotPath() string { return filepath.Join(cacheDir(), "snapshot.json") }

func (a *App) restoreSnapshot() {
	if !a.conf.RestoreSession {
		return
	}
	path := a.snapshotPath()
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_ = os.Remove(path)
	var s snapshotData
	if json.Unmarshal(data, &s) != nil {
		return
	}
	for _, e := range s.Queue {
		if e.Path != "" {
			a.queue = append(a.queue, e)
		}
	}
	for _, e := range s.QueueHistory {
		if e.Path != "" {
			a.queueHistory = append(a.queueHistory, e)
		}
	}
	if contains(playModes, s.Mode) {
		a.mode = s.Mode
	}
}

func (a *App) saveSnapshot() {
	cur := ""
	if a.current != nil {
		cur = a.current.Path
	}
	data, err := json.Marshal(snapshotData{Queue: a.queue, QueueHistory: a.queueHistory,
		Mode: a.mode, Volume: a.conf.Volume, Current: cur})
	if err != nil {
		return
	}
	if os.MkdirAll(cacheDir(), 0o755) != nil {
		return
	}
	tmp := a.snapshotPath() + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		_ = os.Rename(tmp, a.snapshotPath())
	}
}

// ---------- engine glue ----------

func (a *App) ensureEngine() bool {
	if a.engine != nil && a.engine.started {
		return true
	}
	if a.engineErr != "" {
		return false
	}
	a.engine = NewEngine(&a.conf)
	if err := a.engine.Start(""); err != nil {
		a.engineErr = err.Error()
		a.log("engine error: " + err.Error())
		return false
	}
	a.viz.Start()
	a.log("audio engine started (" + a.engine.SinkInfo() + ")")
	if !a.initialPlayed {
		a.initialPlayed = true
		a.initialPlay()
	}
	return true
}

func (a *App) initialPlay() {
	url := strings.TrimSpace(a.initialURL)
	if url == "" {
		return
	}
	target, kind, single := resolveLink(url, a.conf.LinkMode)
	if target == "" || kind == "" {
		return
	}
	a.startLinkTarget(target, kind, single)
}

func (a *App) startLinkTarget(target, kind string, single bool) {
	switch kind {
	case "dir":
		a.singleMode = false
		a.singlePending = false
		entries := scanMusicDirs([]string{target})
		if len(entries) > 0 {
			a.playEntry(entries[0], entries, 0)
		}
	case "m3u":
		a.singleMode = false
		a.singlePending = false
		parsed := parseM3U(expandUser(target))
		if len(parsed) > 0 {
			a.playEntry(parsed[0], parsed, 0)
			return
		}
		e := makeEntry("ytplaylist", expandUser(target),
			strings.TrimSuffix(filepath.Base(target), filepath.Ext(target)), "", nil)
		a.playEntry(e, []Entry{e}, 0)
	case "ytplaylist":
		a.singleMode = false
		a.singlePending = false
		e := makeEntry("ytplaylist", target, target, "", nil)
		a.playEntry(e, []Entry{e}, 0)
	case "ytvideo":
		a.singleMode = single
		a.singlePending = single
		e := makeEntry("ytvideo", target, target, "", nil)
		a.playEntry(e, []Entry{e}, 0)
	default:
		a.singleMode = false
		a.singlePending = false
		target = expandUser(target)
		title := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
		e := makeEntry("local", target, title, "", nil)
		a.playEntry(e, []Entry{e}, 0)
	}
}

func (a *App) playEntry(entry Entry, context []Entry, idx int) bool {
	if !a.ensureEngine() {
		return false
	}
	e := entry
	a.current = new(Entry)
	*a.current = e
	if context != nil {
		a.listContext = append([]Entry{}, context...)
		for i := range a.listContext {
			if vm, ok := a.videoTitles[entryKey(a.listContext[i])]; ok {
				applyVideoMetaEntry(&a.listContext[i], vm)
			}
		}
		a.contextIndex = idx
		a.queueCursor = idx
		a.shuffleOrder = nil
	}
	a.waveformRaw = nil
	a.waveformFor = ""
	// Do not reset eofHandledAt here: the next entry may need an async
	// download before the engine loads it, and the old end-of-file timestamp is
	// still in the engine state until that load. Leaving it marked handled
	// prevents checkEof from advancing again on every tick while downloading.
	if e.Kind == "ytplaylist" {
		if len(context) > 0 && context[0].Kind != "ytplaylist" {
			// already expanded (local .m3u): start from the first parsed entry
			a.playEntry(context[0], context, 0)
			return true
		}
		if strings.HasSuffix(strings.ToLower(e.URL), ".m3u") {
			if parsed := parseM3U(expandUser(e.URL)); len(parsed) > 0 {
				a.playEntry(parsed[0], parsed, 0)
				return true
			}
		}
		a.setStatus(a.t("loading")+" "+e.Title, 8)
		a.log("expanding playlist: " + e.URL)
		a.dlStart("playlist:"+e.URL, e.Title, "playlist")
		go func(u string) {
			entries, err := expandPlaylist(u)
			a.expandCh <- expandResult{URL: u, Entries: entries, Err: err}
		}(e.URL)
		return true
	}
	if e.Kind == "ytvideo" {
		// Download the track to tmp first, then play the ready local file.
		vid := entryVideoID(e)
		if vid == "" {
			vid = shaStr(e.URL)[:12]
		}
		if vm, ok := a.videoTitles[vid]; ok {
			a.applyVideoMeta(vm)
			if a.current != nil {
				e = *a.current
			}
		} else if needsTitle(e.Title) {
			a.startVideoMeta(vid, cleanWatchURL(e))
		}
		dest := tmpDir()
		if a.conf.CacheStreams {
			if cached := a.cachedStreamPath(e); cached != "" {
				local := e
				local.Kind = "local"
				local.Path = cached
				local.URL = cached
				if local.ID == "" {
					local.ID = vid
				}
				a.current = new(Entry)
				*a.current = local
				if a.singleMode {
					a.singlePending = false
				}
				a.loadEntryNow(local)
				a.maybePrefetch()
				return true
			}
		}
		a.setStatus(a.t("downloading")+" "+e.Title, 6)
		a.log("downloading to tmp: " + e.Title)
		a.dlStart(vid, e.Title, "track")
		// Switching to a track that still has to download must silence the
		// previous one right away; it must not keep playing (or hit its EOF
		// and advance past the new track) while we wait for the download.
		if a.engine != nil && a.engine.started {
			a.engine.StopPlayback()
		}
		_ = os.MkdirAll(dest, 0o755)
		a.enqueueDownload(&dlJob{
			Kind: "cache", Key: vid, Entry: e, Dest: dest,
			Template: filepath.Join(dest, vid+".%(ext)s"),
			Format:   a.conf.AudioFormat, Ctx: context, Idx: idx, Priority: 0,
		})
		return true
	}
	a.loadEntryNow(e)
	return true
}

// nextUpEntry returns the entry advance() would play next: the head of
// the user queue first, then whatever the current mode dictates for the
// context list (shuffle order included).
func (a *App) nextUpEntry() (Entry, bool) {
	if len(a.queue) > 0 {
		return a.queue[0], true
	}
	if a.mode == "stop" {
		return Entry{}, false
	}
	nidx := a.nextContextIndex()
	if nidx < 0 {
		return Entry{}, false
	}
	return a.listContext[nidx], true
}

// maybePrefetch starts downloading the next tracks in the background
// when the prefetch setting is on. It uses the same order computation as
// playback advance (queue, mode, shuffle order) and prefetches up to
// ParallelDownloads tracks.
func (a *App) maybePrefetch() {
	if !a.conf.Prefetch {
		return
	}
	limit := a.conf.ParallelDownloads
	if limit < 1 {
		limit = 1
	}
	if limit > 4 {
		limit = 4
	}
	targets := a.prefetchTargets(limit)
	for _, ne := range targets {
		vid := entryVideoID(ne)
		if vid == "" {
			vid = shaStr(ne.URL)[:12]
		}
		if a.cachedStreamPath(ne) != "" {
			continue
		}
		if a.dlIsActive(vid) {
			continue
		}
		dest := tmpDir()
		a.dlStart(vid, ne.Title, "track")
		_ = os.MkdirAll(dest, 0o755)
		a.enqueueDownload(&dlJob{
			Kind: "prefetch", Key: vid, Entry: ne, Dest: dest,
			Template: filepath.Join(dest, vid+".%(ext)s"),
			Format:   a.conf.AudioFormat, Priority: 1,
		})
	}
}

func (a *App) prefetchTargets(limit int) []Entry {
	out := []Entry{}
	seen := map[string]bool{}
	add := func(e Entry) {
		if len(out) >= limit || e.Kind != "ytvideo" {
			return
		}
		vid := entryVideoID(e)
		if vid == "" {
			vid = e.URL
		}
		if seen[vid] {
			return
		}
		seen[vid] = true
		out = append(out, e)
	}
	for _, e := range a.queue {
		add(e)
		if len(out) >= limit {
			return out
		}
	}
	n := len(a.listContext)
	if n == 0 || a.mode == "stop" {
		return out
	}
	switch a.mode {
	case "loop":
		for i := 0; i < n && len(out) < limit; i++ {
			add(a.listContext[(a.contextIndex+1+i)%n])
		}
	case "shuffle":
		if n > 1 {
			ord := a.orderForContext()
			pos := indexOfInt(ord, a.contextIndex)
			if pos < 0 {
				ord = shuffledIndices(n, a.contextIndex)
				a.shuffleOrder = ord
				pos = 0
			}
			for i := 1; i < n && len(out) < limit; i++ {
				add(a.listContext[ord[(pos+i)%n]])
			}
		}
	default:
		for i := a.contextIndex + 1; i < n && len(out) < limit; i++ {
			add(a.listContext[i])
		}
	}
	return out
}

func shuffledIndices(n, first int) []int {
	if first < 0 || first >= n {
		first = 0
	}
	rest := []int{}
	for i := 0; i < n; i++ {
		if i != first {
			rest = append(rest, i)
		}
	}
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	r.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	return append([]int{first}, rest...)
}

func (a *App) orderForContext() []int {
	n := len(a.listContext)
	if n == 0 {
		return nil
	}
	if len(a.shuffleOrder) != n {
		a.shuffleOrder = shuffledIndices(n, a.contextIndex)
	}
	return a.shuffleOrder
}

func indexOfInt(list []int, v int) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

// nextContextIndex is the single source of truth for what plays next
// inside listContext, shared by advance(), doNext() and prefetch.
func (a *App) nextContextIndex() int {
	n := len(a.listContext)
	if n == 0 {
		return -1
	}
	idx := a.contextIndex
	switch a.mode {
	case "loop":
		return (idx + 1) % n
	case "shuffle":
		if n == 1 {
			return idx
		}
		ord := a.orderForContext()
		pos := indexOfInt(ord, idx)
		if pos < 0 {
			a.shuffleOrder = shuffledIndices(n, idx)
			return a.shuffleOrder[1]
		}
		if pos+1 < len(ord) {
			return ord[pos+1]
		}
		a.shuffleOrder = shuffledIndices(n, idx)
		return a.shuffleOrder[1]
	default:
		if idx+1 >= n {
			return -1
		}
		return idx + 1
	}
}

func (a *App) prevContextIndex() int {
	n := len(a.listContext)
	if n == 0 {
		return -1
	}
	idx := a.contextIndex
	switch a.mode {
	case "loop":
		return (idx - 1 + n) % n
	case "shuffle":
		if n == 1 {
			return idx
		}
		ord := a.orderForContext()
		pos := indexOfInt(ord, idx)
		if pos <= 0 {
			return idx
		}
		return ord[pos-1]
	default:
		if idx <= 0 {
			return idx
		}
		return idx - 1
	}
}

// sameEntry reports whether two entries are the same track, across the
// ytvideo -> downloaded-local transformation (ID wins over paths;
// downloaded files are named <videoid>.<ext> in tmp).
func sameEntry(a, b Entry) bool {
	if a.ID != "" && b.ID != "" && a.ID == b.ID {
		return true
	}
	ia, ib := entryVideoID(a), entryVideoID(b)
	if ia != "" && ia == ib {
		return true
	}
	fileStem := func(p string) string {
		return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	}
	if ia != "" && fileStem(b.Path) == ia {
		return true
	}
	if ib != "" && fileStem(a.Path) == ib {
		return true
	}
	return a.Path != "" && a.Path == b.Path
}

func entryVideoID(e Entry) string {
	if e.ID != "" {
		return e.ID
	}
	if i := strings.Index(e.URL, "watch?v="); i >= 0 {
		rest := e.URL[i+8:]
		end := len(rest)
		for j, r := range rest {
			if r == '&' || r == '?' || r == '#' {
				end = j
				break
			}
		}
		return rest[:end]
	}
	return ""
}

func (a *App) cachedStreamPath(e Entry) string {
	dir := tmpDir()
	vid := entryVideoID(e)
	if vid == "" {
		return ""
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, ent := range ents {
		name := ent.Name()
		if !strings.HasPrefix(name, vid+".") || strings.Contains(name, ".part.") || strings.HasSuffix(name, ".part") {
			continue
		}
		full := filepath.Join(dir, name)
		if verifyAudioFile(full, e.Duration) {
			return full
		}
	}
	return ""
}

func (a *App) loadEntryNow(entry Entry) {
	e := a.engine
	e.Load(entry.URL)
	if entry.URL == "" {
		e.Load(entry.Path)
	}
	e.Command(2*time.Second, "set_property", "loop-playlist", "no")
	a.log(fmt.Sprintf("play: %s [%s]", entry.Title, entry.Kind))
	if entry.Kind == "local" {
		if entry.Duration == nil && a.current != nil {
			probeEntry(a.current)
			entry = *a.current
		}
		a.startWaveform(entry)
	}
	a.saveSnapshot()
}

func (a *App) startWaveform(entry Entry) {
	if entry.Kind != "local" || a.waveformFor == entry.Path {
		return
	}
	a.waveformFor = entry.Path
	go func(p string) {
		raw := computeWaveformRaw(p)
		a.waveCh <- waveResult{Path: p, Raw: raw}
	}(entry.Path)
}

func needsTitle(title string) bool {
	t := strings.TrimSpace(title)
	return t == "" || strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://")
}

func entryKey(e Entry) string {
	if e.Kind != "ytvideo" && e.ID == "" {
		return ""
	}
	if e.ID != "" {
		return e.ID
	}
	if vid := entryVideoID(e); vid != "" {
		return vid
	}
	if e.URL != "" {
		return shaStr(e.URL)[:12]
	}
	return ""
}

func applyVideoMetaEntry(e *Entry, vm videoMeta) {
	if vm.Title != "" && needsTitle(e.Title) {
		e.Title = vm.Title
	}
	if vm.Artist != "" && e.Artist == "" {
		e.Artist = vm.Artist
	}
	if vm.Duration > 0 && e.Duration == nil {
		d := vm.Duration
		e.Duration = &d
	}
}

func (a *App) applyVideoMeta(vm videoMeta) {
	if vm.Key == "" || vm.Title == "" {
		return
	}
	if a.videoTitles == nil {
		a.videoTitles = map[string]videoMeta{}
	}
	a.videoTitles[vm.Key] = vm
	a.dlSetTitle(vm.Key, vm.Title)
	if a.current != nil && entryKey(*a.current) == vm.Key {
		applyVideoMetaEntry(a.current, vm)
	}
	for i := range a.listContext {
		if entryKey(a.listContext[i]) == vm.Key {
			applyVideoMetaEntry(&a.listContext[i], vm)
		}
	}
	for i := range a.queue {
		if entryKey(a.queue[i]) == vm.Key {
			applyVideoMetaEntry(&a.queue[i], vm)
		}
	}
	a.saveSnapshot()
}

func (a *App) startVideoMeta(key, url string) {
	if key == "" || url == "" || a.metaPending[key] {
		return
	}
	a.metaPending[key] = true
	go func() {
		vm := videoMeta{Key: key, URL: url}
		if m, err := fetchVideoMeta(url); err == nil {
			vm.Title = m.Title
			vm.Artist = m.Artist
			vm.Duration = m.Duration
		} else {
			vm.Err = err.Error()
		}
		a.metaCh <- vm
	}()
}

func (a *App) processJobs() {
	for {
		select {
		case ex := <-a.expandCh:
			a.dlFinish("playlist:"+ex.URL, ex.Err == nil, "")
			if ex.Err != nil {
				a.setStatus(a.t("playlist_failed")+": "+ex.Err.Error(), 8)
				a.log("playlist expand failed: " + ex.Err.Error())
				continue
			}
			a.log(fmt.Sprintf("playlist expanded: %d tracks", len(ex.Entries)))
			if a.conf.Shuffle {
				a.mode = "shuffle"
			} else if a.conf.Loop {
				a.mode = "loop"
			}
			a.playEntry(ex.Entries[0], ex.Entries, 0)
		case pl := <-a.plCh:
			a.plRunning = false
			if len(pl) > 0 {
				a.mpdPlaylist = pl
			}
		case wr := <-a.waveCh:
			if a.current != nil && wr.Path == a.current.Path {
				a.waveformRaw = wr.Raw
			}
		case vm := <-a.metaCh:
			delete(a.metaPending, vm.Key)
			if vm.Title != "" {
				a.applyVideoMeta(vm)
				a.log("video title: " + vm.Title)
			} else {
				a.log("video metadata failed: " + vm.Err)
			}
		case dl := <-a.dlCh:
			a.dlFinish(dl.Key, dl.Path != "", dl.Path)
			if dl.Path != "" {
				a.enforceCacheLimit()
			}
			if vm, ok := a.videoTitles[dl.Key]; ok {
				applyVideoMetaEntry(&dl.Entry, vm)
				for i := range dl.Ctx {
					if entryKey(dl.Ctx[i]) == dl.Key {
						applyVideoMetaEntry(&dl.Ctx[i], vm)
					}
				}
			}
			if dl.Kind == "cache" {
				if dl.Path != "" {
					local := dl.Entry
					local.Kind = "local"
					local.Path = dl.Path
					local.URL = dl.Path
					if local.ID == "" {
						local.ID = dl.Key
					}
					if a.singleMode {
						a.singlePending = false
					}
					a.playEntry(local, dl.Ctx, dl.Idx)
					a.maybePrefetch()
				} else {
					a.current = &dl.Entry
					a.setStatus(a.t("download_failed")+": "+dl.Entry.Title, 6)
					a.log("download failed: " + dl.Entry.Title)
					if len(a.listContext) > 0 {
						a.advance(false)
					}
				}
			} else if dl.Kind == "prefetch" {
				if dl.Path != "" {
					a.log("prefetched: " + dl.Entry.Title)
				} else {
					a.log("prefetch failed: " + dl.Entry.Title)
				}
			} else if dl.Kind == "save" {
				if dl.Path != "" {
					a.setStatus(a.t("saved_to")+" "+dl.Path, 6)
					a.log("saved stream: " + dl.Path)
				} else {
					a.setStatus(a.t("download_failed"), 5)
					a.log("stream save failed")
				}
			}
		default:
			return
		}
	}
}

func (a *App) refreshPlaylist(force bool) {
	if a.engine == nil || !a.engine.started {
		return
	}
	// The engine has no internal playlist mirror; tracks play one local file
	// at a time and the context list is managed here.
	if a.current == nil || a.current.Kind != "ytplaylist" {
		return
	}
	st := a.engine.Snapshot()
	now := time.Now()
	if st.HasPos && st.PlaylistPos != a.plPos {
		a.plPos = st.PlaylistPos
		a.queueCursor = st.PlaylistPos
	}
	if !force && now.Sub(a.plAt) < 3*time.Second {
		return
	}
	if a.plRunning {
		return
	}
	a.plAt = now
	a.plRunning = true
	go func() {
		raw := a.engine.GetPlaylist()
		out := make([]Entry, 0, len(raw))
		for _, e := range raw {
			out = append(out, Entry{Kind: "mpd", Path: e.Filename, URL: e.Filename,
				Title: e.Title, ID: e.ID})
		}
		a.plCh <- out
	}()
}

func (a *App) displayQueue() []Entry {
	if a.isMpdManaged() && len(a.mpdPlaylist) > 0 {
		return a.mpdPlaylist
	}
	if len(a.listContext) > 0 {
		return a.listContext
	}
	if len(a.queue) > 0 {
		return a.queue
	}
	if len(a.mpdPlaylist) > 0 {
		return a.mpdPlaylist
	}
	if a.current != nil {
		return []Entry{*a.current}
	}
	return nil
}

func (a *App) isMpdManaged() bool {
	if a.current == nil {
		return false
	}
	return a.current.Kind == "ytplaylist" && a.engine != nil && a.engine.Snapshot().PlaylistCount > 1
}

func (a *App) advance(manual bool) {
	if !a.ensureEngine() {
		return
	}
	if a.mode == "stop" && !manual {
		a.setStatus(a.t("state_pause"), 3)
		a.engine.StopPlayback()
		return
	}
	if len(a.queue) > 0 {
		nxt := a.queue[0]
		a.queue = a.queue[1:]
		a.queueHistory = append(a.queueHistory, nxt)
		a.playEntry(nxt, nil, 0)
		a.saveSnapshot()
		return
	}
	if a.isMpdManaged() {
		a.engine.Next()
		return
	}
	if len(a.listContext) > 0 {
		if a.mode == "queue" {
			if len(a.queueHistory) > 0 {
				a.queue = append([]Entry{}, a.queueHistory...)
				a.queueHistory = nil
				nxt := a.queue[0]
				a.queue = a.queue[1:]
				a.queueHistory = append(a.queueHistory, nxt)
				a.playEntry(nxt, nil, 0)
				a.saveSnapshot()
			}
			return
		}
		nidx := a.nextContextIndex()
		if nidx < 0 {
			a.setStatus("end of list", 4)
			a.engine.StopPlayback()
			return
		}
		a.playEntry(a.listContext[nidx], a.listContext, nidx)
		return
	}
	a.engine.Next()
}

func (a *App) doNext() {
	if !a.ensureEngine() {
		return
	}
	if len(a.queue) > 0 {
		a.advance(true)
		return
	}
	if a.isMpdManaged() || len(a.listContext) == 0 {
		a.engine.Next()
		return
	}
	idx := a.nextContextIndex()
	if idx < 0 {
		return
	}
	a.playEntry(a.listContext[idx], a.listContext, idx)
}

func (a *App) doPrev() {
	if !a.ensureEngine() {
		return
	}
	if a.isMpdManaged() || len(a.listContext) == 0 {
		a.engine.Prev()
		return
	}
	idx := a.prevContextIndex()
	if idx < 0 {
		return
	}
	a.playEntry(a.listContext[idx], a.listContext, idx)
}

func (a *App) checkWatchdog() {
	if a.engine == nil || !a.engine.started {
		return
	}
	reason := a.engine.RetryReason(time.Now())
	if reason == "" {
		return
	}
	st := a.engine.Snapshot()
	curPath := ""
	if a.current != nil {
		curPath = a.current.Path
	}
	key := retryKey{Pos: st.PlaylistPos, Path: st.Path}
	if curPath != "" {
		key.Path = curPath
	}
	n := a.attempts[key]
	title := curPath
	if a.current != nil {
		title = a.current.Title
	}
	// A tmp file that does not verify is truncated/corrupt: reloading it
	// only stalls there. Drop it and download the track again instead.
	if a.current != nil && a.current.Kind == "local" && a.current.Path != "" &&
		strings.HasPrefix(filepath.Clean(a.current.Path), filepath.Clean(tmpDir())) &&
		!verifyAudioFile(a.current.Path, a.current.Duration) {
		bad := *a.current
		_ = os.Remove(bad.Path)
		a.log("removing corrupt tmp file: " + bad.Path)
		a.setStatus(a.t("download_failed")+": "+bad.Title, 6)
		delete(a.attempts, key)
		yt := bad
		yt.Kind = "ytvideo"
		yt.URL = cleanWatchURL(bad)
		yt.Path = yt.URL
		a.playEntry(yt, a.listContext, a.contextIndex)
		return
	}
	if n >= 2 {
		a.log(fmt.Sprintf("retry gave up (%s): %s", reason, title))
		a.setStatus(reason+": skip", 4)
		delete(a.attempts, key)
		if a.isMpdManaged() {
			a.engine.Next()
		} else {
			a.advance(false)
		}
		return
	}
	a.attempts[key] = n + 1
	a.setStatus(fmt.Sprintf("%s (%d/2): %s", a.t("retrying"), n+1, reason), 5)
	a.log(fmt.Sprintf("retry %d/2 (%s): %s", n+1, reason, title))
	a.engine.ReloadCurrent()
}

func (a *App) checkEof() {
	if a.engine == nil || !a.engine.started {
		return
	}
	loadAt, eofAt, maxPos := a.engine.LoadTimes()
	if eofAt.IsZero() || eofAt.Before(loadAt) || eofAt.Equal(a.eofHandledAt) {
		return
	}
	if a.engine.RetryReason(time.Now()) != "" {
		return
	}
	if a.isMpdManaged() {
		return
	}
	st := a.engine.Snapshot()
	if maxPos < 1.0 && st.Duration > 0 {
		return
	}
	a.eofHandledAt = eofAt
	a.advance(false)
}

func (a *App) notifyTitle(title string) {
	if !a.conf.AllowNotifications || title == "" || title == a.lastTitle {
		return
	}
	a.lastTitle = title
	if _, err := exec.LookPath("notify-send"); err == nil {
		cmd := exec.Command("notify-send", "-i", "audio-speakers", "Playlist Player",
			"Playing: "+title)
		cmd.Env = cleanHelperEnv()
		_ = cmd.Start()
	}
}

func (a *App) saveStream() {
	entry := a.current
	if entry == nil {
		return
	}
	if entry.Kind == "local" || entry.Kind == "ytplaylist" || entry.Kind == "mpd" && !strings.HasPrefix(entry.Path, "http") {
		a.setStatus(a.t("already_local"), 3)
		return
	}
	target := *entry
	dest := expandUser(a.conf.LocalMusicDirs[0])
	a.setStatus(a.t("downloading")+" "+target.Title, 8)
	key := "save:" + entryVideoID(target)
	if key == "save:" {
		key = "save:" + shaStr(target.URL)[:12]
	}
	a.dlStart(key, target.Title, "track")
	_ = os.MkdirAll(dest, 0o755)
	a.enqueueDownload(&dlJob{
		Kind: "save", Key: key, Entry: target, Dest: dest,
		Format: a.conf.AudioFormat, Priority: 0,
	})
}
