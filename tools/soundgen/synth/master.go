package synth

import "math"

const (
	// peakCeilingDB is the highest peak level matching may produce.
	peakCeilingDB = -3
	// trimFloorDB is where a tail counts as over: the file ends there.
	trimFloorDB = -60
	// loudWindow and loudHop measure loudness as the loudest 50 ms (RMS),
	// which treats a click and a bell alike better than the peak does.
	loudWindow = SampleRate / 20
	loudHop    = SampleRate / 100
	// fadeFrames is the fade at the cut, so a trimmed tail does not click.
	fadeFrames = SampleRate / 100
)

// Stereo is a rendered sound.
type Stereo struct {
	L, R []float64
}

// Render mixes the bus down: the dry signal in both channels, plus the
// room at the wet level (zero: no reverb).
func (b *Bus) Render(wet float64) Stereo {
	l := append([]float64(nil), b.dry...)
	r := append([]float64(nil), b.dry...)
	if wet == 0 {
		return Stereo{L: l, R: r}
	}
	// Convolve only up to the last sound: the rest of the buffer is silence.
	end := len(b.dry)
	for end > 0 && b.dry[end-1] == 0 {
		end--
	}
	left, right := impulse(0), impulse(1)
	gain := wet * convolverScale(left, right)
	tails := convolve(b.dry[:end], len(b.dry), left, right)
	for i := range l {
		l[i] += tails[0][i] * gain
		r[i] += tails[1][i] * gain
	}
	return Stereo{L: l, R: r}
}

// DB converts decibels to a linear gain.
func DB(db float64) float64 { return math.Pow(10, db/20) }

// Peak returns the highest absolute sample of either channel.
func (s Stereo) Peak() float64 {
	peak := 0.0
	for i := range s.L {
		peak = math.Max(peak, math.Max(math.Abs(s.L[i]), math.Abs(s.R[i])))
	}
	return peak
}

// Loudness returns the RMS of the loudest 50 ms of the mono mix.
func (s Stereo) Loudness() float64 {
	loud := 0.0
	for a := 0; a+loudWindow <= len(s.L); a += loudHop {
		sum := 0.0
		for i := a; i < a+loudWindow; i++ {
			m := (s.L[i] + s.R[i]) / 2
			sum += m * m
		}
		loud = math.Max(loud, sum)
	}
	return math.Sqrt(loud / loudWindow)
}

// MatchGain returns the gain that brings the sound to the target loudness
// without lifting a peak above the ceiling. Silence gets a gain of one.
func (s Stereo) MatchGain(targetDB float64) float64 {
	peak := s.Peak()
	if peak == 0 {
		return 1
	}
	return math.Min(DB(targetDB)/s.Loudness(), DB(peakCeilingDB)/peak)
}

// Duration returns the seconds until the sound, played at gain, last
// exceeds floorDB.
func (s Stereo) Duration(gain, floorDB float64) float64 {
	floor := DB(floorDB)
	for i := len(s.L) - 1; i >= 0; i-- {
		if math.Max(math.Abs(s.L[i]), math.Abs(s.R[i]))*gain > floor {
			return float64(i) / SampleRate
		}
	}
	return 0
}

// Master returns the sound level-matched to targetDB and cut where its
// tail falls below the trim floor, with a short fade into the cut.
func (s Stereo) Master(targetDB float64) Stereo {
	gain := s.MatchGain(targetDB)
	n := min(int(s.Duration(gain, trimFloorDB)*SampleRate)+1+fadeFrames, len(s.L))
	out := Stereo{L: make([]float64, n), R: make([]float64, n)}
	for i := range n {
		g := gain
		if left := n - 1 - i; left < fadeFrames {
			g *= float64(left) / fadeFrames
		}
		out.L[i], out.R[i] = s.L[i]*g, s.R[i]*g
	}
	return out
}
