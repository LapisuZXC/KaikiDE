package diag_test

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
)

func TestAssetCheckDetectsModesAndResolution(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "01-good.png"), makeSolidRGBA(1920, 1080, color.RGBA{R: 16, G: 17, B: 20, A: 255}))
	writePNG(t, filepath.Join(dir, "02-gray.png"), image.NewGray(image.Rect(0, 0, 800, 600)))
	writePNG(t, filepath.Join(dir, "03-paletted.png"), image.NewPaletted(image.Rect(0, 0, 1920, 1080), color.Palette{color.Black, color.White}))
	writeJPEG(t, filepath.Join(dir, "04-photo.jpg"), makeSolidRGBA(1920, 1080, color.RGBA{R: 200, G: 40, B: 60, A: 255}))
	writeWebPVP8X(t, filepath.Join(dir, "05-webp.webp"), 2560, 1440, true)
	writeWebPVP8X(t, filepath.Join(dir, "06-short.webp"), 1920, 900, false)
	writePNG(t, filepath.Join(dir, ".hidden.png"), makeSolidRGBA(10, 10, color.RGBA{A: 255}))

	svc := diag.New(diag.Deps{})
	rep, err := svc.AssetCheck(dir, diag.AssetOptions{MinWidth: 1920, MinHeight: 1080})
	if err != nil {
		t.Fatalf("AssetCheck failed: %v", err)
	}
	if len(rep.Items) != 6 || !rep.HasWarnings() {
		t.Fatalf("items=%d hasWarnings=%v, want 6 and true", len(rep.Items), rep.HasWarnings())
	}

	assertAssetItem(t, rep.Items[0], "RGBA", 1920, 1080, nil)
	assertAssetItem(t, rep.Items[1], "gray", 800, 600, []string{"WARN_MODE:gray", "LOW_RES"})
	assertAssetItem(t, rep.Items[2], "paletted", 1920, 1080, []string{"WARN_MODE:paletted"})
	assertAssetItem(t, rep.Items[3], "RGB", 1920, 1080, nil)
	assertAssetItem(t, rep.Items[4], "RGBA", 2560, 1440, nil)
	assertAssetItem(t, rep.Items[5], "RGB", 1920, 900, []string{"LOW_RES"})
}

func assertAssetItem(t *testing.T, got diag.AssetItem, wantMode string, wantW, wantH int, wantFlags []string) {
	t.Helper()
	if got.Mode != wantMode || got.Width != wantW || got.Height != wantH {
		t.Errorf("%s: got %dx%d %s, want %dx%d %s", got.Name, got.Width, got.Height, got.Mode, wantW, wantH, wantMode)
	}
	if !slices.Equal(got.Flags, wantFlags) {
		t.Errorf("%s: flags = %v, want %v", got.Name, got.Flags, wantFlags)
	}
}

func TestAssetCheckEmptyDirReturnsNotFound(t *testing.T) {
	t.Parallel()

	svc := diag.New(diag.Deps{})
	_, err := svc.AssetCheck(t.TempDir(), diag.AssetOptions{})
	if !errors.Is(err, diag.ErrNotFound) {
		t.Errorf("empty dir err = %v, want ErrNotFound", err)
	}
}

func TestAssetCheckWebPVP8AndVP8L(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeWebPVP8(t, filepath.Join(dir, "01-lossy.webp"), 1920, 1080, true)
	writeWebPVP8L(t, filepath.Join(dir, "02-lossless-alpha.webp"), 2560, 1440, true)
	writeWebPVP8L(t, filepath.Join(dir, "03-lossless-rgb.webp"), 1920, 1080, false)

	svc := diag.New(diag.Deps{})
	rep, err := svc.AssetCheck(dir, diag.AssetOptions{MinWidth: 1920, MinHeight: 1080})
	if err != nil {
		t.Fatalf("AssetCheck WebP failed: %v", err)
	}
	if len(rep.Items) != 3 || rep.HasWarnings() {
		t.Fatalf("items=%d hasWarnings=%v, want 3 and false", len(rep.Items), rep.HasWarnings())
	}
	assertAssetItem(t, rep.Items[0], "RGB", 1920, 1080, nil)
	assertAssetItem(t, rep.Items[1], "RGBA", 2560, 1440, nil)
	assertAssetItem(t, rep.Items[2], "RGB", 1920, 1080, nil)
}

func TestAssetCheckCorruptWebPReturnsImageFormatError(t *testing.T) {
	t.Parallel()

	t.Run("non-keyframe VP8", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeWebPVP8(t, filepath.Join(dir, "bad.webp"), 1920, 1080, false)
		_, err := diag.New(diag.Deps{}).AssetCheck(dir, diag.AssetOptions{})
		if !errors.Is(err, diag.ErrImageFormat) {
			t.Errorf("err = %v, want ErrImageFormat", err)
		}
	})

	t.Run("truncated header", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "trunc.webp"), []byte("RIFF\x00\x00\x00\x00WEBP"), 0o600); err != nil {
			t.Fatalf("write trunc webp: %v", err)
		}
		_, err := diag.New(diag.Deps{}).AssetCheck(dir, diag.AssetOptions{})
		if !errors.Is(err, diag.ErrImageFormat) {
			t.Errorf("err = %v, want ErrImageFormat", err)
		}
	})
}
