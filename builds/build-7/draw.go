package main

import (
	"fmt"
	"math"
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

// volumeBarStr clamps vol to the 0..16 block range (mpv volume goes to 130).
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
	conf := a.conf
	if a.draft != nil {
		conf = *a.draft
	}
	rows := a.settingsRowsFor(&conf)
	if a.settingsIndex >= len(rows) {
		a.settingsIndex = len(rows) - 1
	}
	if a.settingsIndex < 0 {
		a.settingsIndex = 0
	}
	title := a.t("settings")
	a.textMax(0, 0, title, a.theme.accent, true, a.w)
	hint := "s/" + a.t("saved") + " Esc " + a.t("back")
	a.textMax(0, a.h-1, hint, a.theme.muted, false, a.w)
	a.setListX = 0
	a.setListW = a.w
	a.setListY = 2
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
		value := row.Value
		if a.editingKey == row.Key {
			value = string(a.urlBuffer) + "▌"
		}
		line := cur + row.Label + ": " + value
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
	a.setBtnSave = nil
	a.setBtnCancel = nil
}

func (a *App) drawMini() {
	a.screen.Clear()
	a.drawGradient()
	a.recordBBox = nil
	a.waveformBBox = nil
	a.progressBBox = nil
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
	}
	yy++
	// queue panel filling the rest
	footerH := 1
	bh := a.h - footerH - yy
	if bh < 3 {
		bh = 3
	}
	dq := a.displayQueue()
	curIdx := -1
	if len(a.mpdPlaylist) > 0 && st.HasPos {
		curIdx = st.PlaylistPos
	}
	a.drawPanel(0, yy, a.w, bh, fmt.Sprintf("%s · mpv [%d]", a.t("queue"), len(dq)), true)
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

func hexRGB255(s string) (int, int, int) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return 128, 128, 128
	}
	v := func(i int) int {
		n := 0
		for _, ch := range s[i : i+2] {
			n *= 16
			switch {
			case ch >= '0' && ch <= '9':
				n += int(ch - '0')
			case ch >= 'a' && ch <= 'f':
				n += int(ch-'a') + 10
			case ch >= 'A' && ch <= 'F':
				n += int(ch-'A') + 10
			}
		}
		return n
	}
	return v(0), v(2), v(4)
}

func lerpHexColor(c1, c2 string, t float64) tcell.Color {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	r1, g1, b1 := hexRGB255(c1)
	r2, g2, b2 := hexRGB255(c2)
	mix := func(a, b int) int32 { return int32(float64(a) + (float64(b)-float64(a))*t) }
	return tcell.NewRGBColor(mix(r1, r2), mix(g1, g2), mix(b1, b2))
}

// vizGradient maps bar depth 0..1 (bottom..top) onto the theme ramp:
// accent2 -> accent -> warn.
func (a *App) vizGradient(depth float64) tcell.Color {
	c := a.theme.c
	switch {
	case depth < 0.55:
		return lerpHexColor(c.Accent2, c.Accent, depth/0.55)
	case depth < 0.85:
		return lerpHexColor(c.Accent, c.Warn, (depth-0.55)/0.3)
	default:
		return lerpHexColor(c.Warn, c.Fg, (depth-0.85)/0.15)
	}
}

// drawVizLayer draws the cava-style full-width bar layer directly under
// the artwork: discrete vertical bars (bar + gap) mapped log-wise from
// the bands, gradient along each bar, peak dots held on top.
// Styles: bars (cava), segments (gapped rows), spectrum (height colors).
func (a *App) drawVizLayer(y, h int) {
	if h <= 0 || a.w <= 8 {
		return
	}
	style := a.conf.VizStyle
	barW, gap := 2, 1
	if a.w < 120 {
		barW = 1
	}
	nBars := (a.w + gap) / (barW + gap)
	boost := func(v float64) float64 {
		// gamma/gain: raw band levels decay fast with frequency; without
		// this the right (high) half would sit at zero forever
		return math.Min(1, math.Pow(math.Max(0, math.Min(1, v)), 0.4)*1.9)
	}
	for i := 0; i < nBars; i++ {
		pos := 0.0
		if nBars > 1 {
			pos = float64(i) / float64(nBars-1) * float64(nBands-1)
		}
		lo := int(pos)
		hi := lo + 1
		if hi >= nBands {
			hi = nBands - 1
		}
		frac := pos - float64(lo)
		lvl := boost(a.smoothed[lo]*(1-frac) + a.smoothed[hi]*frac)
		peak := boost(a.peaks[lo]*(1-frac) + a.peaks[hi]*frac)
		bh := int(lvl*float64(h*2) + 0.5) // in half-rows
		if bh > h*2 {
			bh = h * 2
		}
		x0 := i * (barW + gap)
		// Half-block pixels: 2 sub-rows per cell, truecolor gradient
		// accent2 (bottom) -> accent -> warn (top) from the theme.
		// A filled cell uses '▀' with fg=upper color, bg=lower color.
		bh2 := bh
		if lvl > 0 && bh2 == 0 {
			bh2 = 1
		}
		for cellRow := 0; cellRow < h; cellRow++ {
			subLow := cellRow * 2
			if subLow >= bh2 {
				break
			}
			if style == "segments" && cellRow%2 == 1 {
				continue
			}
			row := y + h - 1 - cellRow
			lowFilled := bh2 > subLow
			highFilled := bh2 > subLow+1
			loCol := a.vizGradient(float64(subLow) / float64(maxInt(1, h*2-1)))
			hiCol := a.vizGradient(float64(subLow+1) / float64(maxInt(1, h*2-1)))
			for xx := x0; xx < x0+barW && xx < a.w; xx++ {
				switch {
				case lowFilled && highFilled:
					a.cellBg(xx, row, '▀', hiCol, loCol, false)
				case lowFilled:
					a.cellBg(xx, row, '▄', loCol, a.theme.bgDark, false)
				}
			}
		}
		ph2 := int(peak*float64(h*2) + 0.5)
		if ph2 > bh2 && ph2 > 0 {
			prow := y + h - 1 - (ph2-1)/2
			if prow >= y && prow < y+h {
				for xx := x0; xx < x0+barW && xx < a.w; xx++ {
					a.cellBg(xx, prow, '▀', a.theme.warn, a.theme.bgDark, false)
				}
			}
		}
	}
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
	levels, vizSrc := a.viz.GetLevels(playing)
	for i := 0; i < nBands; i++ {
		target := 0.0
		if i < len(levels) {
			target = levels[i]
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
	footerH, topbarH := 1, 3
	titleH, waveH, barH, buttonsH := 2, 3, 1, 3
	dq0 := a.displayQueue()
	panelsH := len(dq0) + 2
	if panelsH < 6 {
		panelsH = 6
	}
	if maxPanels := a.h * 30 / 100; panelsH > maxPanels {
		panelsH = maxPanels
	}
	if panelsH < 4 {
		panelsH = 4
	}
	vizH := 9
	if a.h < 45 {
		vizH = 6
	}
	if a.h < 38 {
		vizH = 4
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
	if a.conf.DiscScale < 1.0 {
		artCols = int(float64(artCols) * a.conf.DiscScale)
		artRows = artCols / 2
	}
	artX, artY := maxInt(0, (a.w-artCols)/2), topbarH
	// top bar: exit + settings buttons + status right
	exitText := "[q] " + a.t("quit_hint")
	a.exitBBox = a.drawButton(0, 0, runeLen(exitText)+4, exitText, a.theme.accent, a.hover != nil && a.hover.Kind == "exit")
	setText := "[*] " + a.t("settings_btn")
	setX := a.exitBBox.X + a.exitBBox.W + 1
	a.settingsBBox = a.drawButton(setX, 0, runeLen(setText)+4, setText, a.theme.muted, a.hover != nil && a.hover.Kind == "settings")
	rightTop := fmt.Sprintf("%s: %s · %s: %s · viz %s", a.t("mode_word"), a.mode,
		a.t("artwork_word"), a.conf.Artwork, vizSrc)
	a.textMax(a.w-1-runeLen(rightTop), 0, rightTop, a.theme.muted, false, a.w/2)
	// artwork
	var rows [][]ArtCell
	if a.conf.Artwork == "sphere" {
		rows = renderSphere(artCols, artRows, a.smoothed, a.sphereYaw)
	} else {
		rows = renderDisc(artCols, artRows, a.angle, a.conf.DiscStyle)
	}
	a.drawArtRows(artX, artY, rows)
	a.recordBBox = &bbox{X: artX, Y: artY, W: artCols, H: artRows}
	// full-width visualizer layer directly under the artwork
	a.drawVizLayer(artY+artRows, vizH)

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
	ty := artY + artRows + vizH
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
	// queue panel (mpd playlist mirror), full width
	py := btnY + buttonsH
	bh := maxInt(4, a.h-footerH-py)
	dq := a.displayQueue()
	curIdx := -1
	if len(a.mpdPlaylist) > 0 && st.HasPos {
		curIdx = st.PlaylistPos
	} else if len(dq) > 0 && a.current != nil {
		for i, e := range dq {
			if e.Path == a.current.Path {
				curIdx = i
				break
			}
		}
	}
	if a.queueCursor >= len(dq) {
		a.queueCursor = maxInt(0, len(dq)-1)
	}
	a.drawPanel(0, py, a.w, bh, fmt.Sprintf("%s · mpv [%d]", a.t("queue"), len(dq)), true)
	a.queueBBox = &bbox{X: 0, Y: py, W: a.w, H: bh}
	innerH := bh - 2
	if a.queueCursor < a.queueScroll {
		a.queueScroll = a.queueCursor
	}
	if innerH > 0 && a.queueCursor >= a.queueScroll+innerH {
		a.queueScroll = a.queueCursor - innerH + 1
	}
	if len(dq) == 0 {
		a.textMax(2, py+1, a.t("queue_empty"), a.theme.muted, false, a.w-4)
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
		avail := a.w - 4 - runeLen(dur) - 1
		if idx == a.queueCursor {
			for xx := 1; xx < a.w-1; xx++ {
				a.cellBg(xx, yy, ' ', a.theme.bgDark, a.theme.accent, false)
			}
			a.textMax(1, yy, text, a.theme.bgDark, false, avail)
			if dur != "" {
				// draw inverted duration manually
				for i, ch := range []rune(dur) {
					a.cellBg(a.w-2-len([]rune(dur))+i, yy, ch, a.theme.bgDark, a.theme.accent, false)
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
				a.text(a.w-2-runeLen(dur), yy, dur, a.theme.muted, false)
			}
		}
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
		hints := map[string]string{"exit": "hover_exit", "settings": "hover_settings", "prev": "hover_prev", "play": "hover_play",
			"next": "hover_next", "disc": "hover_disc", "wave": "hover_wave",
			"progress": "hover_wave", "queue": "hover_queue", "volume": "hover_volume"}
		if k, ok := hints[a.hover.Kind]; ok {
			footer = a.t(k) + "   " + footer
		}
	}
	a.textMax(2, a.h-1, footer, a.theme.muted, false, a.w-4)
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
	conf := a.conf
	if a.draft != nil {
		conf = *a.draft
	}
	listW := a.w - 4
	preview := a.w >= 120
	if preview {
		listW = a.w * 55 / 100
	}
	listX, listY := 2, 2
	listH := a.h - 7
	if listH < 6 {
		listH = 6
	}
	a.drawPanel(listX, listY, listW, listH, a.t("settings"), true)
	a.setListY = listY + 2
	a.setListX = listX + 1
	a.setListW = listW - 2
	rows := a.settingsRowsFor(&conf)
	if a.settingsIndex >= len(rows) {
		a.settingsIndex = len(rows) - 1
	}
	y := listY + 2
	for i, row := range rows {
		if y >= listY+listH-1 {
			break
		}
		cur := "  "
		if i == a.settingsIndex {
			cur = "▶ "
		}
		value := row.Value
		if a.editingKey == row.Key {
			value = string(a.urlBuffer) + "▌"
		}
		line := cur + row.Label + ": " + value
		if i == a.settingsIndex {
			for xx := listX + 1; xx < listX+listW-1; xx++ {
				a.cellBg(xx, y, ' ', a.theme.bgDark, a.theme.accent, false)
			}
			for j, ch := range []rune(line) {
				if listX+1+j >= listX+listW-1 {
					break
				}
				a.cellBg(listX+1+j, y, ch, a.theme.bgDark, a.theme.accent, false)
			}
		} else {
			a.textMax(listX+2, y, line, a.theme.fg, false, listW-4)
		}
		y++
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
	btnY := a.h - 4
	saveLabel := "s " + a.t("saved")
	cancelLabel := "Esc " + a.t("back")
	sw := runeLen(saveLabel) + 4
	cw := runeLen(cancelLabel) + 4
	total := sw + 2 + cw
	bx := (a.w - total) / 2
	if bx < 0 {
		bx = 0
	}
	a.setBtnSave = a.drawButton(bx, btnY, sw, saveLabel, a.theme.accent, a.hover != nil && a.hover.Kind == "set_save")
	a.setBtnCancel = a.drawButton(bx+sw+2, btnY, cw, cancelLabel, a.theme.muted, a.hover != nil && a.hover.Kind == "set_cancel")
	if a.statusMsg != "" && time.Now().Before(a.statusUntil) {
		a.textMax(2, a.h-1, a.statusMsg, a.theme.accent2, false, a.w-4)
	} else {
		a.textMax(2, a.h-1, a.t("settings_save")+"  ·  "+a.t("edit_hint"), a.theme.muted, false, a.w-4)
	}
}

func (a *App) drawHelp() {
	lines := []string{
		"p / SPACE — play/pause        n / b — next / prev",
		"← / → — seek ∓5s              1 / 2 — volume ±5%",
		"↑ / ↓ — queue cursor          Enter — play selected queue item",
		"d — remove from playlist      u / D — move queue item up/down",
		"m — play mode cycle           x — mute      w — waveform smooth/raw",
		"y — save stream locally       l — refresh current",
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
