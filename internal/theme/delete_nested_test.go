package theme_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// The whole wallpaper folder goes, so all of it has to be in the backup and in
// the count, also what the user sorted into folders of their own.
func TestDeleteBacksUpNestedWallpapers(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dataDir := filepath.Join(home, "data")
	wpDir := filepath.Join(dataDir, "wallpapers", "custom")
	if err := os.MkdirAll(filepath.Join(wpDir, "mine", "night"), 0o750); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"01.png": "top", "mine/01.png": "same name", "mine/night/02.png": "deep"}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(wpDir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A linked folder is only a link here: its files are not the theme's.
	pictures := filepath.Join(home, "Pictures")
	if err := os.MkdirAll(pictures, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pictures, "own.png"), []byte("own"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(pictures, filepath.Join(wpDir, "linked")); err != nil {
		t.Fatal(err)
	}
	svc := newWithBaseThemes(t, theme.Deps{HomeDir: home, DataDir: dataDir, StateFile: filepath.Join(home, "state.json")})

	dry, err := svc.Delete("custom", theme.DeleteOptions{DryRun: true})
	if err != nil || dry.RemovedWallpapers != 4 {
		t.Fatalf("dry run = (%+v, %v), want 4 wallpapers", dry, err)
	}
	rep, err := svc.Delete("custom", theme.DeleteOptions{})
	if err != nil || rep.RemovedWallpapers != 4 {
		t.Fatalf("Delete = (%+v, %v), want 4 wallpapers", rep, err)
	}
	for name, body := range files {
		got, err := os.ReadFile(filepath.Clean(filepath.Join(rep.BackupPath, "wallpapers", name)))
		if err != nil || string(got) != body {
			t.Errorf("backup of %s = (%q, %v), want %q", name, got, err, body)
		}
	}
	if to, err := os.Readlink(filepath.Join(rep.BackupPath, "wallpapers", "linked")); err != nil || to != pictures {
		t.Errorf("backup of the link = (%q, %v), want %q", to, err, pictures)
	}
	if _, err := os.Stat(filepath.Join(pictures, "own.png")); err != nil {
		t.Errorf("a file behind the link is gone: %v", err)
	}
	if _, err := os.Stat(wpDir); !os.IsNotExist(err) {
		t.Errorf("wallpaper folder still there: %v", err)
	}
}
