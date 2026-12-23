package theme_test

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// One imported wallpaper must not hide the wallpapers the package installed.
func TestThemeWallpapersMergeUserAndSystemFiles(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, `{"theme": "yomi"}`, map[string]string{"b.png": "user", "c.png": "user"})
	sysDir := filepath.Join(env.home, "system", "wallpapers", "yomi")
	if err := os.MkdirAll(sysDir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.png", "b.png"} {
		writeJSONFile(t, filepath.Join(sysDir, name), "system")
	}
	ctx := context.Background()
	if _, err := env.svc.Import(ctx, env.pack, theme.ImportOptions{}); err != nil {
		t.Fatal(err)
	}

	if _, err := env.svc.Apply(ctx, "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	userDir := filepath.Join(env.dataDir, "wallpapers", "yomi")
	want := []string{filepath.Join(sysDir, "a.png"), filepath.Join(userDir, "b.png"), filepath.Join(userDir, "c.png")}
	if got := env.svc.LoadState().Wallpapers["yomi"]; got != want[0] {
		t.Errorf("wallpaper after the first switch = %q, want %q", got, want[0])
	}
	for _, next := range []string{want[1], want[2], want[0]} {
		res, err := env.svc.CycleWallpaper(ctx, "next", true)
		if err != nil || res.Path != next || res.Total != 3 {
			t.Fatalf("CycleWallpaper = (%+v, %v), want %q of 3", res, err, next)
		}
	}

	out := filepath.Join(t.TempDir(), "yomi.tar.gz")
	rep, err := env.svc.Export(ctx, "yomi", out, theme.ExportOptions{})
	if err != nil || rep.Wallpapers != 3 {
		t.Fatalf("Export = (%+v, %v), want 3 wallpapers", rep, err)
	}
	if got := tarNames(t, out); !slices.Contains(got, "wallpapers/a.png") || !slices.Contains(got, "wallpapers/c.png") {
		t.Errorf("exported files = %v, want the system and the user wallpapers", got)
	}
}

func tarNames(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for r := tar.NewReader(gz); ; {
		hdr, err := r.Next()
		if errors.Is(err, io.EOF) {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, hdr.Name)
	}
}
