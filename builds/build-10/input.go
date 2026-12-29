package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"
)

type setRow struct {
	Key, Label, Kind, Value string
}

func (a *App) settingsRowsFor(conf *Config) []setRow {
	onoff := func(b bool) string {
		if b {
			return a.t("on")
		}
		return a.t("off")
	}
	return []setRow{
		{"url", a.t("url"), "text", clipStr(conf.PlaylistURL, 60)},
		{"audio_format", a.t("audio_format"), "cycle", conf.AudioFormat},
		{"volume", a.t("volume"), "slider", fmt.Sprintf("%d%%", conf.Volume)},
		{"shuffle", a.t("shuffle"), "toggle", onoff(conf.Shuffle)},
		{"loop", a.t("loop"), "toggle", onoff(conf.Loop)},
		{"prefetch", a.t("prefetch"), "toggle", onoff(conf.Prefetch)},
		{"loudnorm", a.t("loudnorm"), "toggle", onoff(conf.Loudnorm)},
		{"allow_notifications", a.t("notifications"), "toggle", onoff(conf.AllowNotifications)},
		{"cache_streams", a.t("cache_streams"), "toggle", onoff(conf.CacheStreams)},
		{"waveform_smooth", a.t("wave_smooth"), "toggle", onoff(conf.WaveformSmooth)},
		{"restore_session", a.t("restore_session"), "toggle", onoff(conf.RestoreSession)},
		{"theme", a.t("theme"), "cycle", conf.Theme},
		{"accent_override", a.t("accent_override"), "cycle", conf.AccentOverride},
		{"artwork", a.t("artwork"), "cycle", conf.Artwork},
		{"viz_style", a.t("viz_style"), "cycle", conf.VizStyle},
		{"disc_style", a.t("disc_style"), "cycle", conf.DiscStyle},
		{"disc_scale", a.t("disc_scale"), "slider", fmt.Sprintf("%d%%", int(conf.DiscScale*100))},
		{"spin_period_sec", a.t("spin"), "slider", fmt.Sprintf("%ds", int(conf.SpinPeriodSec+0.5))},
		{"wheel_seek_sec", a.t("wheel_seek_sec"), "slider", fmt.Sprintf("%ds", int(conf.WheelSeekSec+0.5))},
		{"grad_style", a.t("grad_style"), "cycle", conf.GradStyle},
		{"border_style", a.t("border_style"), "cycle", conf.BorderStyle},
		{"language", a.t("language"), "cycle", langName(a.lang)},
		{"reset", a.t("reset"), "action", "⟲"},
		{"uninstall", a.t("uninstall"), "action", "⌫"},
		{"back", a.t("back"), "action", "↵"},
	}
}

func langName(l string) string {
	if l == "ru" {
		return "Русский"
	}
	return "English"
}

func clipStr(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

func (a *App) applyRuntimeConf() {
	if a.engine == nil || !a.engine.started {
		return
	}
	a.engine.Command(2*time.Second, "set_property", "volume", a.conf.Volume)
}

func cycleList(cur string, list []string, delta int) string {
	idx := 0
	for i, v := range list {
		if v == cur {
			idx = i
		}
	}
	return list[((idx+delta)%len(list)+len(list))%len(list)]
}

func (a *App) cycleValue(key string, delta int, conf *Config) {
	switch key {
	case "audio_format":
		conf.AudioFormat = cycleList(conf.AudioFormat,
			[]string{"opus", "orig", "mp3", "m4a", "flac", "wav"}, delta)
	case "theme":
		names := append([]string{}, themeNames...)
		if _, _, ok := loadCustomColors(); ok {
			names = append(names, "legacy")
		}
		cur := 0
		for i, n := range names {
			if n == conf.Theme {
				cur = i
			}
		}
		conf.Theme = names[(cur+delta+len(names))%len(names)]
		a.setupTheme(conf.Theme)
	case "artwork":
		cur := 0
		for i, n := range artworks {
			if n == conf.Artwork {
				cur = i
			}
		}
		conf.Artwork = artworks[(cur+delta+len(artworks))%len(artworks)]
	case "accent_override":
		conf.AccentOverride = cycleList(conf.AccentOverride,
			[]string{"auto", "blue", "green", "pink", "orange", "purple"}, delta)
		a.setupThemeFor(conf.Theme, conf.AccentOverride)
	case "grad_style":
		conf.GradStyle = cycleList(conf.GradStyle, []string{"diagonal", "vertical", "none"}, delta)
	case "border_style":
		conf.BorderStyle = cycleList(conf.BorderStyle, []string{"rounded", "square", "minimal"}, delta)
	case "disc_style":
		conf.DiscStyle = cycleList(conf.DiscStyle, []string{"classic", "minimal", "rings"}, delta)
	case "viz_style":
		conf.VizStyle = cycleList(conf.VizStyle, vizStyles, delta)
	case "language":
		langs := []string{"ru", "en"}
		cur := 0
		for i, l := range langs {
			if l == a.lang {
				cur = i
			}
		}
		conf.Lang = langs[(cur+delta+2)%2]
		a.lang = conf.Lang
	}
}

func (a *App) changeSetting(key string, delta int, conf *Config) {
	switch key {
	case "shuffle":
		conf.Shuffle = !conf.Shuffle
	case "loop":
		conf.Loop = !conf.Loop
	case "prefetch":
		conf.Prefetch = !conf.Prefetch
	case "loudnorm":
		conf.Loudnorm = !conf.Loudnorm
	case "allow_notifications":
		conf.AllowNotifications = !conf.AllowNotifications
	case "cache_streams":
		conf.CacheStreams = !conf.CacheStreams
	case "waveform_smooth":
		conf.WaveformSmooth = !conf.WaveformSmooth
	case "restore_session":
		conf.RestoreSession = !conf.RestoreSession
	case "volume":
		conf.Volume += delta * 5
		if conf.Volume < 0 {
			conf.Volume = 0
		}
		if conf.Volume > 130 {
			conf.Volume = 130
		}
	case "disc_scale":
		conf.DiscScale = math.Round((conf.DiscScale+float64(delta)*0.1)*100) / 100
		if conf.DiscScale < 0.6 {
			conf.DiscScale = 0.6
		}
		if conf.DiscScale > 2.0 {
			conf.DiscScale = 2.0
		}
	case "spin_period_sec":
		conf.SpinPeriodSec += float64(delta) * 1
		if conf.SpinPeriodSec < 1 {
			conf.SpinPeriodSec = 1
		}
		if conf.SpinPeriodSec > 60 {
			conf.SpinPeriodSec = 60
		}
	case "wheel_seek_sec":
		conf.WheelSeekSec += float64(delta) * 5
		if conf.WheelSeekSec < 1 {
			conf.WheelSeekSec = 1
		}
		if conf.WheelSeekSec > 120 {
			conf.WheelSeekSec = 120
		}
	default:
		a.cycleValue(key, delta, conf)
	}
}

func (a *App) openSettings() {
	draft := a.conf
	// deep copy via json round-trip
	if data, err := json.Marshal(a.conf); err == nil {
		var cp Config
		if json.Unmarshal(data, &cp) == nil {
			cp.extra = a.conf.extra
			draft = cp
		}
	}
	a.draft = &draft
	a.settingsIndex = 0
	a.editingKey = ""
	a.screenName = "settings"
}

func (a *App) saveAndExitSettings() {
	oldURL := a.conf.PlaylistURL
	if a.draft != nil {
		a.conf = *a.draft
	}
	a.lang = a.conf.Lang
	_ = a.conf.save()
	a.setupTheme(a.conf.Theme)
	a.applyRuntimeConf()
	a.draft = nil
	a.editingKey = ""
	a.screenName = "player"
	a.setStatus(a.t("saved"), 3)
	a.log("settings saved")
	if oldURL != a.conf.PlaylistURL && a.conf.PlaylistURL != "" {
		a.initialURL = a.conf.PlaylistURL
		a.ensureEngine()
		if a.engine != nil && a.engine.started {
			a.initialPlayed = false
			a.initialPlay()
		}
	}
}

func (a *App) cancelSettings() {
	a.draft = nil
	a.editingKey = ""
	a.confirmUninstall = false
	a.lang = a.conf.Lang
	a.setupTheme(a.conf.Theme)
	a.screenName = "player"
}

func (a *App) doUninstall() {
	home, err := os.UserHomeDir()
	if err != nil {
		a.setStatus(a.t("uninstall_err")+": "+err.Error(), 6)
		return
	}
	bin := filepath.Join(home, ".local", "bin")
	share := filepath.Join(home, ".local", "share", "playlistplayer")
	desktop := filepath.Join(home, ".local", "share", "applications", "playlistplayer.desktop")
	icons := []string{
		filepath.Join(home, ".local", "share", "icons", "hicolor", "scalable", "apps", "playlistplayer.svg"),
		filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "playlistplayer.png"),
	}
	names := []string{"plp", "plp-config", "plp-update", "playlist", "playlistconfig", "playlistupdate", "playlistupd"}
	var errs []string
	for _, name := range names {
		p := filepath.Join(bin, name)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			errs = append(errs, name+": "+err.Error())
		}
	}
	if err := os.Remove(desktop); err != nil && !os.IsNotExist(err) {
		errs = append(errs, "desktop: "+err.Error())
	}
	for _, icon := range icons {
		if err := os.Remove(icon); err != nil && !os.IsNotExist(err) {
			errs = append(errs, "icon: "+err.Error())
		}
	}
	// Remove installed app dir (binary + old python files). Running binary inode survives until exit.
	if err := os.RemoveAll(share); err != nil && !os.IsNotExist(err) {
		errs = append(errs, "share: "+err.Error())
	}
	if len(errs) > 0 {
		a.setStatus(a.t("uninstall_err")+": "+strings.Join(errs, "; "), 8)
		a.confirmUninstall = false
		return
	}
	a.setStatus(a.t("uninstall_done"), 4)
	a.quitRequested = true
}

func (a *App) handleSettingsMouse(ev *tcell.EventMouse) {
	x, y := ev.Position()
	btns := ev.Buttons()
	a.hover = nil
	if a.setBtnSave != nil && a.setBtnSave.contains(x, y) {
		a.hover = &hoverTarget{Kind: "set_save", Index: -1}
	} else if a.setBtnCancel != nil && a.setBtnCancel.contains(x, y) {
		a.hover = &hoverTarget{Kind: "set_cancel", Index: -1}
	}
	if btns&(tcell.WheelUp|tcell.WheelDown) != 0 {
		conf := a.conf
		if a.draft != nil {
			conf = *a.draft
		}
		n := len(a.settingsRowsFor(&conf))
		if btns&tcell.WheelDown != 0 && a.settingsIndex < n-1 {
			a.settingsIndex++
		}
		if btns&tcell.WheelUp != 0 && a.settingsIndex > 0 {
			a.settingsIndex--
		}
		return
	}
	if btns&tcell.Button1 == 0 {
		return
	}
	if a.setBtnSave != nil && a.setBtnSave.contains(x, y) {
		a.confirmUninstall = false
		a.saveAndExitSettings()
		return
	}
	if a.setBtnCancel != nil && a.setBtnCancel.contains(x, y) {
		a.confirmUninstall = false
		a.cancelSettings()
		return
	}
	if a.editingKey == "" && x >= a.setListX && x < a.setListX+a.setListW {
		idx := y - a.setListY
		conf := a.conf
		if a.draft != nil {
			conf = *a.draft
		}
		if idx >= 0 && idx < len(a.settingsRowsFor(&conf)) {
			if idx == a.settingsIndex {
				a.handleSettingsKey(tcell.NewEventKey(tcell.KeyEnter, '\r', tcell.ModNone))
			} else {
				a.confirmUninstall = false
				a.settingsIndex = idx
			}
		}
	}
}

func (a *App) handleSettingsKey(ev *tcell.EventKey) {
	conf := a.conf
	if a.draft != nil {
		conf = *a.draft
	}
	rows := a.settingsRowsFor(&conf)
	if a.editingKey != "" {
		switch {
		case ev.Key() == tcell.KeyEscape:
			a.editingKey = ""
		case ev.Key() == tcell.KeyEnter:
			if a.editingKey == "url" {
				conf.PlaylistURL = normalizeURL(string(a.urlBuffer))
				if a.draft != nil {
					a.draft.PlaylistURL = conf.PlaylistURL
				}
			}
			a.editingKey = ""
		case ev.Key() == tcell.KeyBackspace || ev.Key() == tcell.KeyBackspace2:
			if len(a.urlBuffer) > 0 {
				a.urlBuffer = a.urlBuffer[:len(a.urlBuffer)-1]
			}
		default:
			r := ev.Rune()
			if r >= 32 && r != 127 {
				a.urlBuffer = append(a.urlBuffer, r)
			}
		}
		return
	}
	if a.settingsIndex >= len(rows) {
		a.settingsIndex = len(rows) - 1
	}
	curKey := "back"
	if len(rows) > 0 {
		curKey = rows[a.settingsIndex].Key
	}
	r := ev.Rune()
	if ev.Key() != tcell.KeyEnter && r != ' ' {
		// Any non-activation key cancels pending uninstall confirmation.
		a.confirmUninstall = false
	}
	switch {
	case r == 's' || r == 'S':
		a.confirmUninstall = false
		a.saveAndExitSettings()
	case ev.Key() == tcell.KeyEscape || r == 'q' || r == 'Q':
		a.confirmUninstall = false
		a.cancelSettings()
	case ev.Key() == tcell.KeyUp:
		a.confirmUninstall = false
		a.settingsIndex = (a.settingsIndex - 1 + len(rows)) % len(rows)
	case ev.Key() == tcell.KeyDown:
		a.confirmUninstall = false
		a.settingsIndex = (a.settingsIndex + 1) % len(rows)
	case ev.Key() == tcell.KeyLeft || ev.Key() == tcell.KeyRight:
		delta := 1
		if ev.Key() == tcell.KeyLeft {
			delta = -1
		}
		if curKey != "url" && curKey != "reset" && curKey != "back" && curKey != "uninstall" && a.draft != nil {
			a.changeSetting(curKey, delta, a.draft)
		}
	case ev.Key() == tcell.KeyEnter || r == ' ':
		switch curKey {
		case "url":
			a.editingKey = "url"
			a.urlBuffer = []rune(conf.PlaylistURL)
		case "back":
			a.saveAndExitSettings()
		case "reset":
			keepURL := conf.PlaylistURL
			keepLang := conf.Lang
			d := defaultConfig()
			d.PlaylistURL = keepURL
			d.Lang = keepLang
			d.extra = a.conf.extra
			a.draft = &d
			a.lang = keepLang
			a.setupTheme(d.Theme)
		case "uninstall":
			if a.confirmUninstall {
				a.doUninstall()
			} else {
				a.confirmUninstall = true
				a.setStatus(a.t("uninstall_confirm"), 10)
			}
		case "volume", "spin_speed":
			// sliders change with arrows only
		default:
			if a.draft != nil {
				a.changeSetting(curKey, 1, a.draft)
			}
		}
	}
}

func (a *App) handlePlayerKey(ev *tcell.EventKey) bool {
	key := ev.Key()
	r := ev.Rune()
	dq := a.displayQueue()
	if r == 'q' || r == 'Q' {
		return true
	}
	switch key {
	case tcell.KeyUp:
		if a.queueCursor > 0 {
			a.queueCursor--
		}
		return false
	case tcell.KeyDown:
		if a.queueCursor < len(dq)-1 {
			a.queueCursor++
		}
		return false
	case tcell.KeyEnter:
		a.playQueueCursor()
		return false
	case tcell.KeyRight:
		if a.ensureEngine() {
			a.engine.Seek(5)
		}
		return false
	case tcell.KeyLeft:
		if a.ensureEngine() {
			a.engine.Seek(-5)
		}
		return false
	case tcell.KeyEscape:
		if a.engine != nil {
			if st := a.engine.Snapshot(); st.HasPos {
				a.queueCursor = st.PlaylistPos
			}
		}
		return false
	case tcell.KeyTab, tcell.KeyBacktab:
		return false
	}
	switch r {
	case 'p', 'P', ' ':
		if a.ensureEngine() {
			a.engine.TogglePause()
		}
	case 'n', 'N':
		a.doNext()
	case 'b':
		a.doPrev()
	case '1', '+', '=':
		a.bumpVolume(5)
	case '2', '-':
		a.bumpVolume(-5)
	case 'x', 'X':
		if a.ensureEngine() {
			st := a.engine.Snapshot()
			if st.Volume > 0 {
				v := int(st.Volume + 0.5)
				a.mutePrev = &v
				a.engine.SetVolume(0)
			} else {
				v := a.conf.Volume
				if a.mutePrev != nil {
					v = *a.mutePrev
				}
				a.engine.SetVolume(v)
			}
		}
	case 'm', 'M':
		idx := 0
		for i, m := range playModes {
			if m == a.mode {
				idx = i
			}
		}
		a.mode = playModes[(idx+1)%len(playModes)]
		a.setStatus(fmt.Sprintf("%s: %s", a.t("mode_word"), a.mode), 3)
		a.log("play mode: " + a.mode)
		if a.engine != nil && a.engine.started {
			shuf := "no"
			if a.mode == "shuffle" {
				shuf = "yes"
			}
			a.engine.Command(2*time.Second, "set_property", "shuffle", shuf)
			if a.current != nil && a.current.Kind == "ytplaylist" {
				loop := "no"
				if a.mode == "loop" {
					loop = "inf"
				}
				a.engine.Command(2*time.Second, "set_property", "loop-playlist", loop)
			}
		}
		a.saveSnapshot()
	case 'a':
		a.setStatus(a.t("queue")+" · ffmpeg", 3)
	case 'd':
		if len(a.mpdPlaylist) > 0 && a.engine != nil && a.engine.started &&
			a.queueCursor >= 0 && a.queueCursor < len(a.mpdPlaylist) {
			a.engine.Command(3*time.Second, "playlist-remove", a.queueCursor)
			a.setStatus("- queue", 3)
			a.refreshPlaylist(true)
		}
	case 'u':
		if len(a.mpdPlaylist) > 0 && a.queueCursor > 0 && a.engine != nil && a.engine.started {
			i := a.queueCursor
			a.engine.Command(3*time.Second, "playlist-move", i, i-1)
			a.queueCursor--
			a.refreshPlaylist(true)
		}
	case 'D':
		if len(a.mpdPlaylist) > 0 && a.queueCursor < len(a.mpdPlaylist)-1 &&
			a.engine != nil && a.engine.started {
			i := a.queueCursor
			a.engine.Command(3*time.Second, "playlist-move", i, i+1)
			a.queueCursor++
			a.refreshPlaylist(true)
		}
	case 'w', 'W':
		a.conf.WaveformSmooth = !a.conf.WaveformSmooth
		_ = a.conf.save()
		style := "raw"
		if a.conf.WaveformSmooth {
			style = "smooth"
		}
		a.setStatus("waveform: "+style, 3)
	case 'y', 'Y':
		a.saveStream()
	case 's', 'S':
		a.openSettings()
	case 't':
		a.showLog = true
		a.logScroll = 0
	case '?', 'h':
		a.showHelp = true
	case 'k', 'K':
		a.setStatus("redraw", 1)
	case 'r', 'R':
		if a.ensureEngine() {
			a.attempts = map[retryKey]int{}
			a.setStatus(a.t("retrying"), 3)
			a.engine.ReloadCurrent()
		}
	case ',':
		a.angle -= mathPi / 12
	case '.':
		a.angle += mathPi / 12
	}
	return false
}

const mathPi = 3.141592653589793

func (a *App) bumpVolume(delta int) {
	a.conf.Volume += delta
	if a.conf.Volume < 0 {
		a.conf.Volume = 0
	}
	if a.conf.Volume > 130 {
		a.conf.Volume = 130
	}
	_ = a.conf.save()
	if a.engine != nil && a.engine.started {
		a.engine.SetVolume(a.conf.Volume)
	}
}

func (a *App) playQueueCursor() {
	dq := a.displayQueue()
	if a.queueCursor < 0 || a.queueCursor >= len(dq) {
		return
	}
	if a.isMpdManaged() && len(a.mpdPlaylist) > 0 && a.engine != nil && a.engine.started {
		a.engine.Command(5*time.Second, "playlist-play-index", a.queueCursor)
		a.refreshPlaylist(true)
		return
	}
	// The displayed queue is the context list whenever one is set
	// (see displayQueue priority): play from there, not from a.queue.
	if len(a.listContext) > 0 && len(dq) == len(a.listContext) {
		a.playEntry(dq[a.queueCursor], a.listContext, a.queueCursor)
		return
	}
	if a.queueCursor < len(a.queue) {
		entry := a.queue[a.queueCursor]
		a.queue = append(a.queue[:a.queueCursor], a.queue[a.queueCursor+1:]...)
		a.queueHistory = append(a.queueHistory, entry)
		a.playEntry(entry, nil, 0)
		a.saveSnapshot()
	}
}

func (a *App) handleMouse(ev *tcell.EventMouse) {
	x, y := ev.Position()
	btns := ev.Buttons()
	if btns&(tcell.Button1|tcell.Button2|tcell.Button3) != 0 || btns&tcell.WheelUp != 0 || btns&tcell.WheelDown != 0 {
		// press/wheel events only logged (motion would spam)
		if btns&tcell.Button1 != 0 || btns&(tcell.WheelUp|tcell.WheelDown) != 0 {
			// fallthrough to handling below; log after hover compute
		}
	}
	// hover update on every mouse event
	a.hover = nil
	for _, ht := range []struct {
		kind string
		box  *bbox
	}{
		{"exit", a.exitBBox}, {"settings", a.settingsBBox}, {"prev", a.btnPrev}, {"play", a.btnPlay}, {"next", a.btnNext},
		{"disc", a.recordBBox}, {"wave", a.waveformBBox}, {"progress", a.progressBBox}, {"volume", a.volumeBBox},
	} {
		if ht.box != nil && ht.box.contains(x, y) {
			a.hover = &hoverTarget{Kind: ht.kind, Index: -1}
			break
		}
	}
	if a.hover == nil && a.queueBBox != nil && a.queueBBox.contains(x, y) {
		idx := a.queueScroll + (y - a.queueBBox.Y - 1)
		if idx >= 0 && idx < len(a.displayQueue()) {
			a.hover = &hoverTarget{Kind: "queue", Index: idx}
		}
	}
	released := (btns&tcell.Button1) == 0 && (a.dragging != nil || a.waveDragging || a.volumeDragging)
	pressed1 := btns&tcell.Button1 != 0
	if btns&(tcell.Button1) != 0 || btns&(tcell.WheelUp|tcell.WheelDown) != 0 {
		a.log(fmt.Sprintf("mouse x=%d y=%d btns=%d hover=%v", x, y, btns, a.hover != nil))
	}
	// active waveform/progress drag
	if a.waveDragging {
		if released {
			a.waveDragging = false
			a.seekBBox = nil
			return
		}
		bbox := a.seekBBox
		if bbox == nil {
			bbox = a.waveformBBox
		}
		if bbox != nil && a.engine != nil && a.engine.started && a.engine.Snapshot().Duration > 0 {
			frac := float64(x-bbox.X) / float64(maxInt(1, bbox.W))
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			a.engine.SeekAbs(frac * a.engine.Snapshot().Duration)
		}
		return
	}
	// active volume drag
	if a.volumeDragging {
		if (btns & tcell.Button1) == 0 {
			_ = a.conf.save()
			a.volumeDragging = false
			return
		}
		if a.volumeBBox != nil {
			frac := float64(x-a.volumeBBox.X) / float64(maxInt(1, a.volumeBBox.W))
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			vol := int(frac*100 + 0.5)
			a.conf.Volume = vol
			if a.engine != nil {
				a.engine.SetVolume(vol)
			}
		}
		return
	}
	// active disc drag
	if a.dragging != nil && a.recordBBox != nil {
		rb := a.recordBBox
		if released {
			drag := a.dragging
			a.dragging = nil
			insideNow := rb.contains(x, y)
			if drag.Moved && a.conf.Artwork != "sphere" && a.engine != nil && a.engine.started {
				// one full manual turn = configurable seconds of track
				perTurn := 10.0
				if perTurn <= 0 {
					perTurn = 10
				}
				target := drag.StartPos + drag.Total/(2*mathPi)*perTurn
				if drag.Duration > 0 {
					if target < 0 {
						target = 0
					}
					if target > drag.Duration {
						target = drag.Duration
					}
					a.engine.SeekAbs(target)
				} else {
					a.engine.Seek(drag.Total / (2 * mathPi) * 10.0)
				}
			} else if !drag.Moved && insideNow && a.ensureEngine() {
				a.engine.TogglePause()
			}
			return
		}
		ang := pointerAngle(float64(x), float64(y),
			float64(rb.X)+float64(rb.W)/2.0, float64(rb.Y)+float64(rb.H)/2.0,
			float64(rb.W)/2.0, float64(rb.H)/2.0)
		d := angleDelta(a.dragging.Angle, ang)
		a.dragging.Angle = ang
		a.dragging.Total += d
		a.dragging.Moved = true
		if a.conf.Artwork == "sphere" {
			a.sphereYaw += d * 2.0
		} else {
			a.angle += d
		}
		return
	}
	// wheel
	if btns&(tcell.WheelUp|tcell.WheelDown) != 0 {
		delta := 1
		if btns&tcell.WheelUp != 0 {
			delta = -1
		}
		hit := func(b *bbox) bool { return b != nil && b.contains(x, y) }
		if hit(a.volumeBBox) {
			a.bumpVolume(-delta * 5)
			return
		}
		if hit(a.recordBBox) || hit(a.waveformBBox) || hit(a.progressBBox) {
			if a.ensureEngine() {
				step := a.conf.WheelSeekSec
				if step <= 0 {
					step = 10
				}
				a.engine.Seek(float64(delta) * step)
			}
			return
		}
		if a.btnNext != nil && y == a.btnNext.Y+1 && x >= a.btnNext.X+a.btnNext.W {
			a.bumpVolume(-delta * 5)
			return
		}
		if hit(a.queueBBox) {
			n := len(a.displayQueue())
			a.queueCursor += delta
			if a.queueCursor < 0 {
				a.queueCursor = 0
			}
			if a.queueCursor > n-1 {
				a.queueCursor = maxInt(0, n-1)
			}
			return
		}
		return
	}
	// right click (Button2 in tcell = secondary/right)
	if btns&tcell.Button2 != 0 {
		if a.recordBBox != nil && a.recordBBox.contains(x, y) {
			a.handlePlayerKey(tcell.NewEventKey(tcell.KeyRune, 'm', tcell.ModNone))
			return
		}
		if a.queueBBox != nil && a.queueBBox.contains(x, y) {
			idx := a.queueScroll + (y - a.queueBBox.Y - 1)
			dq := a.displayQueue()
			if idx >= 0 && idx < len(dq) {
				a.queueCursor = idx
				switch {
				case a.isMpdManaged() && len(a.mpdPlaylist) > 0 && a.engine != nil && a.engine.started:
					a.engine.Command(3*time.Second, "playlist-remove", idx)
					a.refreshPlaylist(true)
				case len(a.listContext) > 0 && len(dq) == len(a.listContext):
					removed := a.listContext[idx]
					a.listContext = append(a.listContext[:idx], a.listContext[idx+1:]...)
					if idx < a.contextIndex {
						a.contextIndex--
					}
					a.shuffleOrder = nil
					if vid := entryVideoID(removed); vid != "" {
						a.dlCancelKey(vid)
					}
					a.saveSnapshot()
				case idx < len(a.queue):
					a.queue = append(a.queue[:idx], a.queue[idx+1:]...)
					a.saveSnapshot()
				}
			}
			return
		}
		return
	}
	// middle click disc (Button3 in tcell = middle)
	if btns&tcell.Button3 != 0 {
		if a.recordBBox != nil && a.recordBBox.contains(x, y) && a.ensureEngine() {
			a.engine.TogglePause()
		}
		return
	}
	if !pressed1 {
		return
	}
	// left press: buttons first
	if a.exitBBox != nil && a.exitBBox.contains(x, y) {
		a.quitRequested = true
		return
	}
	if a.settingsBBox != nil && a.settingsBBox.contains(x, y) {
		a.openSettings()
		return
	}
	if a.btnPrev != nil && a.btnPrev.contains(x, y) {
		a.doPrev()
		return
	}
	if a.btnPlay != nil && a.btnPlay.contains(x, y) {
		if a.ensureEngine() {
			a.engine.TogglePause()
		}
		return
	}
	if a.btnNext != nil && a.btnNext.contains(x, y) {
		a.doNext()
		return
	}
	if a.volumeBBox != nil && a.volumeBBox.contains(x, y) {
		a.volumeDragging = true
		frac := float64(x-a.volumeBBox.X) / float64(maxInt(1, a.volumeBBox.W))
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		vol := int(frac*100 + 0.5)
		a.conf.Volume = vol
		if a.engine != nil {
			a.engine.SetVolume(vol)
		}
		return
	}
	for _, bbox := range []*bbox{a.waveformBBox, a.progressBBox} {
		if bbox != nil && bbox.contains(x, y) {
			a.waveDragging = true
			a.seekBBox = bbox
			if a.engine != nil && a.engine.started && a.engine.Snapshot().Duration > 0 {
				frac := float64(x-bbox.X) / float64(maxInt(1, bbox.W))
				if frac < 0 {
					frac = 0
				}
				if frac > 1 {
					frac = 1
				}
				a.engine.SeekAbs(frac * a.engine.Snapshot().Duration)
			}
			return
		}
	}
	// queue click / double-click
	if a.queueBBox != nil && a.queueBBox.contains(x, y) {
		idx := a.queueScroll + (y - a.queueBBox.Y - 1)
		n := len(a.displayQueue())
		if idx >= 0 && idx < n {
			double := a.lastClickIdx == idx && time.Since(a.lastClickAt) < 500*time.Millisecond
			a.queueCursor = idx
			a.lastClickIdx = idx
			a.lastClickAt = time.Now()
			if double {
				a.playQueueCursor()
			}
		}
		return
	}
	// disc press starts drag
	if a.recordBBox != nil && a.recordBBox.contains(x, y) {
		rb := a.recordBBox
		startPos, dur := 0.0, 0.0
		if a.engine != nil && a.engine.started {
			st := a.engine.Snapshot()
			startPos, dur = st.TimePos, st.Duration
		}
		a.dragging = &discDrag{
			Angle: pointerAngle(float64(x), float64(y),
				float64(rb.X)+float64(rb.W)/2.0, float64(rb.Y)+float64(rb.H)/2.0,
				float64(rb.W)/2.0, float64(rb.H)/2.0),
			StartPos: startPos,
			Duration: dur,
		}
		return
	}
}

func (a *App) tick(dt time.Duration) {
	if a.engine == nil || !a.engine.started {
		return
	}
	st := a.engine.Snapshot()
	playing := !st.Paused && st.FileLoaded
	if a.focused {
		if playing && a.dragging == nil {
			period := a.conf.SpinPeriodSec
			if period <= 0 {
				period = 5
			}
			a.angle += dt.Seconds() * (2 * mathPi / period)
		}
		if playing {
			a.sphereYaw += dt.Seconds() * 0.5
		}
	}
	a.processJobs()
	a.refreshPlaylist(false)
	a.checkWatchdog()
	a.checkEof()
	if st.Title != "" && st.FileLoaded && st.TimePos > 0.05 {
		a.notifyTitle(st.Title)
	}
	_ = strings.TrimSpace
}

func (a *App) Run() {
	screen := a.screen
	screen.EnableMouse()
	screen.EnableFocus()
	defer func() {
		a.saveSnapshot()
		a.viz.Stop()
		if a.engine != nil {
			a.engine.Stop()
		}
		if a.logFile != nil {
			_ = a.logFile.Close()
		}
	}()
	if a.screenName == "player" {
		a.ensureEngine()
	} else if a.draft == nil {
		a.openSettings()
	}
	evCh := make(chan tcell.Event, 32)
	go func() {
		for {
			ev := screen.PollEvent()
			if ev == nil {
				return
			}
			evCh <- ev
		}
	}()
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigCh)
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	lastTick := time.Now()
	lastDraw := time.Time{}
	a.w, a.h = screen.Size()
	for {
		if a.focused || lastDraw.IsZero() || time.Since(lastDraw) >= time.Second {
			a.draw()
			lastDraw = time.Now()
		}
		select {
		case ev := <-evCh:
			// coalesce pure mouse-motion floods so fast movement doesn't backlog redraws.
			// Keep clicks/wheel/press/release in order.
			isWheel := func(m *tcell.EventMouse) bool {
				b := m.Buttons()
				return b&(tcell.WheelUp|tcell.WheelDown|tcell.WheelLeft|tcell.WheelRight) != 0
			}
			pendingMouse := (*tcell.EventMouse)(nil)
			pendingResize := (*tcell.EventResize)(nil)
			flushPending := func() bool {
				if pendingResize != nil {
					screen.Sync()
					a.w, a.h = screen.Size()
					pendingResize = nil
				}
				if pendingMouse != nil {
					if a.screenName == "settings" {
						a.handleSettingsMouse(pendingMouse)
					} else if a.screenName == "player" && !a.showHelp && !a.showLog {
						a.handleMouse(pendingMouse)
						if a.quitRequested {
							return true
						}
					}
					pendingMouse = nil
				}
				return false
			}
			handle := func(ev tcell.Event) bool {
				switch e := ev.(type) {
				case *tcell.EventResize:
					pendingResize = e
				case *tcell.EventFocus:
					a.focused = e.Focused
				case *tcell.EventKey:
					if flushPending() {
						return true
					}
					if a.handleKeyDispatch(e) {
						return true
					}
				case *tcell.EventMouse:
					b := e.Buttons()
					pureHover := b == tcell.ButtonNone && a.lastMouseBtns == tcell.ButtonNone
					dragMotion := b != tcell.ButtonNone && !isWheel(e) && a.lastMouseBtns == b
					if pureHover || dragMotion {
						// coalesce to latest; draw only final position
						pendingMouse = e
					} else {
						// press/release/wheel: preserve order
						if flushPending() {
							return true
						}
						if a.screenName == "settings" {
							a.handleSettingsMouse(e)
						} else if a.screenName == "player" && !a.showHelp && !a.showLog {
							a.handleMouse(e)
							if a.quitRequested {
								return true
							}
						}
					}
				}
				return false
			}
			if handle(ev) {
				return
			}
		drain:
			for {
				select {
				case ev2 := <-evCh:
					if handle(ev2) {
						return
					}
				default:
					break drain
				}
			}
			if flushPending() {
				return
			}
		case <-ticker.C:
			now := time.Now()
			if now.Sub(lastTick) >= 50*time.Millisecond {
				dt := now.Sub(lastTick)
				lastTick = now
				if a.engine != nil && a.engine.started {
					a.tick(dt)
				} else {
					a.processJobs()
				}
			}
		case <-sigCh:
			return
		}
		if a.quitRequested {
			return
		}
	}
}

func (a *App) draw() {
	a.w, a.h = a.screen.Size()
	if a.w < 90 || a.h < 32 {
		if a.w < 36 || a.h < 10 {
			a.screen.Clear()
			a.drawGradient()
			a.text(0, 0, a.t("too_small")+" (90x32)", a.theme.warn, true)
		} else if a.screenName == "settings" {
			a.drawSettingsMini()
		} else {
			a.drawMini()
		}
		a.screen.Show()
		return
	}
	if a.screenName == "settings" {
		a.drawSettings()
	} else if a.showLog {
		a.drawLog()
	} else {
		a.drawPlayer()
		if a.showHelp {
			a.drawHelp()
		}
	}
	a.screen.Show()
}

func (a *App) handleKeyDispatch(ev *tcell.EventKey) bool {
	if a.w < 36 || a.h < 10 {
		// a.w/a.h updated in draw; also refresh here
		a.w, a.h = a.screen.Size()
		if a.w < 36 || a.h < 10 {
			if ev.Key() == tcell.KeyEscape || ev.Rune() == 'q' {
				return true
			}
			return false
		}
	}
	if a.showHelp {
		a.showHelp = false
		return false
	}
	if a.showLog {
		switch ev.Key() {
		case tcell.KeyUp:
			a.logScroll++
		case tcell.KeyDown:
			if a.logScroll > 0 {
				a.logScroll--
			}
		case tcell.KeyEscape:
			a.showLog = false
		default:
			if ev.Rune() == 'q' || ev.Rune() == 't' {
				a.showLog = false
			}
		}
		return false
	}
	if a.screenName == "settings" {
		a.handleSettingsKey(ev)
		return false
	}
	return a.handlePlayerKey(ev)
}
