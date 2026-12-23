package synth_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/tools/soundgen/synth"
)

// The reference values come from the design demo's JavaScript generator.
func TestMulberry32MatchesTheDemo(t *testing.T) {
	r := synth.Mulberry32(7)
	for i, want := range []float64{0.011704753153026104, 0.06195825757458806, 0.97690763277933} {
		if got := r(); got != want {
			t.Errorf("value %d = %v, want %v", i, got, want)
		}
	}
	if got := synth.Hash("shrine/volume"); got != 2049228201 {
		t.Errorf("Hash = %d, want 2049228201", got)
	}
	if got := synth.Mulberry32(synth.Hash("shrine/volume"))(); got != 0.9927518132608384 {
		t.Errorf("seeded by the hash = %v", got)
	}
}

func near(got, want, tolerance float64) bool { return math.Abs(got-want) <= tolerance }

func TestOscFollowsItsEnvelope(t *testing.T) {
	b := synth.NewBus(1)
	// 1 kHz held at 0.5 for 100 ms after a 2 ms attack.
	b.Osc(0, synth.Osc{F: 1000, G: 0.5, Hold: 0.1, D: 0.05})
	s := b.Render(0)
	if !slices.Equal(s.L, s.R) {
		t.Error("a dry render must be the same in both channels")
	}
	if s.L[0] != 0 {
		t.Errorf("first sample = %v, want silence at the start of the attack", s.L[0])
	}
	if peak := s.Peak(); !near(peak, 0.5, 0.001) {
		t.Errorf("peak = %v, want 0.5", peak)
	}
	// A sine at 0.5 has an RMS of 0.5/sqrt(2).
	if loud := s.Loudness(); !near(loud, 0.3536, 0.001) {
		t.Errorf("loudness = %v, want 0.3536", loud)
	}
	// The decay is about -40 dB after D, and the voice is cut at 1.7 D.
	end := 0.002 + 0.1 + 0.05*1.7
	if d := s.Duration(1, -100); !near(d, end, 0.001) {
		t.Errorf("voice ends at %v s, want %v", d, end)
	}
}

func TestOscGlidesToItsTarget(t *testing.T) {
	b := synth.NewBus(1)
	b.Osc(0, synth.Osc{F: 4000, F2: 1000, Glide: 0.01, G: 1, Hold: 0.2, D: 0.01})
	s := b.Render(0)
	// After the glide the tone is 1 kHz: 48 samples per cycle.
	crossings := 0
	for i := 4800; i < 9600; i++ {
		if s.L[i-1] < 0 && s.L[i] >= 0 {
			crossings++
		}
	}
	if crossings != 100 {
		t.Errorf("%d cycles in 100 ms, want 100", crossings)
	}
}

func TestNoiseIsDeterministicPerSeed(t *testing.T) {
	render := func(seed uint32) []float64 {
		b := synth.NewBus(seed)
		b.Noise(0, synth.Noise{F: 2000, F2: 4000, G: 0.5, D: 0.05})
		return b.Render(0).L
	}
	if !slices.Equal(render(3), render(3)) {
		t.Error("the same seed must give the same samples")
	}
	if slices.Equal(render(3), render(4)) {
		t.Error("another seed must start elsewhere in the noise")
	}
}

func TestBandpassNoiseKeepsItsBand(t *testing.T) {
	level := func(f float64) float64 {
		b := synth.NewBus(1)
		b.Noise(0, synth.Noise{F: f, Q: 8, G: 1, Hold: 0.2, D: 0.01})
		b.Osc(0, synth.Osc{}) // a silent voice changes nothing
		return b.Render(0).Loudness()
	}
	// White noise through a constant-Q bandpass: a higher centre is a wider
	// band, so more power.
	if low, high := level(500), level(4000); high < 2*low {
		t.Errorf("bandpass at 4 kHz = %v, at 500 Hz = %v; want the wider band louder", high, low)
	}
}

func TestBellAddsBeatingPartialsAndAStrike(t *testing.T) {
	parts := []synth.Partial{{Ratio: 1, Level: 1, Decay: 1}, {Ratio: 2.7, Level: 0.5, Decay: 0.5}}
	energy := func(o synth.Bell) float64 {
		b := synth.NewBus(1)
		b.Bell(0, 800, parts, o)
		sum := 0.0
		for _, x := range b.Render(0).L {
			sum += x * x
		}
		return sum
	}
	plain := energy(synth.Bell{G: 0.2, D: 0.3})
	if beat := energy(synth.Bell{G: 0.2, D: 0.3, Beat: 1}); beat <= plain {
		t.Errorf("a beating bell has a second set of partials: energy %v <= %v", beat, plain)
	}
	if strike := energy(synth.Bell{G: 0.2, D: 0.3, Strike: 0.9}); strike <= plain {
		t.Errorf("a strike adds noise: energy %v <= %v", strike, plain)
	}
}

func TestReverbAddsADecayingStereoTail(t *testing.T) {
	b := synth.NewBus(1)
	b.Osc(0, synth.Osc{F: 1000, G: 0.5, D: 0.01})
	dry, wet := b.Render(0), b.Render(0.17)
	dryEnd := dry.Duration(1, -100)
	if wetEnd := wet.Duration(1, -100); wetEnd < dryEnd+0.5 {
		t.Errorf("the room rings until %v s; the dry sound ends at %v s", wetEnd, dryEnd)
	}
	if slices.Equal(wet.L, wet.R) {
		t.Error("the room is stereo: the channels must differ")
	}
	// The send is quiet: the direct sound still sets the peak.
	if !near(wet.Peak(), dry.Peak(), 0.05) {
		t.Errorf("peak with the room = %v, dry = %v", wet.Peak(), dry.Peak())
	}
	tail := synth.Stereo{L: wet.L[4800:], R: wet.R[4800:]}
	if p := tail.Peak(); p <= 0 || p > 0.05 {
		t.Errorf("tail peak = %v, want a quiet but present tail", p)
	}
}

func constant(level float64, n int) synth.Stereo {
	s := synth.Stereo{L: make([]float64, n), R: make([]float64, n)}
	for i := range n {
		s.L[i], s.R[i] = level, level
	}
	return s
}

func TestMatchGain(t *testing.T) {
	tests := []struct {
		name   string
		sound  synth.Stereo
		target float64
		want   float64
	}{
		{"quiet sound is lifted to the target", constant(0.01, 48000), -20, 10},
		{"loud sound is lowered", constant(0.5, 48000), -20, 0.2},
		{"silence is left alone", constant(0, 48000), -20, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.sound.MatchGain(tt.target); !near(got, tt.want, 1e-9) {
				t.Errorf("MatchGain = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchGainKeepsPeaksUnderTheCeiling(t *testing.T) {
	// One loud click in silence: its 50 ms loudness is low, so matching by
	// loudness alone would clip it.
	s := constant(0, 48000)
	s.L[100], s.R[100] = 0.5, 0.5
	gain := s.MatchGain(-20)
	if peak := 0.5 * gain; !near(peak, 0.7079, 0.0001) {
		t.Errorf("peak after matching = %v, want -3 dBFS (0.7079)", peak)
	}
}

func TestMasterTrimsTheTailAndFadesOut(t *testing.T) {
	// One second of tone, then silence to the end of the buffer.
	s := constant(0, 96000)
	for i := range 48000 {
		s.L[i] = 0.1 * math.Sin(2*math.Pi*1000*float64(i)/48000)
		s.R[i] = s.L[i]
	}
	m := s.Master(-20)
	if n := len(m.L); n < 48000 || n > 48000+480 {
		t.Errorf("mastered length = %d samples, want the tone plus a 10 ms fade at most", n)
	}
	if last := m.L[len(m.L)-1]; last != 0 {
		t.Errorf("last sample = %v, want the fade to end in silence", last)
	}
	if loud := 20 * math.Log10(m.Loudness()); !near(loud, -20, 0.01) {
		t.Errorf("mastered loudness = %.2f dBFS, want -20", loud)
	}
}

func TestWAV(t *testing.T) {
	s := synth.Stereo{L: []float64{0, 1, -1, 2}, R: []float64{0.5, 0, 0, -2}}
	wav := s.WAV()
	if len(wav) != 44+16 {
		t.Fatalf("len = %d, want a 44-byte header and 4 stereo frames", len(wav))
	}
	if !bytes.Equal(wav[0:4], []byte("RIFF")) || !bytes.Equal(wav[8:16], []byte("WAVEfmt ")) || !bytes.Equal(wav[36:40], []byte("data")) {
		t.Errorf("bad chunk ids in % x", wav[:44])
	}
	le := binary.LittleEndian
	header := []uint32{le.Uint32(wav[4:]), uint32(le.Uint16(wav[20:])), uint32(le.Uint16(wav[22:])), le.Uint32(wav[24:]), le.Uint32(wav[28:]), uint32(le.Uint16(wav[32:])), uint32(le.Uint16(wav[34:])), le.Uint32(wav[40:])}
	// RIFF size, PCM, channels, rate, bytes per second, frame size, bits, data size.
	if want := []uint32{52, 1, 2, 48000, 192000, 4, 16, 16}; !slices.Equal(header, want) {
		t.Errorf("header fields = %v, want %v", header, want)
	}
	var samples []int16
	for i := 44; i < len(wav); i += 2 {
		samples = append(samples, int16(le.Uint16(wav[i:]))) //nolint:gosec // G115: two's complement on purpose
	}
	// Left and right interleaved; out-of-range samples clip.
	if want := []int16{0, 16384, 32767, 0, -32767, 0, 32767, -32767}; !slices.Equal(samples, want) {
		t.Errorf("samples = %v, want %v", samples, want)
	}
}
