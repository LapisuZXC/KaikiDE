package synth

import (
	"math"
	"math/bits"
	"math/cmplx"
)

const (
	impulseSeconds = 1.7
	// impulseSeed is the left channel's seed; the right uses the next one.
	impulseSeed = 11
)

// impulse is one channel of the demo's room: decaying noise through a
// one-pole low-pass that closes with time, so the tail gets darker.
func impulse(channel int) []float64 {
	n := int(SampleRate * impulseSeconds)
	d := make([]float64, n)
	r := Mulberry32(uint32(impulseSeed + channel)) //nolint:gosec // G115: channel is 0 or 1
	lp := 0.0
	for i := range d {
		t := float64(i) / float64(n)
		k := 0.25 + 0.7*t
		lp = lp*k + (r()*2-1)*(1-k)
		fadeIn := 1.0
		if i < 240 {
			fadeIn = float64(i) / 240
		}
		d[i] = lp * math.Exp(-6.5*t) * fadeIn * 2.2
	}
	return d
}

// convolverScale is the gain WebAudio's ConvolverNode applies when
// normalize is on (the default): it evens out impulse responses of
// different energy. Without it the reverb would be far too loud.
func convolverScale(channels ...[]float64) float64 {
	const (
		calibrationDB   = -58
		calibrationRate = 44100
		minPower        = 0.000125
	)
	sum, n := 0.0, 0
	for _, ch := range channels {
		for _, s := range ch {
			sum += s * s
		}
		n += len(ch)
	}
	power := math.Max(math.Sqrt(sum/float64(n)), minPower)
	return math.Pow(10, calibrationDB/20.0) * calibrationRate / SampleRate / power
}

// fft transforms a in place; len(a) must be a power of two. inverse leaves
// the result unscaled.
func fft(a []complex128, inverse bool) {
	n := len(a)
	shift := bits.UintSize - uint(bits.TrailingZeros(uint(n)))
	for i := range a {
		if j := int(bits.Reverse(uint(i)) >> shift); i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	sign := -1.0
	if inverse {
		sign = 1
	}
	for size := 2; size <= n; size <<= 1 {
		step := cmplx.Rect(1, sign*2*math.Pi/float64(size))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := range size / 2 {
				u, v := a[start+k], a[start+k+size/2]*w
				a[start+k], a[start+k+size/2] = u+v, u-v
				w *= step
			}
		}
	}
}

// spectrum returns the transform of x, zero-padded to n.
func spectrum(x []float64, n int) []complex128 {
	a := make([]complex128, n)
	for i, s := range x {
		a[i] = complex(s, 0)
	}
	fft(a, false)
	return a
}

// convolve returns the first outLen samples of x convolved with each
// impulse response. It works in the frequency domain: the direct sum over a
// 1.7 s response would take minutes per theme.
func convolve(x []float64, outLen int, responses ...[]float64) [][]float64 {
	longest := 0
	for _, h := range responses {
		longest = max(longest, len(h))
	}
	n := 1 << bits.Len(uint(len(x)+longest))
	fx := spectrum(x, n)
	out := make([][]float64, 0, len(responses))
	for _, h := range responses {
		fh := spectrum(h, n)
		for i := range fh {
			fh[i] *= fx[i]
		}
		fft(fh, true)
		// Past len(x)+len(h) the convolution is zero, and may lie beyond n.
		y := make([]float64, outLen)
		for i := range min(outLen, len(x)+len(h)) {
			y[i] = real(fh[i]) / float64(n)
		}
		out = append(out, y)
	}
	return out
}
