package imgscale_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/imgscale"
)

func near(a, b uint8) bool { return max(a, b)-min(a, b) <= 2 }

func TestDownKeepsAFlatColourToTheEdges(t *testing.T) {
	want := color.NRGBA{R: 200, G: 90, B: 10, A: 255}
	// Bounds that do not start at zero, as a cut-out picture has.
	src := image.NewNRGBA(image.Rect(5, 7, 5+650, 7+320))
	for y := 7; y < 327; y++ {
		for x := 5; x < 655; x++ {
			src.SetNRGBA(x, y, want)
		}
	}
	got := imgscale.Down(src, 219, 108)
	if got.Bounds() != image.Rect(0, 0, 219, 108) {
		t.Fatalf("bounds = %v", got.Bounds())
	}
	for y := range 108 {
		for x := range 219 {
			if c := got.NRGBAAt(x, y); !near(c.R, want.R) || !near(c.G, want.G) || !near(c.B, want.B) || c.A != 255 {
				t.Fatalf("pixel %d,%d = %v, want %v", x, y, c, want)
			}
		}
	}
}

func TestDownKeepsThePlaceOfAnEdgeAndAveragesFineDetail(t *testing.T) {
	// Left: one-pixel stripes. Right: white.
	src := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	for y := range 400 {
		for x := range 400 {
			v := uint8(255)
			if x < 200 && x%2 == 0 {
				v = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	got := imgscale.Down(src, 100, 100)
	if c := got.NRGBAAt(20, 50).R; c < 120 || c > 135 {
		t.Errorf("stripes became %d, want about 127", c)
	}
	if c := got.NRGBAAt(60, 50).R; c < 253 {
		t.Errorf("white became %d", c)
	}
}

func TestDownKeepsTransparency(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			src.SetNRGBA(x, y, color.NRGBA{R: 240, A: 128})
		}
	}
	if c := imgscale.Down(src, 10, 10).NRGBAAt(5, 5); !near(c.R, 240) || !near(c.A, 128) {
		t.Errorf("half transparent red became %v", c)
	}
}
