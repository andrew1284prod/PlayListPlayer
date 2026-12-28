package main

import "math"

const (
	zoneNone = iota
	zoneDark
	zoneLight
	zoneLabel
	zoneSheen
	zoneMarker
	zoneHole
	zoneSphere
)

var zonePriority = []int{0, 1, 2, 5, 3, 4, 0, 2} // index by zone id

var brailleBits = [4][2]int{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

type ArtCell struct {
	Ch   rune
	Zone int
}

func discZone(u, v float64) int { return discZoneStyle(u, v, "classic") }

func discZoneStyle(u, v float64, style string) int {
	r := math.Hypot(u, v)
	if r > 1.0 {
		return zoneNone
	}
	if r < 0.055 {
		return zoneHole
	}
	if r < 0.34 {
		// circular label with a marker dot on its rim at angle 0
		if (u-0.27)*(u-0.27)+v*v < 0.010 {
			return zoneMarker
		}
		return zoneLabel
	}
	if r > 0.36 {
		nd := math.Mod(math.Atan2(v, u), 2*math.Pi)
		if nd < 0 {
			nd += 2 * math.Pi
		}
		diff := math.Mod(math.Atan2(v, u)-0.8, 2*math.Pi)
		if diff < 0 {
			diff += 2 * math.Pi
		}
		if diff < 0.25 || diff > 2*math.Pi-0.25 {
			return zoneSheen
		}
		if r > 0.90 && (nd < 0.14 || nd > 2*math.Pi-0.14) {
			return zoneMarker // rotating rim notch
		}
	}
	switch style {
	case "minimal":
		return zoneDark
	case "rings":
		if int(r*14)%2 == 0 {
			return zoneDark
		}
		return zoneLight
	default:
		if int(r*36)%2 == 0 {
			return zoneDark
		}
		return zoneLight
	}
}

var discSrcs = map[string][][]byte{}

func discSourceFor(style string) [][]byte {
	if src, ok := discSrcs[style]; ok {
		return src
	}
	n := 161
	half := 80.0
	src := make([][]byte, n)
	for j := 0; j < n; j++ {
		v := (float64(j) - half) / half
		row := make([]byte, n)
		for i := 0; i < n; i++ {
			row[i] = byte(discZoneStyle((float64(i)-half)/half, v, style))
		}
		src[j] = row
	}
	discSrcs[style] = src
	return src
}

func discSource() [][]byte { return discSourceFor("classic") }

type discKey struct {
	cols, rows, idx int
	style           string
}

var discFrames = map[discKey][][]ArtCell{}

func renderDisc(cols, rows int, angle float64, style string) [][]ArtCell {
	if cols < 6 || rows < 3 {
		return nil
	}
	idx := int(math.Round((math.Mod(angle, 2*math.Pi))/(2*math.Pi)*72)) % 72
	if idx < 0 {
		idx += 72
	}
	key := discKey{cols, rows, idx, style}
	if hit, ok := discFrames[key]; ok {
		return hit
	}
	frame := renderDiscDirect(cols, rows, float64(idx)*2*math.Pi/72, style)
	if len(discFrames) > 216 {
		for k := range discFrames {
			delete(discFrames, k)
			break
		}
	}
	discFrames[key] = frame
	return frame
}

func renderDiscDirect(cols, rows int, angle float64, style string) [][]ArtCell {
	subW, subH := cols*2, rows*4
	cx := (float64(subW) - 1) / 2.0
	cy := (float64(subH) - 1) / 2.0
	rad := math.Min(float64(subW), float64(subH))/2.0 - 0.5
	c, s := math.Cos(angle), math.Sin(angle)
	src := discSourceFor(style)
	out := make([][]ArtCell, rows)
	for cellY := 0; cellY < rows; cellY++ {
		row := make([]ArtCell, cols)
		for cellX := 0; cellX < cols; cellX++ {
			pattern := 0
			bestZone, bestPri := zoneNone, -1
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 2; dx++ {
					gx, gy := cellX*2+dx, cellY*4+dy
					nx := (float64(gx) - cx) / rad
					ny := (float64(gy) - cy) / rad
					if nx*nx+ny*ny > 1.0 {
						continue
					}
					ux := nx*c + ny*s
					uy := -nx*s + ny*c
					if ux*ux+uy*uy > 1.0 {
						continue
					}
					sx := int(math.Round((ux + 1.0) * 80.0))
					sy := int(math.Round((uy + 1.0) * 80.0))
					if sx < 0 {
						sx = 0
					}
					if sx > 160 {
						sx = 160
					}
					if sy < 0 {
						sy = 0
					}
					if sy > 160 {
						sy = 160
					}
					zone := int(src[sy][sx])
					if zone == zoneNone || zone == zoneHole {
						continue
					}
					pattern |= brailleBits[dy][dx]
					if zonePriority[zone] > bestPri {
						bestPri, bestZone = zonePriority[zone], zone
					}
				}
			}
			if pattern == 0 {
				row[cellX] = ArtCell{Ch: ' ', Zone: zoneNone}
			} else {
				row[cellX] = ArtCell{Ch: rune(0x2800 + pattern), Zone: bestZone}
			}
		}
		out[cellY] = row
	}
	return out
}

func renderSphere(cols, rows int, bars []float64, yaw float64) [][]ArtCell {
	if cols < 6 || rows < 3 {
		return nil
	}
	subW, subH := cols*2, rows*4
	buf := make([][]bool, subH)
	for i := range buf {
		buf[i] = make([]bool, subW)
	}
	var bass, macro, micro float64
	if len(bars) > 0 {
		bass = bars[0]
		macro = bars[len(bars)/4]
		micro = bars[len(bars)-1]
	}
	pitch := 0.3
	baseRadius, camera := 2.6, 14.0
	scale := math.Min(float64(subW), float64(subH)) * 2.8
	bassScale := math.Max(0, math.Min(1.4, bass*0.9))
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cy_, sy_ := math.Cos(yaw), math.Sin(yaw)
	latN, lonN := 20, 40
	for lat := 1; lat < latN; lat++ {
		phi := math.Pi*float64(lat)/float64(latN) - math.Pi/2.0
		latF := math.Abs(math.Cos(phi))
		for lon := 0; lon < lonN; lon++ {
			theta := 2.0 * math.Pi * float64(lon) / float64(lonN)
			surface := latF*0.6 + math.Abs(math.Sin(theta*2.0))*0.4
			bidx := 0
			if len(bars) > 0 {
				bidx = int(math.Max(0, math.Min(1, surface)) * float64(len(bars)-1))
			}
			disp := 0.0
			if len(bars) > 0 {
				disp = bars[bidx]*0.6 + macro*0.35*math.Sin(3*theta)*math.Cos(2*phi) +
					micro*0.22*math.Cos(8*theta)
			}
			rr := baseRadius + bassScale + disp
			rp, zv := rr*math.Cos(phi), rr*math.Sin(phi)
			x, y, z := rp*math.Cos(theta), rp*math.Sin(theta), zv
			y1 := y*cp - z*sp
			z1 := y*sp + z*cp
			x2 := x*cy_ + z1*sy_
			z2 := -x*sy_ + z1*cy_
			zp := 1.0 / (camera - z2)
			px := int(x2*zp*scale + float64(subW)/2.0)
			py := int(y1*zp*scale + float64(subH)/2.0)
			if px >= 0 && px < subW && py >= 0 && py < subH {
				buf[py][px] = true
			}
		}
	}
	out := make([][]ArtCell, rows)
	for cellY := 0; cellY < rows; cellY++ {
		row := make([]ArtCell, cols)
		for cellX := 0; cellX < cols; cellX++ {
			pattern := 0
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 2; dx++ {
					if buf[cellY*4+dy][cellX*2+dx] {
						pattern |= brailleBits[dy][dx]
					}
				}
			}
			if pattern == 0 {
				row[cellX] = ArtCell{Ch: ' ', Zone: zoneNone}
			} else {
				row[cellX] = ArtCell{Ch: rune(0x2800 + pattern), Zone: zoneSphere}
			}
		}
		out[cellY] = row
	}
	return out
}

var waveformColumns = [][3]rune{
	{' ', '⠶', ' '},
	{' ', '⣿', ' '},
	{'⣀', '⣿', '⣉'},
	{'⣤', '⣿', '⠛'},
	{'⣶', '⣿', '⣿'},
	{'⣿', '⣿', '⣿'},
}

func angleDelta(a1, a2 float64) float64 {
	d := math.Mod(a2-a1, 2*math.Pi)
	if d > math.Pi {
		d -= 2 * math.Pi
	}
	if d < -math.Pi {
		d += 2 * math.Pi
	}
	return d
}

func pointerAngle(x, y, cx, cy, rx, ry float64) float64 {
	if rx == 0 {
		rx = 0.001
	}
	if ry == 0 {
		ry = 0.001
	}
	return math.Atan2((y-cy)/ry, (x-cx)/rx)
}
