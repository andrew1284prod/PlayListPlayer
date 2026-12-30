package main

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const fallbackRefreshHz = 60

var (
	refreshOnce sync.Once
	refreshHz   = float64(fallbackRefreshHz)
	refreshRe   = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*Hz`)
)

func monitorRefreshHz() float64 {
	refreshOnce.Do(func() {
		if hz := detectRefreshHz(); hz >= 24 && hz <= 480 {
			refreshHz = hz
		}
	})
	return refreshHz
}

func detectRefreshHz() float64 {
	commands := [][]string{{"niri", "msg", "outputs"}, {"wlr-randr"}, {"xrandr", "--current"}}
	for _, args := range commands {
		if _, err := exec.LookPath(args[0]); err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		out, err := exec.CommandContext(ctx, args[0], args[1:]...).Output()
		cancel()
		if err != nil {
			continue
		}
		if hz := parseRefreshHz(string(out)); hz > 0 {
			return hz
		}
	}
	return 0
}

func parseRefreshHz(out string) float64 {
	for _, line := range strings.Split(out, "\n") {
		low := strings.ToLower(line)
		if !strings.Contains(low, "current") {
			continue
		}
		m := refreshRe.FindStringSubmatch(line)
		if len(m) != 2 {
			continue
		}
		if hz, err := strconv.ParseFloat(m[1], 64); err == nil && hz > 0 {
			return hz
		}
	}
	return 0
}

func (a *App) frameInterval() time.Duration {
	var fps float64
	if a.conf.FPS <= 0 {
		fps = monitorRefreshHz()
	} else {
		fps = float64(a.conf.FPS)
	}
	if fps < 10 {
		fps = 60
	}
	if a.conf.PowerSaving && fps > 30 {
		fps = 30
	}
	d := time.Duration(float64(time.Second) / fps)
	if d < 2*time.Millisecond {
		d = 2 * time.Millisecond
	}
	return d
}

func resetTimer(t *time.Timer, d time.Duration) {
	if d < 0 {
		d = 0
	}
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}
