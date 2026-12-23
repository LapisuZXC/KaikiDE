package synth

import "math"

// FilterType selects a biquad response.
type FilterType int

// The filter responses the instruments use. Bandpass is the zero value
// because it is the demo's default for noise.
const (
	Bandpass FilterType = iota
	Lowpass
	Highpass
)

// biquad is a direct form I second-order filter with the WebAudio
// BiquadFilterNode coefficients, so a port sounds like the original graph.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
}

// set computes the coefficients. As in WebAudio, q is linear for a bandpass
// and in decibels of resonance for a lowpass or highpass.
func (f *biquad) set(kind FilterType, freq, q float64) {
	w := 2 * math.Pi * math.Min(freq, SampleRate/2) / SampleRate
	sin, cos := math.Sin(w), math.Cos(w)
	var b0, b1, b2, alpha float64
	switch kind {
	case Lowpass:
		alpha = sin / (2 * math.Pow(10, q/20))
		b0, b1, b2 = (1-cos)/2, 1-cos, (1-cos)/2
	case Highpass:
		alpha = sin / (2 * math.Pow(10, q/20))
		b0, b1, b2 = (1+cos)/2, -(1 + cos), (1+cos)/2
	default:
		alpha = sin / (2 * q)
		b0, b1, b2 = alpha, 0, -alpha
	}
	a0 := 1 + alpha
	f.b0, f.b1, f.b2 = b0/a0, b1/a0, b2/a0
	f.a1, f.a2 = -2*cos/a0, (1-alpha)/a0
}

func (f *biquad) process(x float64) float64 {
	y := f.b0*x + f.b1*f.x1 + f.b2*f.x2 - f.a1*f.y1 - f.a2*f.y2
	f.x2, f.x1 = f.x1, x
	f.y2, f.y1 = f.y1, y
	return y
}
