package synth

import "math"

const (
	// SampleRate is the rate of every render and file.
	SampleRate = 48000
	// renderSeconds bounds one sound; the longest tail fits with room.
	renderSeconds = 4.5
	// noiseSeed and noiseSeconds describe the shared noise loop.
	noiseSeed    = 7
	noiseSeconds = 2
	// squareScale is what WebAudio's normalisation does to a square wave:
	// the band-limited wave overshoots to about 1.18, and is scaled to peak
	// at 1.
	squareScale = 0.848
)

// Bus collects the voices of one sound into a mono signal, as the demo's
// bus input did. Create one per sound: it carries that sound's random
// sequence.
type Bus struct {
	dry   []float64
	noise []float64
	rnd   func() float64
}

// NewBus returns an empty bus whose random sequence starts from seed.
func NewBus(seed uint32) *Bus {
	noise := make([]float64, SampleRate*noiseSeconds)
	r := Mulberry32(noiseSeed)
	for i := range noise {
		noise[i] = r()*2 - 1
	}
	return &Bus{dry: make([]float64, int(SampleRate*renderSeconds)), noise: noise, rnd: Mulberry32(seed)}
}

// Rand returns the next number of the sound's sequence. The order of calls
// is part of a sound's design.
func (b *Bus) Rand() float64 { return b.rnd() }

// envelope is an attack, an optional hold, then an exponential decay that
// is about -40 dB after decay seconds; the voice is cut at end.
type envelope struct {
	start, attack, hold, peak, tau, end float64
}

func newEnvelope(t, attack, hold, peak, decay float64) envelope {
	if attack == 0 {
		attack = 0.002
	}
	return envelope{start: t, attack: attack, hold: hold, peak: peak, tau: decay / 4.6, end: t + attack + hold + decay*1.7}
}

func (e envelope) at(t float64) float64 {
	dt := t - e.start
	switch {
	case dt <= 0:
		return 0
	case dt < e.attack:
		return e.peak * dt / e.attack
	case dt < e.attack+e.hold:
		return e.peak
	default:
		return e.peak * math.Exp(-(dt-e.attack-e.hold)/e.tau)
	}
}

// frames returns the sample range the envelope covers, inside the buffer.
// round is how a start between two samples is placed: the browser starts
// an oscillator at the next sample and a buffer at the nearest one, and the
// port keeps both so that it can be compared with the demo sample by sample.
func (b *Bus) frames(e envelope, round func(float64) float64) (first, last int) {
	first = int(round(e.start * SampleRate))
	last = min(int(math.Ceil(e.end*SampleRate)), len(b.dry))
	return max(first, 0), last
}

// expRamp is WebAudio's exponentialRampToValueAtTime: from a to b as x goes
// from 0 to 1, and b afterwards. No target (b == 0) means a constant.
func expRamp(a, b, x float64) float64 {
	switch {
	case b == 0 || x <= 0:
		return a
	case x >= 1:
		return b
	default:
		return a * math.Pow(b/a, x)
	}
}

// Osc describes one enveloped oscillator. Zero A means a 2 ms attack; zero
// Glide means the pitch reaches F2 over Hold+D.
type Osc struct {
	F, F2, Glide  float64
	G, D, A, Hold float64
	// Square selects a band-limited square wave instead of a sine.
	Square bool
	// LP, when set, is the cutoff of a low-pass after the oscillator.
	LP float64
}

// Osc adds an oscillator voice starting at t seconds.
func (b *Bus) Osc(t float64, o Osc) {
	e := newEnvelope(t, o.A, o.Hold, o.G, o.D)
	glide := o.Glide
	if glide == 0 {
		glide = o.Hold + o.D
	}
	var lp biquad
	if o.LP > 0 {
		lp.set(Lowpass, o.LP, 1)
	}
	phase := 0.0
	first, last := b.frames(e, math.Ceil)
	for i := first; i < last; i++ {
		at := float64(i) / SampleRate
		f := expRamp(o.F, o.F2, (at-t)/glide)
		s := math.Sin(2 * math.Pi * phase)
		if o.Square {
			s = square(phase, f)
		}
		phase += f / SampleRate
		phase -= math.Floor(phase)
		if o.LP > 0 {
			s = lp.process(s)
		}
		b.dry[i] += s * e.at(at)
	}
}

// square sums the odd harmonics below the Nyquist frequency, so the wave
// does not alias the way a naive square would.
func square(phase, f float64) float64 {
	sum := 0.0
	for k := 1.0; k*f < SampleRate/2; k += 2 {
		sum += math.Sin(2*math.Pi*k*phase) / k
	}
	return sum * 4 / math.Pi * squareScale
}

// Noise describes one burst of filtered noise. Zero Q means 1, zero A a
// 2 ms attack, and zero Sweep 0.8: the filter reaches F2 after
// A+Hold+D*Sweep.
type Noise struct {
	Type          FilterType
	F, F2, Q      float64
	G, D, A, Hold float64
	Sweep         float64
}

// Noise adds a noise voice starting at t seconds. It takes one number from
// the sound's random sequence: where in the noise loop to start.
func (b *Bus) Noise(t float64, o Noise) {
	e := newEnvelope(t, o.A, o.Hold, o.G, o.D)
	offset := int(math.Round(b.rnd() * 1.5 * SampleRate))
	q, sweep := o.Q, o.Sweep
	if q == 0 {
		q = 1
	}
	if sweep == 0 {
		sweep = 0.8
	}
	rampEnd := e.attack + o.Hold + o.D*sweep
	var f biquad
	f.set(o.Type, o.F, q)
	first, last := b.frames(e, math.Round)
	for i := first; i < last; i++ {
		at := float64(i) / SampleRate
		if o.F2 != 0 {
			f.set(o.Type, expRamp(o.F, o.F2, (at-t)/rampEnd), q)
		}
		s := f.process(b.noise[(offset+i-first)%len(b.noise)])
		b.dry[i] += s * e.at(at)
	}
}

// Partial is one mode of a struck bell: its frequency ratio to the
// fundamental, its level, and its decay relative to the bell's.
type Partial struct {
	Ratio, Level, Decay float64
}

// Bell describes a strike. Beat detunes a second, quieter copy of every
// partial so the bell beats; Strike is the level of the mallet noise
// (zero: none). Zero A means a 1.5 ms attack.
type Bell struct {
	G, D, A      float64
	Beat, Strike float64
}

// Bell adds struck metal at t seconds: inharmonic partials over the
// fundamental f.
func (b *Bus) Bell(t, f float64, parts []Partial, o Bell) {
	attack := o.A
	if attack == 0 {
		attack = 0.0015
	}
	for _, p := range parts {
		b.Osc(t, Osc{F: f * p.Ratio, G: o.G * p.Level, D: o.D * p.Decay, A: attack})
		if o.Beat != 0 {
			b.Osc(t, Osc{F: f*p.Ratio + o.Beat*p.Ratio, G: o.G * p.Level * 0.6, D: o.D * p.Decay, A: attack})
		}
	}
	if o.Strike != 0 {
		b.Noise(t, Noise{F: math.Min(f*4, 9000), Q: 0.8, G: o.G * o.Strike, D: 0.02, A: 0.0005})
	}
}
