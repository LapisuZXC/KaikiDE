// Package imgscale makes smaller copies of large pictures.
package imgscale

import (
	"image"
	"image/draw"
	"math"
)

// kernelRadius is the reach of the Catmull-Rom kernel, in target pixels.
const kernelRadius = 2.0

// span is the source pixels one target pixel is made of, and their weights.
type span struct {
	first   int
	weights []float32
}

// Down returns src at w x h, which must not be larger than src. It filters row
// by row and keeps only the rows the kernel reaches: the whole intermediate
// picture of an 8K wallpaper would cost hundreds of megabytes.
func Down(src image.Image, w, h int) *image.NRGBA {
	b := src.Bounds()
	cols, rows := spans(b.Dx(), w), spans(b.Dy(), h)
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	line := image.NewRGBA(image.Rect(0, 0, b.Dx(), 1))
	ready := map[int][]float32{}
	sum := make([]float32, 4*w)
	next := 0
	for y, row := range rows {
		for ; next < row.first+len(row.weights); next++ {
			draw.Draw(line, line.Bounds(), src, image.Pt(b.Min.X, b.Min.Y+next), draw.Src)
			ready[next] = narrow(line.Pix, cols)
		}
		clear(sum)
		for i, weight := range row.weights {
			for x, v := range ready[row.first+i] {
				sum[x] += v * weight
			}
		}
		for old := range ready {
			if y+1 < len(rows) && old < rows[y+1].first {
				delete(ready, old)
			}
		}
		store(dst.Pix[y*dst.Stride:], sum)
	}
	return dst
}

// spans says, for each of the to pixels of a side, which of the from pixels it
// is made of.
func spans(from, to int) []span {
	scale := float64(from) / float64(to)
	out := make([]span, to)
	for i := range out {
		center := (float64(i)+0.5)*scale - 0.5
		first := max(0, int(math.Ceil(center-kernelRadius*scale)))
		last := min(from-1, int(math.Floor(center+kernelRadius*scale)))
		weights := make([]float32, last-first+1)
		var total float32
		for j := range weights {
			weights[j] = float32(catmullRom(math.Abs(float64(first+j)-center) / scale))
			total += weights[j]
		}
		for j := range weights {
			weights[j] /= total
		}
		out[i] = span{first: first, weights: weights}
	}
	return out
}

func catmullRom(t float64) float64 {
	switch {
	case t < 1:
		return (1.5*t-2.5)*t*t + 1
	case t < kernelRadius:
		return ((-0.5*t+2.5)*t-4)*t + 2
	default:
		return 0
	}
}

func narrow(pix []uint8, cols []span) []float32 {
	out := make([]float32, 4*len(cols))
	for x, col := range cols {
		var r, g, b, a float32
		at := pix[4*col.first:]
		for i, weight := range col.weights {
			p := at[4*i : 4*i+4 : 4*i+4]
			r += float32(p[0]) * weight
			g += float32(p[1]) * weight
			b += float32(p[2]) * weight
			a += float32(p[3]) * weight
		}
		out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = r, g, b, a
	}
	return out
}

// store writes a row of premultiplied values as the plain ones of NRGBA.
func store(dst []uint8, row []float32) {
	for x := 0; x < len(row); x += 4 {
		alpha := row[x+3]
		if alpha < 0.5 {
			continue
		}
		for c := range 3 {
			dst[x+c] = channel(row[x+c] * 255 / alpha)
		}
		dst[x+3] = channel(alpha)
	}
}

// channel rounds v; the kernel overshoots at hard edges.
func channel(v float32) uint8 { return uint8(min(max(v+0.5, 0), 255)) }
