package pattern_test

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/tools/winprobe/pattern"
)

func frame(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	pattern.Draw(img, image.Pt(w/2, h/2), 3)
	return img
}

func TestCheckAcceptsTheWholePicture(t *testing.T) {
	small := frame(1280, 720)
	scaled := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for y := range 1080 {
		for x := range 1920 {
			scaled.SetRGBA(x, y, small.RGBAAt(x*2/3, y*2/3))
		}
	}
	for name, img := range map[string]image.Image{"native": frame(1920, 1080), "scaled up": scaled} {
		if got := pattern.Check(img); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestCheckFindsArtifacts(t *testing.T) {
	black := image.NewUniform(color.RGBA{A: 255})
	screen := image.Rect(0, 0, 1920, 1080)
	const (
		top    = "top edge: 15 of 15 points have another color"
		right  = "right edge: 15 of 15 points have another color"
		bottom = "bottom edge: 15 of 15 points have another color"
		left   = "left edge: 15 of 15 points have another color"
	)
	for _, tc := range []struct {
		name string
		img  func() *image.RGBA
		want []string
	}{
		{"black bars on the sides", func() *image.RGBA {
			img := image.NewRGBA(screen)
			draw.Draw(img, screen, black, image.Point{}, draw.Src)
			draw.Draw(img, image.Rect(240, 0, 1680, 1080), frame(1440, 1080), image.Point{}, draw.Src)
			return img
		}, []string{right, left}},
		{"window larger than the screen", func() *image.RGBA {
			img := image.NewRGBA(screen)
			draw.Draw(img, screen, frame(2880, 1620), image.Point{}, draw.Src)
			return img
		}, []string{right, bottom}},
		{"border of one pixel", func() *image.RGBA {
			img := frame(1920, 1080)
			draw.Draw(img, image.Rect(0, 0, 1920, 1), black, image.Point{}, draw.Src)
			return img
		}, []string{top}},
		{"rounded corner", func() *image.RGBA {
			img := frame(1920, 1080)
			draw.Draw(img, image.Rect(0, 0, 4, 4), black, image.Point{}, draw.Src)
			return img
		}, []string{"top left corner is not white: rounded, bordered or cropped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pattern.Check(tc.img())
			for _, want := range tc.want {
				if !slices.Contains(got, want) {
					t.Errorf("problems = %q, want %q among them", got, want)
				}
			}
		})
	}
}

func TestDrawMarksThePointer(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	pattern.Draw(img, image.Pt(123, 77), 0)
	want := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for _, p := range []image.Point{{X: 123, Y: 150}, {X: 200, Y: 77}} {
		if got := img.RGBAAt(p.X, p.Y); got != want {
			t.Errorf("pixel %v = %v, want the white cross", p, got)
		}
	}
}
