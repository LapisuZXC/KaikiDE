// Package synth is a small offline audio renderer: the parts of the WebAudio
// graph the sound-theme design demo used (enveloped oscillators, filtered
// noise, a convolution reverb), computed sample by sample so that the same
// seed always gives the same file.
package synth

// Mulberry32 returns the demo's random generator: a sequence in [0, 1) that
// depends only on the seed. It mirrors the JavaScript version bit for bit, so
// a sound keeps the grain positions and detunings that were approved by ear.
func Mulberry32(seed uint32) func() float64 {
	a := seed
	return func() float64 {
		a += 0x6D2B79F5
		t := (a ^ a>>15) * (1 | a)
		t = (t + (t^t>>7)*(61|t)) ^ t
		return float64(t^t>>14) / 4294967296
	}
}

// Hash is 32-bit FNV-1a over the key's bytes: the demo seeds each sound's
// generator with the hash of "<theme>/<event>".
func Hash(key string) uint32 {
	h := uint32(2166136261)
	for i := range len(key) {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return h
}
