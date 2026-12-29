package main

import "github.com/gdamore/tcell/v2"

// cavaBarLayout mirrors cava's automatic bar count and centering for
// noncurses output: bars are 2 cells wide with a 1 cell gap, and stereo
// always uses an even number of bars.
func cavaBarLayout(width int) (totalBars, remainder int) {
	if width < 1 {
		width = 1
	}
	totalBars = (width + vizBarSpacing) / (vizBarWidth + vizBarSpacing)
	if totalBars > vizMaxBars {
		totalBars = vizMaxBars
	}
	if totalBars < 2 {
		totalBars = 2
	}
	if totalBars%2 != 0 {
		totalBars--
	}
	remainder = (width - totalBars*vizBarWidth - totalBars*vizBarSpacing + vizBarSpacing) / 2
	if remainder < 0 {
		remainder = 0
	}
	return totalBars, remainder
}

type rgbStop struct{ r, g, b int }

func hexStop(s string) rgbStop {
	r, g, b := parseHex(s)
	return rgbStop{r, g, b}
}

// cavaGradientRows builds cava's vertical gradient table (bottom -> top) over
// the visualizer rows, following terminal_noncurses.c.
func cavaGradientRows(rows int, stops []rgbStop) []rgbStop {
	if rows <= 0 || len(stops) == 0 {
		return nil
	}
	out := make([]rgbStop, rows)
	if len(stops) == 1 {
		for i := range out {
			out[i] = stops[0]
		}
		return out
	}
	n := len(stops)
	individual := rows / (n - 1)
	rest := float32(rows)/float32(n-1) - float32(individual)
	restTotal := float32(0)
	line := 0
	for i := 0; i < n-1; i++ {
		individual = rows / (n - 1)
		if restTotal > 1.0 {
			individual++
			restTotal -= 1.0
		}
		for k := 0; k < individual; k++ {
			t := float32(k) / float32(individual)
			if line < rows {
				lerp := func(a, b int) int {
					return int(float32(a) + float32(b-a)*t)
				}
				out[line] = rgbStop{
					r: lerp(stops[i].r, stops[i+1].r),
					g: lerp(stops[i].g, stops[i+1].g),
					b: lerp(stops[i].b, stops[i+1].b),
				}
			}
			line++
		}
		restTotal += rest
	}
	out[rows-1] = stops[n-1]
	return out
}

var cavaLowerBlocks = [8]rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇'}

// drawCavaBars paints the cava bar layer (bottom-up, 8 sublevels per cell,
// one gradient color per screen row of the layer).
func (a *App) drawCavaBars(y, h, remainder int, bars []int) {
	if h <= 0 || a.w <= 0 || len(bars) == 0 {
		return
	}
	stops := []rgbStop{
		hexStop(a.theme.c.Accent),
		hexStop(a.theme.c.Accent2),
		hexStop(a.theme.c.Warn),
	}
	grad := cavaGradientRows(h, stops)
	for line := 0; line < h; line++ {
		row := y + h - 1 - line
		if row < 0 || row >= a.h {
			continue
		}
		c := grad[line]
		fg := tcell.NewRGBColor(int32(c.r), int32(c.g), int32(c.b))
		for i, v := range bars {
			cellHigh := v - line*8
			if cellHigh <= 0 {
				continue
			}
			ch := '█'
			if cellHigh < 8 {
				ch = cavaLowerBlocks[cellHigh]
			}
			x0 := remainder + i*(vizBarWidth+vizBarSpacing)
			for n := 0; n < vizBarWidth; n++ {
				xx := x0 + n
				if xx >= 0 && xx < a.w {
					a.cell(xx, row, ch, fg, false)
				}
			}
		}
	}
}
