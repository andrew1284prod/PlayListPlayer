package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

func (a *App) currentMeta() [][2]string {
	var e Entry
	if a.current != nil {
		e = *a.current
	}
	var md map[string]string
	st := EngineState{Paused: true, Idle: true}
	if a.engine != nil {
		st = a.engine.Snapshot()
		md = st.Metadata
	}
	metaGet := func(k string) string {
		if md == nil {
			return ""
		}
		return md[k]
	}
	var title string
	if e.Kind == "ytplaylist" {
		title = firstNonEmpty(st.Title, metaGet("title"), e.Title, "—")
	} else {
		title = firstNonEmpty(metaGet("title"), e.Title, st.Title, st.Path, "—")
	}
	artist := firstNonEmpty(e.Artist, metaGet("artist"), metaGet("uploader"), metaGet("channel"))
	year := e.Year
	if year == "" {
		y := metaGet("date")
		if y == "" {
			y = metaGet("upload_date")
		}
		if len(y) >= 4 {
			year = y[:4]
		}
	}
	codec := firstNonEmpty(e.Codec, metaGet("audio_codec"), metaGet("format"))
	bitrate := e.Bitrate
	if bitrate == "" {
		bitrate = metaGet("bitrate")
	}
	if bitrate != "" && isAllDigits(bitrate) {
		if n, err := fmt.Sscanf(bitrate, "%d", new(int)); err == nil && n == 1 {
			var v int
			_, _ = fmt.Sscanf(bitrate, "%d", &v)
			if v > 0 {
				bitrate = fmt.Sprintf("%d kbps", v/1000)
			}
		}
	}
	sizeS := ""
	if e.Size != nil {
		if *e.Size >= 1048576 {
			sizeS = fmt.Sprintf("%.2f MB", float64(*e.Size)/1048576)
		} else {
			sizeS = fmt.Sprintf("%d KB", *e.Size/1024)
		}
	}
	loc := "—"
	if strings.HasPrefix(e.Kind, "yt") {
		loc = "youtube"
	} else if e.Path != "" {
		loc = filepath.Dir(e.Path)
	}
	album := firstNonEmpty(e.Album, metaGet("album"), "-")
	if artist == "" {
		artist = "-"
	}
	if year == "" {
		year = "-"
	}
	if codec == "" {
		codec = "-"
	}
	return [][2]string{
		{a.t("meta_name"), title},
		{a.t("meta_artist"), artist},
		{a.t("meta_year"), year},
		{a.t("meta_album"), album},
		{a.t("meta_type"), "audio only"},
		{a.t("meta_format"), strings.ToUpper(codec)},
		{a.t("meta_size"), firstNonEmpty(sizeS, "-")},
		{a.t("meta_bitrate"), firstNonEmpty(bitrate, "-")},
		{a.t("meta_location"), loc},
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (a *App) drawGradient() {
	for y := 0; y < a.h; y++ {
		for x := 0; x < a.w; x++ {
			a.cellBg(x, y, ' ', a.theme.bgDark, a.gradColor(x, y), false)
		}
	}
}

func (a *App) drawArtRows(x, y int, rows [][]ArtCell) {
	for ri, row := range rows {
		for ci, c := range row {
			a.cell(x+ci, y+ri, c.Ch, a.zoneColor(c.Zone), false)
		}
	}
}

func (a *App) drawPanel(x, y, w, h int, title string, focused bool) {
	if w < 4 || h < 3 {
		return
	}
	fg := a.theme.muted
	if focused {
		fg = a.theme.accent
	}
	if a.conf.BorderStyle == "minimal" {
		a.text(x, y, title, fg, false)
		for xx := x + runeLen(title) + 1; xx < x+w; xx++ {
			a.cell(xx, y, '─', fg, false)
		}
		return
	}
	tl, tr, bl, br, hh, vv := "┌", "┐", "└", "┘", "─", "│"
	if a.conf.BorderStyle == "square" {
		tl, tr, bl, br, hh, vv = "+", "+", "+", "+", "-", "|"
	}
	top := []rune(tl + hh + " " + title + " ")
	for len(top) < w-1 {
		top = append(top, []rune(hh)[0])
	}
	if len(top) > w-1 {
		top = top[:w-1]
	}
	top = append(top, []rune(tr)[0])
	for i, ch := range top {
		a.cell(x+i, y, ch, fg, false)
	}
	for yy := y + 1; yy < y+h-1; yy++ {
		a.cell(x, yy, []rune(vv)[0], fg, false)
		a.cell(x+w-1, yy, []rune(vv)[0], fg, false)
	}
	bot := []rune(bl + strings.Repeat(hh, maxInt(0, w-2)) + br)
	for i, ch := range bot {
		a.cell(x+i, y+h-1, ch, fg, false)
	}
}

func (a *App) drawButton(x, y, w int, label string, fg tcell.Color, invert bool) *bbox {
	cell := func(cx, yy int, ch rune) {
		bg := a.gradColor(cx, yy)
		fgc := fg
		if invert {
			bg = a.theme.accent
			fgc = a.theme.bgDark
		}
		a.cellBg(cx, yy, ch, fgc, bg, invert)
	}
	top := []rune("┌" + strings.Repeat("─", maxInt(0, w-2)) + "┐")
	for i, ch := range top {
		cell(x+i, y, ch)
	}
	inner := []rune(label)
	if len(inner) > w-2 {
		inner = inner[:maxInt(0, w-2)]
	}
	padL := maxInt(0, (w-2-len(inner))/2)
	mid := []rune("│" + strings.Repeat(" ", padL) + string(inner) +
		strings.Repeat(" ", maxInt(0, w-2-padL-len(inner))) + "│")
	for i, ch := range mid {
		cell(x+i, y+1, ch)
	}
	bot := []rune("└" + strings.Repeat("─", maxInt(0, w-2)) + "┘")
	for i, ch := range bot {
		cell(x+i, y+2, ch)
	}
	return &bbox{X: x, Y: y, W: w, H: 3}
}

// volumeBarStr clamps vol to the 0..16 block range (volume goes to 130).
func volumeBarStr(label string, vol int) string {
	volf := vol * 16 / 100
	if volf < 0 {
		volf = 0
	}
	if volf > 16 {
		volf = 16
	}
	return fmt.Sprintf("%s [%s%s] %d%%", label, strings.Repeat("█", volf),
		strings.Repeat("▒", 16-volf), vol)
}

func (a *App) miniButton(x, y int, label string, hovered bool) *bbox {
	text := "[" + label + "]"
	for i, ch := range []rune(text) {
		if hovered {
			a.cellBg(x+i, y, ch, a.theme.bgDark, a.theme.accent, true)
		} else {
			a.cell(x+i, y, ch, a.theme.accent, true)
		}
	}
	return &bbox{X: x, Y: y, W: runeLen(text), H: 1}
}

func (a *App) drawSettingsMini() {
	a.screen.Clear()
	a.drawGradient()
	a.recordBBox = nil
	a.waveformBBox = nil
	a.progressBBox = nil
	a.setRowBBoxes = nil
	a.setCatBBoxes = nil
	rows := a.settingsRowsFor(&a.conf)
	if a.settingsIndex >= len(rows) {
		a.settingsIndex = len(rows) - 1
	}
	if a.settingsIndex < 0 {
		a.settingsIndex = 0
	}
	a.textMax(0, 0, a.t("settings"), a.theme.accent, true, a.w)
	cat := ""
	if a.settingsCat >= 0 && a.settingsCat < len(settingsCategories) {
		cat = a.t(settingsCategories[a.settingsCat].TitleKey)
	}
	a.textMax(0, 1, "◀ "+cat+" ▶", a.theme.muted, false, a.w)
	visible := a.h - 3
	if visible < 1 {
		visible = 1
	}
	start := 0
	if a.settingsIndex >= visible {
		start = a.settingsIndex - visible + 1
	}
	if start > len(rows)-visible {
		start = maxInt(0, len(rows)-visible)
	}
	for i := 0; i < visible && start+i < len(rows); i++ {
		idx := start + i
		row := rows[idx]
		cur := "  "
		if idx == a.settingsIndex {
			cur = "▶ "
		}
		line := cur + row.Label + ": " + row.Value
		y := 2 + i
		if idx == a.settingsIndex {
			for xx := 0; xx < a.w; xx++ {
				a.cellBg(xx, y, ' ', a.theme.bgDark, a.theme.accent, false)
			}
			for j, ch := range []rune(line) {
				if j >= a.w {
					break
				}
				a.cellBg(j, y, ch, a.theme.bgDark, a.theme.accent, false)
			}
		} else {
			a.textMax(0, y, line, a.theme.fg, false, a.w)
		}
	}
	a.textMax(0, a.h-1, a.t("settings_hints"), a.theme.muted, false, a.w)
}

func (a *App) drawMini() {
	a.screen.Clear()
	a.drawGradient()
	a.recordBBox = nil
	a.waveformBBox = nil
	a.progressBBox = nil
	a.volumeBBox = nil
	if a.engineErr != "" {
		a.textMax(0, 0, a.engineErr, a.theme.warn, true, a.w)
		return
	}
	if a.engine == nil || !a.engine.started {
		a.ensureEngine()
		if a.engineErr != "" {
			a.textMax(0, 0, a.engineErr, a.theme.warn, true, a.w)
			return
		}
	}
	st := a.engine.Snapshot()
	playing := a.engine.started && !st.Paused && st.FileLoaded
	// top bar: exit left, mode right
	exitText := "[q] " + a.t("quit_hint")
	a.exitBBox = a.miniButton(0, 0, "q "+a.t("quit_hint"), a.hover != nil && a.hover.Kind == "exit")
	_ = exitText
	rightTop := fmt.Sprintf("%s: %s", a.t("mode_word"), a.mode)
	a.textMax(a.w-runeLen(rightTop), 0, rightTop, a.theme.muted, false, a.w/2)
	yy := 1
	meta := a.currentMeta()
	title := "—"
	if len(meta) > 0 {
		title = meta[0][1]
	}
	a.textCenter(yy, title, a.theme.accent, true, a.w-2)
	yy++
	if a.h >= 14 {
		parts := []string{}
		for _, p := range meta[1:4] {
			if p[1] != "" && p[1] != "-" {
				parts = append(parts, p[1])
			}
		}
		sub := strings.Join(parts, " • ")
		if sub == "" {
			sub = "—"
		}
		a.textCenter(yy, sub, a.theme.muted, false, a.w-2)
		yy++
	}
	if a.h >= 20 {
		ww := a.w - 4
		var levelsWave []int
		if a.waveformRaw != nil {
			key := fmt.Sprintf("%s|%d|%v", a.waveformFor, ww, a.conf.WaveformSmooth)
			if a.waveCacheKey != key {
				a.waveCacheKey = key
				a.waveCache = resampleWaveform(a.waveformRaw, ww, a.conf.WaveformSmooth)
			}
			levelsWave = a.waveCache
		} else {
			levelsWave = make([]int, ww)
		}
		posFrac := 0.0
		if st.Duration > 0 {
			posFrac = st.TimePos / st.Duration
		}
		for ri := 0; ri < 3; ri++ {
			x, runCh, runStart := 2, rune(0), 2
			var runFg tcell.Color
			flush := func(endX int) {
				if runCh != 0 && runCh != ' ' {
					for xx := runStart; xx < endX; xx++ {
						a.cell(xx, yy+ri, runCh, runFg, false)
					}
				}
			}
			for ci, lvl := range levelsWave {
				ch := waveformColumns[maxInt(0, minInt(5, lvl))][ri]
				fgc := a.theme.muted
				if float64(ci)/float64(maxInt(1, ww)) <= posFrac {
					fgc = a.theme.accent
				}
				if ch != runCh || fgc != runFg {
					flush(x)
					runCh, runFg, runStart = ch, fgc, x
				}
				x++
			}
			flush(x)
		}
		a.waveformBBox = &bbox{X: 2, Y: yy, W: ww, H: 3}
		yy += 3
	}
	// thick progress bar
	displayPos := st.TimePos
	if a.dragging != nil && a.dragging.Moved && a.conf.Artwork != "sphere" && a.dragging.Duration > 0 {
		perTurn := 10.0
		if perTurn <= 0 {
			perTurn = 10
		}
		displayPos = a.dragging.StartPos + a.dragging.Total/(2*mathPi)*perTurn
		if displayPos < 0 {
			displayPos = 0
		}
		if displayPos > a.dragging.Duration {
			displayPos = a.dragging.Duration
		}
	}
	posFrac := 0.0
	if st.Duration > 0 {
		posFrac = displayPos / st.Duration
	}
	tLeft := "[" + fmtTime(st.TimePos) + "]"
	tRight := fmtTime(st.Duration)
	a.text(0, yy, tLeft, a.theme.accent, true)
	barX := runeLen(tLeft) + 1
	barW := maxInt(8, a.w-barX-runeLen(tRight)-2)
	headI := int(posFrac * float64(barW))
	if headI < 0 {
		headI = 0
	}
	if headI > barW-1 {
		headI = barW - 1
	}
	if headI > 0 {
		a.text(barX, yy, strings.Repeat("█", headI), a.theme.accent, false)
	}
	a.text(barX+headI, yy, "◆", a.theme.accent, true)
	if headI+1 < barW {
		a.text(barX+headI+1, yy, strings.Repeat("▒", barW-headI-1), a.theme.muted, false)
	}
	a.progressBBox = &bbox{X: barX, Y: yy, W: barW, H: 1}
	a.text(barX+barW+1, yy, tRight, a.theme.muted, false)
	yy++
	// single-row buttons
	playLabel := "▶ PLAY"
	if playing {
		playLabel = "❚❚ PAUSE"
	}
	pw, mw, nw := 4, runeLen(playLabel)+2, 4
	totalBW := pw + 1 + mw + 1 + nw
	bx := maxInt(0, (a.w-totalBW)/2)
	a.btnPrev = a.miniButton(bx, yy, "<<", a.hover != nil && a.hover.Kind == "prev")
	a.btnPlay = a.miniButton(bx+pw+1, yy, playLabel, a.hover != nil && a.hover.Kind == "play")
	a.btnNext = a.miniButton(bx+pw+1+mw+1, yy, ">>", a.hover != nil && a.hover.Kind == "next")
	vol := int(a.conf.Volume)
	if a.engine != nil && a.engine.started {
		vol = int(st.Volume + 0.5)
	}
	volf := vol * 16 / 100
	if volf < 0 {
		volf = 0
	}
	if volf > 16 {
		volf = 16
	}
	volS := fmt.Sprintf("%s [%s%s] %d%%", a.t("volume_bar"), strings.Repeat("█", volf),
		strings.Repeat("▒", 16-volf), vol)
	if a.h >= 16 {
		yy++
		a.text(0, yy, volS, a.theme.fg, false)
		barStart := runeLen(a.t("volume_bar")) + 2
		a.volumeBBox = &bbox{X: barStart, Y: yy, W: 16, H: 1}
	}
	yy++
	footerH := 1
	topY := yy
	avail := a.h - footerH - topY
	if avail < 3 {
		avail = 3
	}
	bh := a.h * a.conf.MiniPanelHeightPct / 100
	if bh < 3 {
		bh = 3
	}
	const miniDiscMin = 5
	if avail-bh < miniDiscMin {
		bh = avail - miniDiscMin
		if bh < 3 {
			bh = 3
		}
	}
	if bh > avail {
		bh = avail
	}
	discH := avail - bh
	if discH >= 3 && a.w >= 10 {
		cols := minInt(a.w-4, discH*2)
		rows := cols / 2
		if rows > discH {
			rows = discH
			cols = rows * 2
		}
		if cols >= 6 && rows >= 3 {
			ax := maxInt(0, (a.w-cols)/2)
			ay := topY + (discH-rows)/2
			art := renderDisc(cols, rows, a.angle, a.conf.DiscStyle)
			a.drawArtRows(ax, ay, art)
			a.recordBBox = &bbox{X: ax, Y: ay, W: cols, H: rows}
		}
	}
	yy = topY + discH
	dq := a.displayQueue()
	curIdx := -1
	if len(a.mpdPlaylist) > 0 && st.HasPos {
		curIdx = st.PlaylistPos
	}
	a.drawPanel(0, yy, a.w, bh, fmt.Sprintf("%s · ffmpeg [%d]", a.t("queue"), len(dq)), true)
	a.queueBBox = &bbox{X: 0, Y: yy, W: a.w, H: bh}
	innerH := bh - 2
	if a.queueCursor >= len(dq) {
		a.queueCursor = maxInt(0, len(dq)-1)
	}
	if a.queueCursor < a.queueScroll {
		a.queueScroll = a.queueCursor
	}
	if innerH > 0 && a.queueCursor >= a.queueScroll+innerH {
		a.queueScroll = a.queueCursor - innerH + 1
	}
	if len(dq) == 0 {
		a.textMax(2, yy+1, a.t("queue_empty"), a.theme.muted, false, a.w-4)
	}
	for ri := 0; ri < innerH; ri++ {
		idx := a.queueScroll + ri
		if idx >= len(dq) {
			break
		}
		e := dq[idx]
		marker := " "
		if idx == curIdx {
			marker = "▶"
		}
		text := fmt.Sprintf("%s %d %s", marker, idx+1, firstNonEmpty(e.Title, e.Path))
		rowY := yy + 1 + ri
		if idx == a.queueCursor {
			for xx := 1; xx < a.w-1; xx++ {
				a.cellBg(xx, rowY, ' ', a.theme.bgDark, a.theme.accent, false)
			}
			for j, ch := range []rune(text) {
				if 1+j >= a.w-1 {
					break
				}
				a.cellBg(1+j, rowY, ch, a.theme.bgDark, a.theme.accent, false)
			}
		} else {
			fg := a.theme.fg
			if a.hover != nil && a.hover.Kind == "queue" && a.hover.Index == idx {
				fg = a.theme.accent
			}
			a.textMax(1, rowY, text, fg, idx == curIdx, a.w-4)
		}
	}
	msg := ""
	if time.Now().Before(a.statusUntil) {
		msg = a.statusMsg
	}
	footer := a.t("hints")
	if msg != "" {
		footer = msg + "   " + footer
	}
	a.textMax(0, a.h-1, footer, a.theme.muted, false, a.w)
}

func (a *App) drawPlayer() {
	a.screen.Clear()
	a.drawGradient()
	if a.engineErr != "" {
		a.textMax(2, 2, a.engineErr, a.theme.warn, true, a.w-4)
		a.text(2, 4, "s — settings, q — quit", a.theme.muted, false)
		return
	}
	if a.engine == nil || !a.engine.started {
		a.ensureEngine()
		if a.engineErr != "" {
			a.textMax(2, 2, a.engineErr, a.theme.warn, true, a.w-4)
			a.text(2, 4, "s — settings, q — quit", a.theme.muted, false)
			return
		}
	}
	st := a.engine.Snapshot()
	playing := a.engine.started && !st.Paused && st.FileLoaded
	footerH, topbarH := 1, 3
	titleH, waveH, barH, buttonsH := 2, 3, 1, 3
	vizH := 9
	if a.h < 45 {
		vizH = 6
	}
	if a.h < 38 {
		vizH = 4
	}
	vizEnabled := a.conf.VizStyle != "off"
	if !vizEnabled {
		vizH = 0
	}
	totalBars, cavaRem := cavaBarLayout(a.w)
	bars, levels, vizSrc := a.vizBars, a.vizLevels, a.vizSource
	if vizEnabled && a.focused {
		bars, levels, vizSrc = a.viz.Frame(totalBars, vizH, playing)
		a.vizBars, a.vizLevels, a.vizSource = bars, levels, vizSrc
	} else if vizEnabled && len(bars) == 0 {
		bars, levels, vizSrc = a.viz.Frame(totalBars, vizH, playing)
		a.vizBars, a.vizLevels, a.vizSource = bars, levels, vizSrc
	}
	if len(levels) == 0 {
		levels = make([]float64, nBands)
		vizSrc = "demo"
	}
	for i := 0; i < nBands; i++ {
		target := 0.0
		if i < len(levels) {
			target = levels[i]
		}
		if !vizEnabled || !a.focused {
			// Freeze visuals when hidden/off; keep last smoothed state.
			target = a.smoothed[i]
		}
		alpha := 0.14
		if target > a.smoothed[i] {
			alpha = 0.55
		}
		a.smoothed[i] += (target - a.smoothed[i]) * alpha
		if target > a.peaks[i]*0.97 {
			a.peaks[i] = target
		} else {
			a.peaks[i] *= 0.97
		}
	}
	singleHidden := a.singleMode && !a.singlePending
	panelsH := 0
	if !singleHidden {
		panelsH = a.h * a.conf.PanelHeightPct / 100
		if panelsH < 4 {
			panelsH = 4
		}
	}
	artH := a.h - topbarH - titleH - vizH - waveH - barH - buttonsH - panelsH - footerH
	if artH < 10 {
		artH = 10
		panelsH = maxInt(4, a.h-topbarH-artH-titleH-vizH-waveH-barH-buttonsH-footerH)
	}
	artCols := minInt(a.w-8, artH*2)
	artRows := artCols / 2
	if artRows > artH {
		artRows, artCols = artH, artH*2
	}
	if a.conf.DiscScale != 1.0 {
		artCols = int(float64(artCols) * a.conf.DiscScale)
		if maxCols := a.w - 8; artCols > maxCols {
			artCols = maxCols
		}
		artRows = artCols / 2
	}
	// DiscScale > 1 lets the artwork overflow its slot over the cava
	// bars below (the disc draws on the layer above them); the layout
	// underneath stays put. Cap the overflow at the title lines.
	if artRows > artH+vizH+titleH {
		artRows = artH + vizH + titleH
		artCols = artRows * 2
	}
	artX, artY := maxInt(0, (a.w-artCols)/2), topbarH
	// top bar: exit + settings buttons + status right
	exitText := "[q] " + a.t("quit_hint")
	a.exitBBox = a.drawButton(0, 0, runeLen(exitText)+4, exitText, a.theme.accent, a.hover != nil && a.hover.Kind == "exit")
	linkText := "[l] " + a.t("link")
	linkX := a.exitBBox.X + a.exitBBox.W + 1
	a.linkBBox = a.drawButton(linkX, 0, runeLen(linkText)+4, linkText, a.theme.muted, a.hover != nil && a.hover.Kind == "link")
	setText := "[*] " + a.t("settings_btn")
	setX := a.linkBBox.X + a.linkBBox.W + 1
	a.settingsBBox = a.drawButton(setX, 0, runeLen(setText)+4, setText, a.theme.muted, a.hover != nil && a.hover.Kind == "settings")
	vizLabel := vizSrc
	if !vizEnabled {
		vizLabel = "off"
	} else if !a.focused {
		vizLabel = "paused"
	}
	rightTop := fmt.Sprintf("%s: %s · %s: %s · viz %s", a.t("mode_word"), a.mode,
		a.t("artwork_word"), a.conf.Artwork, vizLabel)
	a.textMax(a.w-1-runeLen(rightTop), 0, rightTop, a.theme.muted, false, a.w/2)
	// artwork
	var rows [][]ArtCell
	if a.conf.Artwork == "sphere" {
		rows = renderSphere(artCols, artRows, a.smoothed, a.sphereYaw)
	} else {
		rows = renderDisc(artCols, artRows, a.angle, a.conf.DiscStyle)
	}
	// cava bars first: an oversized disc (DiscScale > 1) draws on the
	// layer above them and may overflow into this zone.
	barsY := artY + minInt(artRows, artH)
	if vizEnabled && vizH > 0 && len(bars) > 0 {
		a.drawCavaBars(barsY, vizH, cavaRem, bars)
	}
	a.drawArtRows(artX, artY, rows)
	a.recordBBox = &bbox{X: artX, Y: artY, W: artCols, H: artRows}

	// title + artist above progress
	meta := a.currentMeta()
	title := "—"
	if len(meta) > 0 {
		title = meta[0][1]
	}
	parts := []string{}
	for _, p := range meta[1:4] {
		if p[1] != "" && p[1] != "-" {
			parts = append(parts, p[1])
		}
	}
	sub := strings.Join(parts, " • ")
	if sub == "" {
		sub = "—"
	}
	ty := barsY + vizH
	a.textCenter(ty, title, a.theme.accent, true, a.w-8)
	a.textCenter(ty+1, sub, a.theme.muted, false, a.w-8)
	// waveform
	wy := ty + titleH
	ww := a.w - 4
	var levelsWave []int
	if a.waveformRaw != nil {
		key := fmt.Sprintf("%s|%d|%v", a.waveformFor, ww, a.conf.WaveformSmooth)
		if a.waveCacheKey != key {
			a.waveCacheKey = key
			a.waveCache = resampleWaveform(a.waveformRaw, ww, a.conf.WaveformSmooth)
		}
		levelsWave = a.waveCache
	} else {
		levelsWave = make([]int, ww)
	}
	displayPos := st.TimePos
	if a.dragging != nil && a.dragging.Moved && a.conf.Artwork != "sphere" && a.dragging.Duration > 0 {
		perTurn := 10.0
		if perTurn <= 0 {
			perTurn = 10
		}
		displayPos = a.dragging.StartPos + a.dragging.Total/(2*mathPi)*perTurn
		if displayPos < 0 {
			displayPos = 0
		}
		if displayPos > a.dragging.Duration {
			displayPos = a.dragging.Duration
		}
	}
	posFrac := 0.0
	if st.Duration > 0 {
		posFrac = displayPos / st.Duration
	}
	for ri := 0; ri < 3; ri++ {
		x := 2
		var runCh rune
		var runFg tcell.Color
		runStart := x
		flush := func(endX int) {
			if runCh != 0 && runCh != ' ' {
				for xx := runStart; xx < endX; xx++ {
					a.cell(xx, wy+ri, runCh, runFg, false)
				}
			}
		}
		for ci, lvl := range levelsWave {
			ch := waveformColumns[maxInt(0, minInt(5, lvl))][ri]
			played := float64(ci)/float64(maxInt(1, ww)) <= posFrac
			fgc := a.theme.muted
			if played {
				fgc = a.theme.accent
			}
			if ch != runCh || fgc != runFg {
				flush(x)
				runCh, runFg, runStart = ch, fgc, x
			}
			x++
		}
		flush(x)
	}
	a.waveformBBox = &bbox{X: 2, Y: wy, W: ww, H: waveH}
	// thick progress bar
	by2 := wy + waveH
	tLeft := "[" + fmtTime(displayPos) + "]"
	tRight := fmtTime(st.Duration)
	a.text(2, by2, tLeft, a.theme.accent, true)
	barX := 2 + runeLen(tLeft) + 1
	barW := maxInt(10, a.w-barX-runeLen(tRight)-3)
	headI := int(posFrac * float64(barW))
	if headI < 0 {
		headI = 0
	}
	if headI > barW-1 {
		headI = barW - 1
	}
	if headI > 0 {
		a.text(barX, by2, strings.Repeat("█", headI), a.theme.accent, false)
	}
	a.text(barX+headI, by2, "◆", a.theme.accent, true)
	if headI+1 < barW {
		a.text(barX+headI+1, by2, strings.Repeat("▒", barW-headI-1), a.theme.muted, false)
	}
	a.progressBBox = &bbox{X: barX, Y: by2, W: barW, H: 1}
	a.text(barX+barW+1, by2, tRight, a.theme.muted, false)
	// outlined transport buttons
	btnY := by2 + barH
	totalBW := 9 + 2 + 16 + 2 + 9
	bx := maxInt(0, (a.w-totalBW)/2)
	a.btnPrev = a.drawButton(bx, btnY, 9, "<<", a.theme.muted, a.hover != nil && a.hover.Kind == "prev")
	playLabel := "▶ PLAY"
	if playing {
		playLabel = "❚❚ PAUSE"
	}
	a.btnPlay = a.drawButton(bx+11, btnY, 16, playLabel, a.theme.accent, a.hover != nil && a.hover.Kind == "play")
	a.btnNext = a.drawButton(bx+29, btnY, 9, ">>", a.theme.muted, a.hover != nil && a.hover.Kind == "next")
	vol := int(a.conf.Volume)
	if a.engine != nil && a.engine.started {
		vol = int(st.Volume + 0.5)
	}
	volS := volumeBarStr(a.t("volume_bar"), vol)
	vx := maxInt(bx+totalBW+2, a.w-2-runeLen(volS))
	a.text(vx, btnY+1, volS, a.theme.fg, false)
	barStart := vx + runeLen(a.t("volume_bar")) + 2 // after "VOLUME BAR ["
	// volume bar is 16 chars wide inside brackets: [████████░░░░░░░░] 130%
	a.volumeBBox = &bbox{X: barStart, Y: btnY + 1, W: 16, H: 1}
	// queue panel (left) + downloads panel (right, informative only)
	py := btnY + buttonsH
	bh := maxInt(4, a.h-footerH-py)
	a.queueBBox = nil
	if a.singleMode {
		if a.singlePending {
			a.drawDownloadsPanel(0, py, a.w, bh)
		}
	} else {
		dlW := 26
		if a.w >= 120 {
			dlW = 32
		}
		queueW := a.w - dlW - 1
		dq := a.displayQueue()
		curIdx := -1
		if len(a.mpdPlaylist) > 0 && st.HasPos {
			curIdx = st.PlaylistPos
		} else if len(dq) > 0 && a.current != nil {
			for i, e := range dq {
				if sameEntry(e, *a.current) {
					curIdx = i
					break
				}
			}
		}
		if a.queueCursor >= len(dq) {
			a.queueCursor = maxInt(0, len(dq)-1)
		}
		a.drawPanel(0, py, queueW, bh, fmt.Sprintf("%s · ffmpeg [%d]", a.t("queue"), len(dq)), true)
		a.queueBBox = &bbox{X: 0, Y: py, W: queueW, H: bh}
		innerH := bh - 2
		if a.queueCursor < a.queueScroll {
			a.queueScroll = a.queueCursor
		}
		if innerH > 0 && a.queueCursor >= a.queueScroll+innerH {
			a.queueScroll = a.queueCursor - innerH + 1
		}
		if len(dq) == 0 {
			a.textMax(2, py+1, a.t("queue_empty"), a.theme.muted, false, queueW-4)
		}
		for ri := 0; ri < innerH; ri++ {
			idx := a.queueScroll + ri
			if idx >= len(dq) {
				break
			}
			e := dq[idx]
			dur := ""
			if e.Duration != nil {
				dur = fmtTime(*e.Duration)
			}
			marker := " "
			if idx == curIdx {
				marker = "▶"
			}
			text := fmt.Sprintf("%s %d %s", marker, idx+1, firstNonEmpty(e.Title, e.Path))
			yy := py + 1 + ri
			avail := queueW - 4 - runeLen(dur) - 1
			if idx == a.queueCursor {
				for xx := 1; xx < queueW-1; xx++ {
					a.cellBg(xx, yy, ' ', a.theme.bgDark, a.theme.accent, false)
				}
				for j, ch := range []rune(text) {
					if j >= avail || 1+j >= queueW-1 {
						break
					}
					a.cellBg(1+j, yy, ch, a.theme.bgDark, a.theme.accent, false)
				}
				if dur != "" {
					dx := queueW - 2 - runeLen(dur)
					for i, ch := range []rune(dur) {
						if dx+i >= 1 && dx+i < queueW-1 {
							a.cellBg(dx+i, yy, ch, a.theme.bgDark, a.theme.accent, false)
						}
					}
				}
			} else {
				fg := a.theme.fg
				if a.hover != nil && a.hover.Kind == "queue" && a.hover.Index == idx {
					fg = a.theme.accent
				} else if idx == curIdx {
					fg = a.theme.accent
				}
				a.textMax(1, yy, text, fg, idx == curIdx, avail)
				if dur != "" {
					a.text(queueW-2-runeLen(dur), yy, dur, a.theme.muted, false)
				}
			}
		}
		a.drawDownloadsPanel(queueW+1, py, dlW, bh)
	}
	// footer: status > hover hint > hints
	msg := ""
	if time.Now().Before(a.statusUntil) {
		msg = a.statusMsg
	}
	footer := a.t("hints")
	if msg != "" {
		footer = msg + "   " + footer
	} else if a.hover != nil {
		hints := map[string]string{"exit": "hover_exit", "link": "hover_link", "settings": "hover_settings", "prev": "hover_prev", "play": "hover_play",
			"next": "hover_next", "disc": "hover_disc", "wave": "hover_wave",
			"progress": "hover_wave", "queue": "hover_queue", "volume": "hover_volume"}
		if k, ok := hints[a.hover.Kind]; ok {
			footer = a.t(k) + "   " + footer
		}
	}
	a.textMax(2, a.h-1, footer, a.theme.muted, false, a.w-4)
}

// drawDownloadsPanel is the side downloads panel: informative only
// (not clickable), shows whatever is currently downloading to tmp.
func (a *App) drawDownloadsPanel(x, y, w, h int) {
	a.drawPanel(x, y, w, h, a.t("downloads_title"), false)
	items := a.dlSnapshot()
	if len(items) == 0 {
		a.textMax(x+2, y+1, a.t("downloading_nothing"), a.theme.muted, false, w-4)
		return
	}
	spinners := []rune{'|', '/', '-', '\\'}
	spin := spinners[int(time.Now().UnixMilli()/250)%len(spinners)]
	row := y + 1
	for _, d := range items {
		if row+1 > y+h-2 {
			break
		}
		prefix := string(spin) + " "
		fg := a.theme.fg
		if d.Done && !d.Failed {
			prefix = "✓ "
			fg = a.theme.accent
		} else if d.Failed {
			prefix = "✕ "
			fg = a.theme.warn
		}
		a.textMax(x+2, row, prefix+d.Title, fg, false, w-3)
		row++
		switch {
		case d.Cancelled:
			a.textMax(x+2, row, a.t("download_skipped"), a.theme.muted, false, w-4)
		case d.Failed:
			a.textMax(x+2, row, a.t("download_failed"), a.theme.warn, false, w-4)
		case d.Done:
			a.textMax(x+2, row, "100%", a.theme.accent, false, w-4)
		case d.HasPct:
			pct := d.Percent
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			bw := w - 12
			if bw < 4 {
				bw = 4
			}
			filled := int(pct / 100 * float64(bw))
			bar := "[" + strings.Repeat("█", filled) + strings.Repeat("░", bw-filled) + "]"
			label := fmt.Sprintf("%s %.0f%%", bar, pct)
			if d.Retry > 1 {
				label += " ↻"
			}
			a.textMax(x+2, row, label, a.theme.accent, false, w-3)
		default:
			elapsed := int(time.Since(d.Started).Seconds())
			label := fmt.Sprintf("%s %ds", string(spin), elapsed)
			if d.Retry > 1 {
				label += " · " + fmt.Sprintf(a.t("dl_retry"), d.Retry)
			}
			a.textMax(x+2, row, label, a.theme.muted, false, w-4)
		}
		row++
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (a *App) drawSettings() {
	a.screen.Clear()
	a.drawGradient()
	a.setRowBBoxes = nil
	a.setCatBBoxes = nil
	a.setDialogOptionBBoxes = nil
	conf := &a.conf
	listW := a.w - 4
	preview := a.w >= 120
	if preview {
		listW = a.w * 55 / 100
	}
	listX, listY := 2, 3
	listH := a.h - listY - 2
	if listH < 6 {
		listH = 6
	}
	// header: title and save indicator
	a.text(2, 0, a.t("settings"), a.theme.accent, true)
	if ind, visible, isErr := a.savedIndicator(); visible {
		fg := a.theme.accent2
		if isErr {
			fg = a.theme.warn
		}
		maxW := a.w / 2
		drawW := runeLen(ind)
		if drawW > maxW {
			drawW = maxW
		}
		a.textMax(a.w-2-drawW, 0, ind, fg, isErr, maxW)
	}
	// category tabs
	tabX := 2
	for ci, cat := range settingsCategories {
		label := a.t(cat.TitleKey)
		if ci == 0 {
			arrow := "← "
			a.text(tabX, 1, arrow, a.theme.muted, false)
			tabX += runeLen(arrow)
		}
		w := runeLen(label) + 2
		if ci == a.settingsCat {
			for i := 0; i < w; i++ {
				a.cellBg(tabX+i, 1, ' ', a.theme.bgDark, a.theme.accent, false)
			}
			for i, ch := range []rune(label) {
				a.cellBg(tabX+1+i, 1, ch, a.theme.bgDark, a.theme.accent, true)
			}
		} else if a.hover != nil && a.hover.Kind == "set_cat" && a.hover.Index == ci {
			a.textMax(tabX+1, 1, label, a.theme.accent, true, w)
		} else {
			a.textMax(tabX+1, 1, label, a.theme.muted, false, w)
		}
		a.setCatBBoxes = append(a.setCatBBoxes, &bbox{X: tabX, Y: 1, W: w, H: 1})
		tabX += w
		if ci == len(settingsCategories)-1 {
			a.text(tabX, 1, " →", a.theme.muted, false)
			tabX += 2
		} else {
			a.text(tabX, 1, " │ ", a.theme.muted, false)
			tabX += 3
		}
	}
	a.drawPanel(listX, listY, listW, listH, a.t("settings"), true)
	rows := a.settingsRowsFor(conf)
	a.setRowBBoxes = make([]*bbox, len(rows))
	if a.settingsIndex >= len(rows) {
		a.settingsIndex = len(rows) - 1
	}
	if a.settingsIndex < 0 {
		a.settingsIndex = 0
	}
	y := listY + 1
	innerH := listH - 2
	start := 0
	if a.settingsIndex >= innerH {
		start = a.settingsIndex - innerH + 1
	}
	if start > len(rows)-innerH {
		start = maxInt(0, len(rows)-innerH)
	}
	for i := 0; i < innerH && start+i < len(rows); i++ {
		idx := start + i
		row := rows[idx]
		cur := "  "
		if idx == a.settingsIndex {
			cur = "▶ "
		}
		line := cur + row.Label + ": " + row.Value
		rowY := y + i
		if idx == a.settingsIndex {
			for xx := listX + 1; xx < listX+listW-1; xx++ {
				a.cellBg(xx, rowY, ' ', a.theme.bgDark, a.theme.accent, false)
			}
			for j, ch := range []rune(line) {
				if listX+1+j >= listX+listW-1 {
					break
				}
				a.cellBg(listX+1+j, rowY, ch, a.theme.bgDark, a.theme.accent, false)
			}
		} else {
			fg := a.theme.fg
			if a.hover != nil && a.hover.Kind == "set_row" && a.hover.Index == idx {
				fg = a.theme.accent
			}
			a.textMax(listX+2, rowY, line, fg, false, listW-4)
		}
		a.setRowBBoxes[idx] = &bbox{X: listX + 1, Y: rowY, W: listW - 2, H: 1}
	}
	if preview {
		px := listX + listW + 2
		pw := a.w - px - 2
		a.drawPanel(px, listY, pw, listH, a.t("artwork"), false)
		acols := pw - 6
		arows := listH - 8
		if arows > 16 {
			arows = 16
		}
		if acols > arows*2 {
			acols = arows * 2
		}
		if acols >= 6 && arows >= 3 {
			ax := px + (pw-acols)/2
			ay := listY + 2
			var prows [][]ArtCell
			if conf.Artwork == "sphere" {
				prows = renderSphere(acols, arows, a.smoothed, 0.5)
			} else {
				prows = renderDisc(acols, arows, 0.7, conf.DiscStyle)
			}
			a.drawArtRows(ax, ay, prows)
			infoY := ay + arows + 1
			info1 := conf.Theme + " · " + conf.DiscStyle
			a.text(px+(pw-runeLen(info1))/2, infoY, info1, a.theme.muted, false)
			info2 := conf.GradStyle + " · " + conf.BorderStyle
			a.text(px+(pw-runeLen(info2))/2, infoY+1, info2, a.theme.muted, false)
		}
	}
	a.textMax(2, a.h-1, a.t("settings_hints"), a.theme.muted, false, a.w-4)
	if a.settingsDialog != nil {
		a.drawSettingsDialog()
	}
}

func (a *App) drawModalBox(x, y, w, h int, title string) {
	if w < 8 || h < 4 {
		return
	}
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			a.cellBg(xx, yy, ' ', a.theme.fg, a.theme.bgDark, false)
		}
	}
	for xx := x; xx < x+w; xx++ {
		a.cellBg(xx, y, '─', a.theme.accent, a.theme.bgDark, false)
		a.cellBg(xx, y+h-1, '─', a.theme.accent, a.theme.bgDark, false)
	}
	for yy := y; yy < y+h; yy++ {
		a.cellBg(x, yy, '│', a.theme.accent, a.theme.bgDark, false)
		a.cellBg(x+w-1, yy, '│', a.theme.accent, a.theme.bgDark, false)
	}
	a.cellBg(x, y, '┌', a.theme.accent, a.theme.bgDark, false)
	a.cellBg(x+w-1, y, '┐', a.theme.accent, a.theme.bgDark, false)
	a.cellBg(x, y+h-1, '└', a.theme.accent, a.theme.bgDark, false)
	a.cellBg(x+w-1, y+h-1, '┘', a.theme.accent, a.theme.bgDark, false)
	if title != "" {
		a.textBg(x+2, y+1, clipRunes(title, w-4), a.theme.accent, a.theme.bgDark, true)
	}
}

func (a *App) textBg(x, y int, s string, fg, bg tcell.Color, bold bool) {
	for _, r := range s {
		a.cellBg(x, y, r, fg, bg, bold)
		x++
	}
}

func wrapRunes(s string, width int) []string {
	if s == "" {
		return nil
	}
	if width < 1 {
		width = 1
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	lines := []string{}
	cur := ""
	for _, w := range words {
		r := []rune(w)
		for len(r) > width {
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
			}
			lines = append(lines, string(r[:width]))
			r = r[width:]
		}
		if len(r) == 0 {
			continue
		}
		cand := string(r)
		if cur != "" {
			cand = cur + " " + string(r)
		}
		if runeLen(cand) <= width {
			cur = cand
		} else {
			lines = append(lines, cur)
			cur = string(r)
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}

func (a *App) drawSettingsDialog() {
	d := a.settingsDialog
	if d == nil {
		return
	}
	a.setDialogOptionBBoxes = nil
	maxW := a.w - 8
	switch d.Kind {
	case "select", "confirm":
		if len(d.Options) == 0 {
			return
		}
		boxW := runeLen(d.Title) + 6
		if l := runeLen(d.Message) + 4; l > boxW {
			boxW = l
		}
		for _, o := range d.Options {
			if l := runeLen(o.Label) + 8; l > boxW {
				boxW = l
			}
		}
		if boxW > maxW {
			boxW = maxW
		}
		if boxW < 24 {
			boxW = 24
		}
		msgLines := wrapRunes(d.Message, boxW-4)
		boxH := len(d.Options) + 4 + len(msgLines)
		x0 := (a.w - boxW) / 2
		y0 := (a.h - boxH) / 2
		if x0 < 1 {
			x0 = 1
		}
		if y0 < 1 {
			y0 = 1
		}
		a.drawModalBox(x0, y0, boxW, boxH, d.Title)
		rowBase := 2
		for i, line := range msgLines {
			a.textBg(x0+2, y0+2+i, line, a.theme.fg, a.theme.bgDark, false)
		}
		rowBase += len(msgLines)
		for i, o := range d.Options {
			rowY := y0 + rowBase + i
			mark := "  "
			if i == d.Index {
				mark = "▶ "
			}
			label := mark + o.Label
			if i == d.Index {
				for xx := x0 + 1; xx < x0+boxW-1; xx++ {
					a.cellBg(xx, rowY, ' ', a.theme.bgDark, a.theme.accent, false)
				}
				a.textBg(x0+2, rowY, clipRunes(label, boxW-4), a.theme.bgDark, a.theme.accent, true)
			} else if a.hover != nil && a.hover.Kind == "set_opt" && a.hover.Index == i {
				a.textBg(x0+2, rowY, clipRunes(label, boxW-4), a.theme.accent, a.theme.bgDark, false)
			} else {
				a.textBg(x0+2, rowY, clipRunes(label, boxW-4), a.theme.fg, a.theme.bgDark, false)
			}
			a.setDialogOptionBBoxes = append(a.setDialogOptionBBoxes, &bbox{X: x0 + 1, Y: rowY, W: boxW - 2, H: 1})
		}
		a.textBg(x0+2, y0+boxH-2, clipRunes("↑↓ · Enter · Esc", boxW-4), a.theme.muted, a.theme.bgDark, false)
	case "input":
		boxW := 44
		if boxW > maxW {
			boxW = maxW
		}
		if boxW < 24 {
			boxW = 24
		}
		boxH := 7
		if d.Err != "" {
			boxH = 8
		}
		x0 := (a.w - boxW) / 2
		y0 := (a.h - boxH) / 2
		if x0 < 1 {
			x0 = 1
		}
		if y0 < 1 {
			y0 = 1
		}
		a.drawModalBox(x0, y0, boxW, boxH, d.Title)
		field := string(d.Input) + "▌"
		for xx := x0 + 1; xx < x0+boxW-1; xx++ {
			a.cellBg(xx, y0+2, ' ', a.theme.fg, a.theme.bgDark, false)
			a.cellBg(xx, y0+3, ' ', a.theme.fg, a.theme.bgDark, false)
		}
		a.textBg(x0+2, y0+2, clipRunes(field, boxW-4), a.theme.accent, a.theme.bgDark, true)
		a.textBg(x0+2, y0+4, clipRunes(a.t("custom_hint"), boxW-4), a.theme.muted, a.theme.bgDark, false)
		if d.Err != "" {
			a.textBg(x0+2, y0+5, clipRunes(d.Err, boxW-4), a.theme.warn, a.theme.bgDark, false)
		}
	case "info":
		boxW := 66
		for _, ln := range d.Lines {
			if l := runeLen(ln) + 4; l > boxW {
				boxW = l
			}
		}
		if boxW > maxW {
			boxW = maxW
		}
		if boxW < 24 {
			boxW = 24
		}
		boxH := len(d.Lines) + 4
		x0 := (a.w - boxW) / 2
		y0 := (a.h - boxH) / 2
		if x0 < 1 {
			x0 = 1
		}
		if y0 < 1 {
			y0 = 1
		}
		a.drawModalBox(x0, y0, boxW, boxH, d.Title)
		for i, ln := range d.Lines {
			a.textBg(x0+2, y0+2+i, clipRunes(ln, boxW-4), a.theme.fg, a.theme.bgDark, false)
		}
		a.textBg(x0+2, y0+boxH-2, clipRunes("Esc / Enter", boxW-4), a.theme.muted, a.theme.bgDark, false)
	}
}

func (a *App) drawLinkModal() {
	a.linkLaunchBBox = nil
	a.linkChoiceVideoBBox = nil
	a.linkChoicePlaylistBBox = nil
	info := classifyLink(string(a.linkBuffer))
	boxW := a.w - 12
	if boxW > 84 {
		boxW = 84
	}
	if boxW < 40 {
		boxW = a.w - 4
	}
	if boxW < 20 {
		boxW = 20
	}
	boxH := 11
	if info.Kind == "video_playlist" {
		boxH = 13
	}
	x0 := (a.w - boxW) / 2
	y0 := (a.h - boxH) / 2
	if x0 < 1 {
		x0 = 1
	}
	if y0 < 1 {
		y0 = 1
	}
	a.drawModalBox(x0, y0, boxW, boxH, a.t("link_title"))
	// field
	fieldText := a.t("link_field")
	a.textBg(x0+2, y0+2, clipRunes(fieldText, boxW-4), a.theme.muted, a.theme.bgDark, false)
	for xx := x0 + 1; xx < x0+boxW-1; xx++ {
		a.cellBg(xx, y0+3, ' ', a.theme.fg, a.theme.bgDark, false)
	}
	val := string(a.linkBuffer) + "▌"
	avail := boxW - 4
	runes := []rune(val)
	if len(runes) > avail {
		runes = runes[len(runes)-avail:]
	}
	a.textBg(x0+2, y0+3, string(runes), a.theme.accent, a.theme.bgDark, true)
	// detection hint
	hint := a.t(info.HintKey)
	if strings.TrimSpace(string(a.linkBuffer)) == "" {
		hint = ""
	}
	if hint != "" {
		fg := a.theme.fg
		if info.Kind == "unknown" {
			fg = a.theme.warn
		}
		a.textBg(x0+2, y0+4, clipRunes(hint, boxW-4), fg, a.theme.bgDark, false)
	}
	// video-in-playlist choice
	if info.Kind == "video_playlist" {
		vLabel := a.t("link_only_video")
		pLabel := a.t("link_whole_playlist")
		vX := x0 + 2
		vW := runeLen(vLabel) + 4
		pX := vX + vW + 2
		pW := runeLen(pLabel) + 4
		if a.linkMode == "playlist" {
			a.textBg(vX, y0+6, "○ "+vLabel, a.theme.muted, a.theme.bgDark, false)
			a.textBg(pX, y0+6, "● "+pLabel, a.theme.accent, a.theme.bgDark, true)
		} else {
			a.textBg(vX, y0+6, "● "+vLabel, a.theme.accent, a.theme.bgDark, true)
			a.textBg(pX, y0+6, "○ "+pLabel, a.theme.muted, a.theme.bgDark, false)
		}
		a.linkChoiceVideoBBox = &bbox{X: vX, Y: y0 + 6, W: vW, H: 1}
		a.linkChoicePlaylistBBox = &bbox{X: pX, Y: y0 + 6, W: pW, H: 1}
	}
	// launch button
	launchLabel := a.t("link_launch")
	btnW := runeLen(launchLabel) + 6
	if btnW > boxW-4 {
		btnW = boxW - 4
	}
	btnX := x0 + (boxW-btnW)/2
	btnY := y0 + boxH - 4
	for i := 0; i < btnW; i++ {
		a.cellBg(btnX+i, btnY, '─', a.theme.accent, a.theme.accent, false)
		a.cellBg(btnX+i, btnY+2, '─', a.theme.accent, a.theme.accent, false)
	}
	for i := 1; i < btnW-1; i++ {
		a.cellBg(btnX+i, btnY+1, ' ', a.theme.bgDark, a.theme.accent, true)
	}
	a.textBg(btnX+(btnW-runeLen(launchLabel))/2, btnY+1, clipRunes(launchLabel, btnW-2), a.theme.bgDark, a.theme.accent, true)
	a.linkLaunchBBox = &bbox{X: btnX, Y: btnY, W: btnW, H: 3}
	// error / footer
	if a.linkErr != "" {
		a.textBg(x0+2, btnY-1, clipRunes(a.linkErr, boxW-4), a.theme.warn, a.theme.bgDark, true)
	} else {
		a.textBg(x0+2, btnY-1, clipRunes(a.t("link_modal_hint"), boxW-4), a.theme.muted, a.theme.bgDark, false)
	}
}

func (a *App) drawHelp() {
	lines := []string{
		"p / SPACE — play/pause        n / b — next / prev",
		"← / → — seek ∓5s              1 / 2 — volume ±5%",
		"↑ / ↓ — queue cursor          Enter — play selected queue item",
		"d — remove from playlist      u / D — move queue item up/down",
		"m — play mode cycle           x — mute      w — waveform smooth/raw",
		"y — save stream locally       l — link        r — refresh current",
		"s — settings                 t — console log   ? — this help",
		"mouse: click buttons, drag disc — scrub, click disc — pause",
		"wheel over disc/waveform — seek, over volume — volume",
		"right-click disc — mode, right-click queue row — remove",
		"Esc — cursor to playing       q — quit",
	}
	bw := a.w - 4
	if bw > 76 {
		bw = 76
	}
	bh := len(lines) + 4
	x0 := (a.w - bw) / 2
	y0 := (a.h - bh) / 2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	for yy := y0; yy < y0+bh && yy < a.h; yy++ {
		for xx := x0; xx < x0+bw && xx < a.w; xx++ {
			a.cellBg(xx, yy, ' ', a.theme.fg, a.theme.accent, false)
		}
	}
	for i, line := range lines {
		a.textMax(x0+3, y0+2+i, line, a.theme.bgDark, false, bw-6)
	}
}

func (a *App) drawLog() {
	a.screen.Clear()
	a.drawGradient()
	a.text(2, 0, a.t("log_title")+" (t/Esc)", a.theme.accent, true)
	rows := a.h - 3
	end := len(a.logs) - a.logScroll
	start := end - rows
	if start < 0 {
		start = 0
	}
	for i, line := range a.logs[start:end] {
		if 2+i >= a.h {
			break
		}
		a.textMax(2, 2+i, line, a.theme.fg, false, a.w-4)
	}
}
