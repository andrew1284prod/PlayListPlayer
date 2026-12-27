package main

import "testing"

func BenchmarkDiscDirect(b *testing.B) {
	for i := 0; i < b.N; i++ {
		renderDiscDirect(48, 24, float64(i)*0.087, "classic")
	}
}

func BenchmarkDiscCached(b *testing.B) {
	for i := 0; i < b.N; i++ {
		renderDisc(48, 24, float64(i)*0.087, "classic")
	}
}

func BenchmarkSphere(b *testing.B) {
	bars := make([]float64, nBands)
	for i := range bars {
		bars[i] = 0.5
	}
	for i := 0; i < b.N; i++ {
		renderSphere(48, 24, bars, float64(i)*0.05)
	}
}
