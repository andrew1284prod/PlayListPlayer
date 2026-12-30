package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"
)

func (a *App) applyRuntimeConf() {
	if a.engine == nil || !a.engine.started {
		return
	}
	a.engine.Command(2*time.Second, "set_property", "volume", a.conf.Volume)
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
	case 'l', 'L':
		a.openLinkModal()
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
		{"exit", a.exitBBox}, {"link", a.linkBBox}, {"settings", a.settingsBBox}, {"prev", a.btnPrev}, {"play", a.btnPlay}, {"next", a.btnNext},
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
	if a.linkBBox != nil && a.linkBBox.contains(x, y) {
		a.openLinkModal()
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
	} else {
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
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	frameTimer := time.NewTimer(a.frameInterval())
	defer frameTimer.Stop()
	lastTick := time.Now()
	lastDraw := time.Time{}
	dirty := true
	a.w, a.h = screen.Size()
	for {
		if dirty {
			start := time.Now()
			a.draw()
			lastDraw = start
			dirty = false
			now := time.Now()
			next := start.Add(a.frameInterval())
			if !next.After(now) {
				next = now.Add(a.frameInterval())
			}
			resetTimer(frameTimer, next.Sub(now))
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
					} else if a.screenName == "player" && a.showLink {
						a.handleLinkMouse(pendingMouse)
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
						} else if a.screenName == "player" && a.showLink {
							a.handleLinkMouse(e)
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
			dirty = true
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
		case <-frameTimer.C:
			if a.focused {
				dirty = true
			} else {
				wait := time.Second - time.Since(lastDraw)
				if wait <= 0 {
					dirty = true
				} else {
					resetTimer(frameTimer, wait)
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
			a.text(0, 0, a.t("too_small"), a.theme.warn, true)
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
		if a.showLink {
			a.drawLinkModal()
		}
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
	if a.showLink && a.screenName == "player" {
		a.handleLinkKey(ev)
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
