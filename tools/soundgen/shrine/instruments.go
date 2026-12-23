// Package shrine is the Shrine (神社) sound theme: small bronze and wood. A
// suzu bell for messages, hyoshigi clappers for arrivals, a mokugyo tick for
// volume, paper for anything that slides, and a glitch when something is
// wrong. Melodic parts use the in scale on D. It is a port of the design
// demo the theme was approved from; the numbers were tuned by ear there.
package shrine

import (
	"math"

	"github.com/LapisuZXC/KaikiDE/tools/soundgen/synth"
)

// The in scale on D (D, E flat, G, A), in hertz.
const (
	d4  = 293.66
	g4  = 392.0
	d5  = 587.33
	eb5 = 622.25
	g5  = 783.99
	a5  = 880.0
	d6  = 1174.66
	eb6 = 1244.51
	g6  = 1567.98
	a6  = 1760.0
)

// rin is a bowl bell.
func rin() []synth.Partial {
	return []synth.Partial{{Ratio: 1, Level: 1, Decay: 1}, {Ratio: 2.71, Level: 0.5, Decay: 0.6}, {Ratio: 5.15, Level: 0.22, Decay: 0.34}, {Ratio: 8.4, Level: 0.1, Decay: 0.18}}
}

// furin is a glass wind chime.
func furin() []synth.Partial {
	return []synth.Partial{{Ratio: 1, Level: 1, Decay: 1}, {Ratio: 2.76, Level: 0.42, Decay: 0.5}, {Ratio: 5.4, Level: 0.18, Decay: 0.25}, {Ratio: 8.93, Level: 0.07, Decay: 0.12}}
}

// suzuBell is one jingle bell of a suzu.
func suzuBell() []synth.Partial {
	return []synth.Partial{{Ratio: 1, Level: 1, Decay: 1}, {Ratio: 1.48, Level: 0.7, Decay: 0.85}, {Ratio: 2.09, Level: 0.6, Decay: 0.7}, {Ratio: 2.93, Level: 0.38, Decay: 0.5}, {Ratio: 3.61, Level: 0.26, Decay: 0.4}}
}

// bonsho is a large temple bell.
func bonsho() []synth.Partial {
	return []synth.Partial{
		{Ratio: 0.5, Level: 0.55, Decay: 1.3}, {Ratio: 1, Level: 1, Decay: 1}, {Ratio: 1.19, Level: 0.5, Decay: 0.8}, {Ratio: 1.5, Level: 0.38, Decay: 0.7},
		{Ratio: 2, Level: 0.42, Decay: 0.5}, {Ratio: 2.51, Level: 0.2, Decay: 0.35}, {Ratio: 3.02, Level: 0.12, Decay: 0.25},
	}
}

// suzu is one shake of the bell: the pellet hits the shell a few times in
// quick succession. decay 0 means 0.16 s.
func suzu(b *synth.Bus, t, g float64, hits int, gap, decay float64) {
	if decay == 0 {
		decay = 0.16
	}
	for i := range hits {
		// The demo drew these three numbers in this order.
		at := t + float64(i)*gap + b.Rand()*0.012
		f := 2350 * (1 + (b.Rand()-0.5)*0.03)
		level := g * (0.6 + 0.4*b.Rand())
		b.Bell(at, f, suzuBell(), synth.Bell{G: level, D: decay, Strike: 0.9})
	}
}

// clap is hyoshigi: two hardwood blocks. A bright crack with short body
// resonances.
func clap(b *synth.Bus, t, g float64) {
	b.Noise(t, synth.Noise{F: 2300, Q: 1.6, G: g * 1.4, D: 0.028, A: 0.0004})
	b.Osc(t, synth.Osc{F: 1160, G: g * 0.9, D: 0.055, A: 0.0005})
	b.Osc(t, synth.Osc{F: 2780, G: g * 0.55, D: 0.035, A: 0.0005})
	b.Osc(t, synth.Osc{F: 3950, G: g * 0.25, D: 0.02, A: 0.0005})
}

// tok is a mokugyo: a hollow wooden knock whose pitch sags a little.
func tok(b *synth.Bus, t, f, g float64) {
	b.Osc(t, synth.Osc{F: f, F2: f * 0.86, G: g, D: 0.085, A: 0.001})
	b.Osc(t, synth.Osc{F: f * 2.02, G: g * 0.3, D: 0.035, A: 0.001})
	b.Noise(t, synth.Noise{F: f * 2.6, Q: 1.2, G: g * 0.6, D: 0.012, A: 0.0004})
}

// don is a taiko: the skin's pitch drops fast, with a stick slap on top.
func don(b *synth.Bus, t, g, f float64) {
	b.Osc(t, synth.Osc{F: f, F2: f * 0.42, Glide: 0.11, G: g, D: 0.24, A: 0.002})
	b.Osc(t, synth.Osc{F: f * 1.6, F2: f * 0.8, Glide: 0.08, G: g * 0.35, D: 0.12, A: 0.002})
	b.Noise(t, synth.Noise{Type: synth.Lowpass, F: 1100, G: g * 0.5, D: 0.04, A: 0.0006})
}

// kaDon is a taiko struck on the head and the rim at once: the rim click
// and a higher drum body carry it where small speakers cannot play the low
// boom.
func kaDon(b *synth.Bus, t, g float64) {
	don(b, t, g*0.8, 210)
	b.Noise(t, synth.Noise{F: 2400, Q: 2.2, G: g * 0.9, D: 0.025, A: 0.0004})
	b.Osc(t, synth.Osc{F: 520, F2: 430, Glide: 0.04, G: g * 0.35, D: 0.07, A: 0.001})
}

// grainCloud is many tiny noise grains: paper, embers or sparks, depending
// on the band and the density.
type grainCloud struct {
	n          int
	span       float64
	f1, f2, q  float64
	g, d       float64
	skew, fade float64
}

func grains(b *synth.Bus, t float64, o grainCloud) {
	skew := o.skew
	if skew == 0 {
		skew = 1
	}
	for range o.n {
		// The demo drew these four numbers in this order.
		p := b.Rand()
		f := o.f1 + b.Rand()*(o.f2-o.f1)
		g := o.g * (0.35 + 0.65*b.Rand()) * (1 - p*o.fade)
		d := o.d * (0.5 + b.Rand())
		b.Noise(t+math.Pow(p, skew)*o.span, synth.Noise{F: f, Q: o.q, G: g, D: d, A: 0.0006})
	}
}

// glitch is stepped square tones and static bursts on a grid: the audible
// twin of the glitch shader.
func glitch(b *synth.Bus, t float64, n int, step, f1, f2, g float64) {
	for i := range n {
		at, r := t+float64(i)*step, b.Rand()
		switch {
		case r < 0.18: // a dropped frame
		case r < 0.4:
			b.Noise(at, synth.Noise{Type: synth.Highpass, F: 1800, G: g * 0.8, Hold: step * 0.6, D: 0.006, A: 0.0005})
		default:
			f := f1 * math.Pow(f2/f1, b.Rand())
			hold := step * (0.4 + 0.5*b.Rand())
			b.Osc(at, synth.Osc{Square: true, F: f, G: g * 0.55, Hold: hold, D: 0.006, A: 0.0006, LP: 5200})
		}
	}
}
