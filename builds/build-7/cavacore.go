package main

// Faithful port of cava 1.0 cavacore.c (MIT, Karl Stavestrand).
// No external process, no CGO: FFT + band mapping + autosens + smoothing
// in pure Go, numbers match the original within floating point noise.

import "math"

const (
	cavaScalingLinear  = 0
	cavaScalingDecibel = 1
)

type CavaCore struct {
	bars           int
	channels       int
	rate           int
	fftSize        int
	fftBassSize    int
	inputBufferLen int
	bassCutOffBar  int
	autosens       int
	sensInit       int
	framerate      float64
	frameSkip      int
	noiseReduction float64
	scalingMode    int

	sens    float64
	sensMul float64

	inputBuffer []float64
	multiplier  []float64
	bassMult    []float64
	lowerCut    []int
	upperCut    []int
	eq          []float64
	cutFreq     []float32

	inBassL, inBassR []float64
	inL, inR         []float64
	reBassL, imBassL []float64
	reBassR, imBassR []float64
	reL, imL         []float64
	reR, imR         []float64
	magBassL         []float64
	magBassR         []float64
	magL             []float64
	magR             []float64

	cavaFall     []float64
	cavaMem      []float64
	cavaPeak     []float64
	prevCavaOut  []float64
	out          []float64
}

func NewCavaCore(bars, rate, channels, autosens int, noiseReduction float64, lowCut, highCut, scalingMode int) *CavaCore {
	if channels < 1 || channels > 2 || bars < 1 || rate < 1 {
		panic("cava: invalid params")
	}
	fftSize := 512
	switch {
	case rate > 8125 && rate <= 16250:
		fftSize *= 2
	case rate > 16250 && rate <= 32500:
		fftSize *= 4
	case rate > 32500 && rate <= 75000:
		fftSize *= 8
	case rate > 75000 && rate <= 150000:
		fftSize *= 16
	case rate > 150000 && rate <= 300000:
		fftSize *= 32
	case rate > 300000 && rate <= 705600:
		fftSize *= 64
	case rate > 705600:
		fftSize *= 128
	}
	fftBassSize := fftSize * 2
	if bars > fftSize/2+1 {
		panic("cava: too many bars for sample rate")
	}

	c := &CavaCore{
		bars: bars, channels: channels, rate: rate,
		fftSize: fftSize, fftBassSize: fftBassSize,
		inputBufferLen: fftBassSize * channels,
		autosens:       autosens, sensInit: 1, sens: 1.0, sensMul: 1.0,
		framerate: 75, frameSkip: 1,
		noiseReduction: noiseReduction, scalingMode: scalingMode,
	}
	c.inputBuffer = make([]float64, c.inputBufferLen)
	c.multiplier = make([]float64, fftSize)
	c.bassMult = make([]float64, fftBassSize)
	for i := 0; i < fftBassSize; i++ {
		c.bassMult[i] = 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(fftBassSize-1)))
	}
	for i := 0; i < fftSize; i++ {
		c.multiplier[i] = 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}
	c.inBassL = make([]float64, fftBassSize)
	c.inBassR = make([]float64, fftBassSize)
	c.inL = make([]float64, fftSize)
	c.inR = make([]float64, fftSize)
	c.reBassL = make([]float64, fftBassSize)
	c.imBassL = make([]float64, fftBassSize)
	c.reBassR = make([]float64, fftBassSize)
	c.imBassR = make([]float64, fftBassSize)
	c.reL = make([]float64, fftSize)
	c.imL = make([]float64, fftSize)
	c.reR = make([]float64, fftSize)
	c.imR = make([]float64, fftSize)
	c.magBassL = make([]float64, fftBassSize/2+1)
	c.magBassR = make([]float64, fftBassSize/2+1)
	c.magL = make([]float64, fftSize/2+1)
	c.magR = make([]float64, fftSize/2+1)

	c.lowerCut = make([]int, bars+1)
	c.upperCut = make([]int, bars+1)
	c.eq = make([]float64, bars+1)
	c.cutFreq = make([]float32, bars+1)

	total := bars * channels
	c.cavaFall = make([]float64, total)
	c.cavaMem = make([]float64, total)
	c.cavaPeak = make([]float64, total)
	c.prevCavaOut = make([]float64, total)
	c.out = make([]float64, total)

	c.initBands(lowCut, highCut)
	return c
}

func (c *CavaCore) initBands(lowCut, highCut int) {
	low := float32(lowCut)
	high := float32(highCut)
	// C: log10((float)lower / (float)upper) / (1 / ((float)bars + 1) - 1)
	denom := float32(1)/float32(float32(c.bars)+1) - 1
	freqConst := math.Log10(float64(low/high)) / float64(denom)

	rel := make([]float32, c.bars+1)
	minBandwidth := float32(c.rate / c.fftBassSize) // integer division, as in C
	c.bassCutOffBar = 0
	firstBar := 1
	for n := 0; n < c.bars+1; n++ {
		frac := (float32(n) + 1) / (float32(c.bars) + 1)
		bdc := freqConst*(-1) + float64(frac)*freqConst
		c.cutFreq[n] = float32(float64(high) * math.Pow(10, bdc))
		if n > 0 && c.cutFreq[n-1] >= c.cutFreq[n] {
			c.cutFreq[n] = c.cutFreq[n-1] + minBandwidth
		}
		rel[n] = c.cutFreq[n] / float32(c.rate/2)
		if c.cutFreq[n] < float32(100) {
			// bass
			c.lowerCut[n] = int(rel[n] * float32(c.fftBassSize/2))
			c.bassCutOffBar++
			if c.bassCutOffBar > 1 {
				firstBar = 0
			}
			if c.lowerCut[n] > c.fftBassSize/2 {
				c.lowerCut[n] = c.fftBassSize / 2
			}
		} else {
			// mid + treble
			c.lowerCut[n] = int(math.Ceil(float64(rel[n] * float32(c.fftSize/2))))
			if n == c.bassCutOffBar {
				firstBar = 1
				if n > 0 {
					c.upperCut[n-1] = int(rel[n]*float32(c.fftBassSize/2)) - 1
				}
			} else {
				firstBar = 0
			}
			if c.lowerCut[n] > c.fftSize/2 {
				c.lowerCut[n] = c.fftSize / 2
			}
		}
		if n > 0 {
			if firstBar == 0 {
				c.upperCut[n-1] = c.lowerCut[n] - 1
				if c.lowerCut[n] <= c.lowerCut[n-1] {
					room := 0
					if n < c.bassCutOffBar {
						if c.lowerCut[n-1]+1 < c.fftBassSize/2+1 {
							room = 1
						}
					} else if c.lowerCut[n-1]+1 < c.fftSize/2+1 {
						room = 1
					}
					if room == 1 {
						c.lowerCut[n] = c.lowerCut[n-1] + 1
						c.upperCut[n-1] = c.lowerCut[n] - 1
					}
				}
			} else {
				if c.upperCut[n-1] < c.lowerCut[n-1] {
					c.upperCut[n-1] = c.lowerCut[n-1] + 1
				}
			}
		}
		if n < c.bassCutOffBar {
			rel[n] = float32(c.lowerCut[n]) / float32(c.fftBassSize/2)
		} else {
			rel[n] = float32(c.lowerCut[n]) / float32(c.fftSize/2)
		}
		c.cutFreq[n] = rel[n] * (float32(c.rate) / 2)
	}

	for n := 0; n < c.bars; n++ {
		v := 1 / math.Pow(2, 28)
		v *= math.Pow(float64(c.cutFreq[n+1]), 0.85)
		if n < c.bassCutOffBar {
			v /= math.Log2(float64(c.fftBassSize))
		} else {
			v /= math.Log2(float64(c.fftSize))
		}
		v /= float64(c.upperCut[n] - c.lowerCut[n] + 1)
		c.eq[n] = v
	}
}

// fftInPlace computes the unnormalized forward DFT (same scaling as FFTW).
func fftInPlace(re, im []float64) {
	n := len(re)
	j := 0
	for i := 1; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		half := size >> 1
		ang := -2 * math.Pi / float64(size)
		wReStep, wImStep := math.Cos(ang), math.Sin(ang)
		for base := 0; base < n; base += size {
			wr, wi := 1.0, 0.0
			for k := 0; k < half; k++ {
				u := base + k
				v := base + k + half
				tr := re[v]*wr - im[v]*wi
				ti := re[v]*wi + im[v]*wr
				re[v] = re[u] - tr
				im[v] = im[u] - ti
				re[u] += tr
				im[u] += ti
				nwr := wr*wReStep - wi*wImStep
				wi = wr*wImStep + wi*wReStep
				wr = nwr
			}
		}
	}
}

func fftMag(re, im, mag []float64) {
	for i := 0; i < len(re); i++ {
		im[i] = 0
	}
	fftInPlace(re, im)
	for i := range mag {
		mag[i] = math.Hypot(re[i], im[i])
	}
}

// Execute consumes len(in) interleaved samples (raw int16 values in linear
// scaling mode, same as cava input thread) and returns bars*channels values.
func (c *CavaCore) Execute(in []float64) []float64 {
	newSamples := len(in)
	if newSamples > c.inputBufferLen {
		newSamples = c.inputBufferLen
	}
	silence := true
	if newSamples > 0 {
		c.framerate -= c.framerate / 64.0
		c.framerate += float64(c.rate*c.frameSkip) / float64(newSamples/c.channels) / 64.0
		c.frameSkip = 1

		copy(c.inputBuffer[newSamples:], c.inputBuffer[:c.inputBufferLen-newSamples])
		for n := 0; n < newSamples; n++ {
			v := in[n]
			if c.scalingMode == cavaScalingDecibel {
				v /= 32768.0
			}
			c.inputBuffer[newSamples-n-1] = v
			if in[n] != 0 {
				silence = false
			}
		}
	} else {
		c.frameSkip++
	}

	if c.channels == 2 {
		for n := 0; n < c.fftBassSize; n++ {
			c.inBassR[n] = c.inputBuffer[n*2]
			c.inBassL[n] = c.inputBuffer[n*2+1]
		}
	} else {
		for n := 0; n < c.fftBassSize; n++ {
			c.inBassL[n] = c.inputBuffer[n]
		}
	}
	if c.channels == 2 {
		for n := 0; n < c.fftSize; n++ {
			c.inR[n] = c.inputBuffer[n*2]
			c.inL[n] = c.inputBuffer[n*2+1]
		}
	} else {
		for n := 0; n < c.fftSize; n++ {
			c.inL[n] = c.inputBuffer[n]
		}
	}
	for i := 0; i < c.fftBassSize; i++ {
		c.reBassL[i] = c.bassMult[i] * c.inBassL[i]
		if c.channels == 2 {
			c.reBassR[i] = c.bassMult[i] * c.inBassR[i]
		}
	}
	for i := 0; i < c.fftSize; i++ {
		c.reL[i] = c.multiplier[i] * c.inL[i]
		if c.channels == 2 {
			c.reR[i] = c.multiplier[i] * c.inR[i]
		}
	}

	fftMag(c.reBassL, c.imBassL, c.magBassL)
	fftMag(c.reL, c.imL, c.magL)
	if c.channels == 2 {
		fftMag(c.reBassR, c.imBassR, c.magBassR)
		fftMag(c.reR, c.imR, c.magR)
	}

	total := c.bars * c.channels
	for n := 0; n < c.bars; n++ {
		var tempL, tempR float64
		lo, hi := c.lowerCut[n], c.upperCut[n]
		if n < c.bassCutOffBar {
			for i := lo; i <= hi; i++ {
				tempL += c.magBassL[i]
				if c.channels == 2 {
					tempR += c.magBassR[i]
				}
			}
		} else {
			for i := lo; i <= hi; i++ {
				tempL += c.magL[i]
				if c.channels == 2 {
					tempR += c.magR[i]
				}
			}
		}
		if c.scalingMode == cavaScalingDecibel {
			const maxDB = 70
			tempL = 20 * math.Log10(tempL) / maxDB
			if math.IsInf(tempL, 0) || math.IsNaN(tempL) {
				tempL = 0
			}
		} else {
			tempL *= c.eq[n]
		}
		c.out[n] = tempL
		if c.channels == 2 {
			if c.scalingMode == cavaScalingDecibel {
				const maxDB = 70
				tempR = 20 * math.Log10(tempR) / maxDB
				if math.IsInf(tempR, 0) || math.IsNaN(tempR) {
					tempR = 0
				}
			} else {
				tempR *= c.eq[n]
			}
			c.out[n+c.bars] = tempR
		}
	}

	if c.autosens != 0 {
		for i := 0; i < total; i++ {
			c.out[i] *= c.sens
		}
	}

	overshoot := false
	framerateMod := 66 / c.framerate
	gravityMod := math.Pow(framerateMod, 2.5) * 2 / c.noiseReduction
	integralMod := math.Pow(framerateMod, 0.1)
	for n := 0; n < total; n++ {
		if c.out[n] < c.prevCavaOut[n] && c.noiseReduction > 0.1 {
			v := c.cavaPeak[n] * (1.0 - (c.cavaFall[n] * c.cavaFall[n] * gravityMod))
			if v < 0 {
				v = 0
			}
			c.out[n] = v
			c.cavaFall[n] += 0.028
		} else {
			c.cavaPeak[n] = c.out[n]
			c.cavaFall[n] = 0
		}
		c.prevCavaOut[n] = c.out[n]

		c.out[n] = c.cavaMem[n]*c.noiseReduction/integralMod + c.out[n]
		c.cavaMem[n] = c.out[n]
		if c.autosens != 0 && c.out[n] > 1.0 {
			overshoot = true
			c.out[n] = 1.0
		}
	}
	if c.autosens != 0 {
		if overshoot {
			c.sens *= 1 - (0.02 * framerateMod)
			c.sensInit = 0
		} else if !silence {
			c.sens *= 1 + (0.001 * framerateMod * float64(c.autosens))
			if c.sensInit != 0 {
				c.sens *= 1 + (0.1 * framerateMod)
			}
		}
	}
	return c.out
}

// ScaleBars converts raw core output into cava's bar heights in eighths of
// a character cell, matching cava's main loop for noncurses output.
func (c *CavaCore) ScaleBars(rows int, maxHeight float64, stereoOut bool) []int {
	scale := func(idx int) float64 {
		return clamp01(c.out[idx]*c.sensMul) * float64(rows) * 8 * maxHeight
	}
	if !stereoOut {
		res := make([]int, c.bars)
		for n := 0; n < c.bars; n++ {
			if c.channels == 2 {
				res[n] = int((scale(n) + scale(n+c.bars)) / 2)
			} else {
				res[n] = int(scale(n))
			}
		}
		return res
	}
	if c.channels == 1 {
		res := make([]int, c.bars)
		for n := 0; n < c.bars; n++ {
			res[n] = int(scale(n))
		}
		return res
	}
	res := make([]int, c.bars*2)
	for n := 0; n < c.bars; n++ {
		res[n] = int(scale(c.bars - 1 - n))
		res[n+c.bars] = int(scale(n + c.bars))
	}
	return res
}

func clamp01(v float64) float64 {
	if v > 1 {
		return 1
	}
	if v < 0 {
		return 0
	}
	return v
}
