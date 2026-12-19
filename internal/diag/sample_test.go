package diag_test

import (
	"errors"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
)

func TestContrastRatioWCAG(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		a, b    diag.RGB
		wantMin float64
		wantMax float64
	}{
		{
			name:    "black on white is 21:1",
			a:       diag.RGB{R: 0, G: 0, B: 0},
			b:       diag.RGB{R: 255, G: 255, B: 255},
			wantMin: 20.99,
			wantMax: 21.01,
		},
		{
			name:    "identical colors is 1:1",
			a:       diag.RGB{R: 0x4f, G: 0xf0, B: 0xe5},
			b:       diag.RGB{R: 0x4f, G: 0xf0, B: 0xe5},
			wantMin: 0.999,
			wantMax: 1.001,
		},
		{
			name:    "mid gray #767676 on white passes AA ~4.54:1",
			a:       diag.RGB{R: 0x76, G: 0x76, B: 0x76},
			b:       diag.RGB{R: 0xff, G: 0xff, B: 0xff},
			wantMin: 4.50,
			wantMax: 4.58,
		},
		{
			name:    "dark bg #101114 with accent #f54c49",
			a:       diag.RGB{R: 0x10, G: 0x11, B: 0x14},
			b:       diag.RGB{R: 0xf5, G: 0x4c, B: 0x49},
			wantMin: 5.20,
			wantMax: 5.55,
		},
		{
			name:    "low linear channel #080808 on white exercises s/12.92 branch",
			a:       diag.RGB{R: 8, G: 8, B: 8},
			b:       diag.RGB{R: 255, G: 255, B: 255},
			wantMin: 19.95,
			wantMax: 20.15,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := diag.ContrastRatio(tc.a, tc.b)
			if got < tc.wantMin || got > tc.wantMax {
				t.Errorf("ContrastRatio(%+v, %+v) = %.4f, want in [%.2f, %.2f]", tc.a, tc.b, got, tc.wantMin, tc.wantMax)
			}
			// Contrast is symmetric: swapping foreground and background yields the same ratio.
			rev := diag.ContrastRatio(tc.b, tc.a)
			if math.Abs(got-rev) > 1e-9 {
				t.Errorf("ContrastRatio not symmetric: %.6f vs %.6f", got, rev)
			}
		})
	}
}

func TestSampleImageAndBounds(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	img.SetRGBA(1, 2, color.RGBA{R: 0x10, G: 0x11, B: 0x14, A: 0xff})
	img.SetRGBA(8, 9, color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})

	path := filepath.Join(t.TempDir(), "sample.png")
	writePNG(t, path, img)

	svc := diag.New(diag.Deps{})
	rep, err := svc.Sample(path, []diag.Point{{X: 1, Y: 2}, {X: 8, Y: 9}})
	if err != nil {
		t.Fatalf("Sample failed: %v", err)
	}
	if rep.Width != 10 || rep.Height != 10 {
		t.Errorf("dimensions = %dx%d, want 10x10", rep.Width, rep.Height)
	}
	if len(rep.Samples) != 2 || rep.Samples[0].Hex != "#101114" || rep.Samples[1].Hex != "#ffffff" {
		t.Fatalf("Samples = %+v, want #101114 and #ffffff", rep.Samples)
	}
	if rep.ContrastRatio < 18.0 || rep.ContrastRatio > 19.5 {
		t.Errorf("ContrastRatio = %.2f, want ~18.9", rep.ContrastRatio)
	}

	_, err = svc.Sample(path, []diag.Point{{X: 10, Y: 0}})
	if !errors.Is(err, diag.ErrInvalidArgument) {
		t.Errorf("out-of-bounds err = %v, want ErrInvalidArgument", err)
	}
}

func TestSampleUnpremultipliedNRGBAAndJPEG(t *testing.T) {
	t.Parallel()

	svc := diag.New(diag.Deps{})

	// Translucent NRGBA (alpha=128) must return the original #ff0000 rather than #800000.
	nrgba := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	nrgba.SetNRGBA(2, 2, color.NRGBA{R: 0xff, G: 0x00, B: 0x00, A: 0x80})
	pngPath := filepath.Join(t.TempDir(), "semi.png")
	writePNG(t, pngPath, nrgba)

	rep, err := svc.Sample(pngPath, []diag.Point{{X: 2, Y: 2}})
	if err != nil {
		t.Fatalf("Sample semi-transparent PNG failed: %v", err)
	}
	if rep.Samples[0].Hex != "#ff0000" {
		t.Errorf("semi-transparent pixel = %s, want #ff0000", rep.Samples[0].Hex)
	}

	jpgPath := filepath.Join(t.TempDir(), "solid.jpg")
	writeJPEG(t, jpgPath, makeSolidRGBA(8, 8, color.RGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xff}))
	jpgRep, err := svc.Sample(jpgPath, []diag.Point{{X: 3, Y: 3}})
	if err != nil {
		t.Fatalf("Sample JPEG failed: %v", err)
	}
	if jpgRep.Samples[0].Hex != "#000000" {
		t.Errorf("JPEG pixel = %s, want #000000", jpgRep.Samples[0].Hex)
	}
}

func TestParsePoint(t *testing.T) {
	t.Parallel()

	pt, err := diag.ParsePoint("120,45")
	if err != nil || pt.X != 120 || pt.Y != 45 {
		t.Fatalf("ParsePoint(120,45) = (%+v, %v)", pt, err)
	}

	for _, bad := range []string{"", "120", "a,1", "1,b", "-1,5"} {
		if _, err := diag.ParsePoint(bad); !errors.Is(err, diag.ErrInvalidArgument) {
			t.Errorf("ParsePoint(%q) err = %v, want ErrInvalidArgument", bad, err)
		}
	}
}
