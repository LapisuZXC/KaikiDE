package assets_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/assets"
)

func writeTestPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}
}

func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func TestImportWallpaperValidatesDedupesAndLists(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	srcDir := t.TempDir()
	srcGood := filepath.Join(srcDir, "My Cool Wall (1).png")
	writeTestPNG(t, srcGood, solidRGBA(1920, 1080, color.RGBA{R: 20, G: 30, B: 40, A: 255}))

	svc := assets.New(assets.Deps{DataDir: dataDir})

	entry, err := svc.ImportWallpaper("orchid", srcGood, assets.ImportOptions{})
	if err != nil {
		t.Fatalf("ImportWallpaper failed: %v", err)
	}
	assertImportedEntry(t, entry, "My_Cool_Wall_1.png")

	// Re-importing the same file is idempotent (SHA-256 deduplication).
	dup, err := svc.ImportWallpaper("orchid", srcGood, assets.ImportOptions{})
	if err != nil || dup.Path != entry.Path {
		t.Fatalf("duplicate ImportWallpaper = (%+v, %v), want path %q", dup, err, entry.Path)
	}

	listed, err := svc.ListWallpapers("orchid")
	if err != nil || len(listed) != 1 || listed[0].Path != entry.Path {
		t.Errorf("ListWallpapers = (%+v, %v), want 1 item", listed, err)
	}
}

func assertImportedEntry(t *testing.T, entry assets.WallpaperEntry, wantName string) {
	t.Helper()
	if entry.Width != 1920 || entry.Height != 1080 || entry.Mode != "RGBA" || entry.SHA256 == "" {
		t.Errorf("unexpected imported entry: %+v", entry)
	}
	if entry.Name != wantName {
		t.Errorf("sanitized name = %q, want %q", entry.Name, wantName)
	}
}

func TestImportWallpaperRejectsInvalidAssetsAndThemeID(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	srcDir := t.TempDir()
	svc := assets.New(assets.Deps{DataDir: dataDir})

	t.Run("rejects path traversal theme id", func(t *testing.T) {
		t.Parallel()
		_, err := svc.ImportWallpaper("../evil", filepath.Join(srcDir, "x.png"), assets.ImportOptions{})
		if !errors.Is(err, assets.ErrInvalidArgument) {
			t.Errorf("err = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run("rejects low resolution", func(t *testing.T) {
		t.Parallel()
		p := filepath.Join(srcDir, "small.png")
		writeTestPNG(t, p, solidRGBA(1280, 720, color.RGBA{R: 10, G: 20, B: 30, A: 255}))
		_, err := svc.ImportWallpaper("orchid", p, assets.ImportOptions{MinWidth: 1920, MinHeight: 1080})
		if !errors.Is(err, assets.ErrInvalidAsset) {
			t.Errorf("low-res err = %v, want ErrInvalidAsset", err)
		}
	})

	t.Run("rejects grayscale image", func(t *testing.T) {
		t.Parallel()
		p := filepath.Join(srcDir, "gray.png")
		writeTestPNG(t, p, image.NewGray(image.Rect(0, 0, 1920, 1080)))
		_, err := svc.ImportWallpaper("orchid", p, assets.ImportOptions{})
		if !errors.Is(err, assets.ErrInvalidAsset) {
			t.Errorf("gray err = %v, want ErrInvalidAsset", err)
		}
	})

	t.Run("rejects unsupported extension", func(t *testing.T) {
		t.Parallel()
		p := filepath.Join(srcDir, "note.txt")
		if err := os.WriteFile(p, []byte("hello"), 0o600); err != nil {
			t.Fatalf("write txt: %v", err)
		}
		_, err := svc.ImportWallpaper("orchid", p, assets.ImportOptions{})
		if !errors.Is(err, assets.ErrInvalidAsset) {
			t.Errorf("txt err = %v, want ErrInvalidAsset", err)
		}
	})

	t.Run("rejects oversized local file", func(t *testing.T) {
		t.Parallel()
		p := filepath.Join(srcDir, "large.png")
		writeTestPNG(t, p, solidRGBA(1920, 1080, color.RGBA{R: 1, G: 2, B: 3, A: 255}))
		tinySvc := assets.New(assets.Deps{DataDir: dataDir, MaxBytes: 100})
		if _, err := tinySvc.ImportWallpaper("orchid", p, assets.ImportOptions{}); !errors.Is(err, assets.ErrTooLarge) {
			t.Errorf("oversized err = %v, want ErrTooLarge", err)
		}
	})
}

func TestImportWallpaperCollisionSymlinkAndFallbackList(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	fbDir := t.TempDir()
	srcDir := t.TempDir()
	linkDir := t.TempDir()

	writeTestPNG(t, filepath.Join(fbDir, "00-cc0.png"), solidRGBA(1920, 1080, color.RGBA{R: 5, G: 5, B: 5, A: 255}))
	p1 := filepath.Join(srcDir, "same.png")
	writeTestPNG(t, p1, solidRGBA(1920, 1080, color.RGBA{R: 10, G: 20, B: 30, A: 255}))
	p2 := filepath.Join(srcDir, "other.png")
	writeTestPNG(t, p2, solidRGBA(1920, 1080, color.RGBA{R: 90, G: 80, B: 70, A: 255}))

	// External symlink with the same filename same.png but different bytes gets a -<sha8> suffix.
	sym := filepath.Join(linkDir, "same.png")
	if err := os.Symlink(p2, sym); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	svc := assets.New(assets.Deps{DataDir: dataDir, FallbackDir: fbDir})
	e1, err := svc.ImportWallpaper("yomi", p1, assets.ImportOptions{})
	if err != nil {
		t.Fatalf("import p1: %v", err)
	}
	e2, err := svc.ImportWallpaper("yomi", sym, assets.ImportOptions{})
	if err != nil {
		t.Fatalf("import symlink p2: %v", err)
	}
	if e2.Name == e1.Name || e2.Name != "same-"+e2.SHA256[:8]+".png" {
		t.Errorf("collision name = %q, want same-%s.png", e2.Name, e2.SHA256[:8])
	}

	all, err := svc.ListWallpapers("yomi")
	if err != nil || len(all) != 3 || all[2].Source != "fallback" {
		t.Errorf("ListWallpapers with fallback = (%+v, %v), want 2 local + 1 fallback", all, err)
	}
}

func TestLoadBuiltinAssetManifest(t *testing.T) {
	t.Parallel()

	configsDir := filepath.Join("..", "..", "configs")
	entries, err := assets.LoadManifest(filepath.Join(configsDir, "assets", "manifest.json"))
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	// Every built-in theme ships one wallpaper and one fastfetch logo.
	seen := map[string]bool{}
	for _, e := range entries {
		if e.URL == "" || e.Author == "" || e.License == "" || e.Filename == "" || e.SHA256 == "" {
			t.Errorf("manifest entry missing provenance fields: %+v", e)
		}
		seen[e.Kind+"/"+e.Theme] = true
		dir := map[string]string{"wallpaper": filepath.Join("wallpapers", e.Theme), "logo": "logos"}[e.Kind]
		if dir == "" {
			t.Errorf("manifest entry %s has unknown kind %q", e.Filename, e.Kind)
			continue
		}
		raw, err := os.ReadFile(filepath.Join(configsDir, dir, e.Filename)) //nolint:gosec // repo path
		if err != nil {
			t.Errorf("manifest entry %s: %v", e.Filename, err)
			continue
		}
		if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != e.SHA256 {
			t.Errorf("manifest sha256 for %s/%s does not match the file", dir, e.Filename)
		}
	}
	for _, kind := range []string{"wallpaper", "logo"} {
		for _, id := range []string{"kage", "yomi", "shiro"} {
			if !seen[kind+"/"+id] {
				t.Errorf("manifest missing %s for built-in theme %q", kind, id)
			}
		}
	}
	if len(entries) != 6 {
		t.Errorf("manifest len = %d, want 6", len(entries))
	}
}

func TestListWallpapersMergesTheSystemDirWithTheUsersFiles(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	sysDir := filepath.Join(t.TempDir(), "wallpapers")
	sysYomiDir := filepath.Join(sysDir, "yomi")
	otherDir := filepath.Join(dataDir, "wallpapers", "legacy")
	if err := os.MkdirAll(sysYomiDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(otherDir, 0o700); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "fresh.png")
	writeTestPNG(t, src, solidRGBA(1920, 1080, color.RGBA{R: 12, G: 16, B: 20, A: 255}))
	writeTestPNG(t, filepath.Join(sysYomiDir, "a.png"), solidRGBA(1920, 1080, color.RGBA{R: 20, G: 24, B: 30, A: 255}))
	writeTestPNG(t, filepath.Join(otherDir, "other.png"), solidRGBA(1920, 1080, color.RGBA{R: 40, G: 44, B: 50, A: 255}))

	svc := assets.New(assets.Deps{DataDir: dataDir, SystemWallpapersDir: sysDir})
	sysItems, err := svc.ListWallpapers("yomi")
	if err != nil || len(sysItems) != 1 || sysItems[0].Source != "system" || sysItems[0].Name != "a.png" {
		t.Fatalf("ListWallpapers system fallback = (%+v, %v), want 1 system a.png", sysItems, err)
	}

	if _, err := svc.ImportWallpaper("yomi", src, assets.ImportOptions{}); err != nil {
		t.Fatalf("ImportWallpaper: %v", err)
	}
	merged, err := svc.ListWallpapers("yomi")
	if err != nil || len(merged) != 2 ||
		merged[0].Name != "a.png" || merged[0].Source != "system" ||
		merged[1].Name != "fresh.png" || merged[1].Source != "local" {
		t.Fatalf("ListWallpapers after import = (%+v, %v), want system a.png and local fresh.png", merged, err)
	}

	// A user file takes the place of the bundled one of the same name.
	writeTestPNG(t, filepath.Join(dataDir, "wallpapers", "yomi", "a.png"), solidRGBA(1920, 1080, color.RGBA{R: 1, G: 2, B: 3, A: 255}))
	merged, err = svc.ListWallpapers("yomi")
	if err != nil || len(merged) != 2 || merged[0].Name != "a.png" || merged[0].Source != "local" {
		t.Fatalf("ListWallpapers with a user a.png = (%+v, %v), want it to replace the system one", merged, err)
	}
}
