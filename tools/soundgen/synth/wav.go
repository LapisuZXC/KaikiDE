package synth

import (
	"encoding/binary"
	"math"
)

const (
	wavChannels   = 2
	wavBits       = 16
	wavHeaderSize = 44
)

// WAV encodes the sound as 16-bit stereo PCM. There is no dither: the
// files must come out the same on every run.
func (s Stereo) WAV() []byte {
	const frame = wavChannels * wavBits / 8
	data := uint32(len(s.L) * frame) //nolint:gosec // G115: a few seconds of audio, far below 4 GiB
	le := binary.LittleEndian
	out := make([]byte, 0, wavHeaderSize+data)
	out = append(out, "RIFF"...)
	out = le.AppendUint32(out, wavHeaderSize-8+data)
	out = append(out, "WAVEfmt "...)
	out = le.AppendUint32(out, 16) // size of the PCM format chunk
	out = le.AppendUint16(out, 1)  // PCM
	out = le.AppendUint16(out, wavChannels)
	out = le.AppendUint32(out, SampleRate)
	out = le.AppendUint32(out, SampleRate*frame)
	out = le.AppendUint16(out, frame)
	out = le.AppendUint16(out, wavBits)
	out = append(out, "data"...)
	out = le.AppendUint32(out, data)
	for i := range s.L {
		out = le.AppendUint16(out, pcm16(s.L[i]))
		out = le.AppendUint16(out, pcm16(s.R[i]))
	}
	return out
}

// pcm16 returns the sample as the bits of a signed 16-bit value.
func pcm16(x float64) uint16 {
	return uint16(int16(math.Round(math.Max(-1, math.Min(1, x)) * math.MaxInt16))) //nolint:gosec // G115: two's complement on purpose
}
