package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// importYomiCopy puts a user copy of the built-in yomi in place the way the
// import error message suggests: with --force.
func importYomiCopy(t *testing.T, env packEnv) {
	t.Helper()
	writeJSONFile(t, filepath.Join(env.pack, "theme.json"), `{"id":"yomi","label":"My Yomi","colors":{"bg0":"#11131a","accent1":"#5ce1e6"}}`)
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	if got, err := env.svc.Load("yomi"); err != nil || got.Label != "My Yomi" {
		t.Fatalf("Load after import = (%q, %v), want the user copy", got.Label, err)
	}
}

func TestDeleteUserCopyBringsTheBuiltinThemeBack(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, "", map[string]string{"mine.png": "bundle"})
	wpDir := filepath.Join(env.dataDir, "wallpapers", "yomi")
	if err := os.MkdirAll(wpDir, 0o750); err != nil {
		t.Fatal(err)
	}
	// `make install` puts the bundled wallpapers in the user's directory, so
	// it holds files that did not come with the copy.
	writeJSONFile(t, filepath.Join(wpDir, "bundled.png"), "bundled")
	importYomiCopy(t, env)
	if err := env.svc.SaveState(theme.State{Theme: "yomi", Wallpapers: map[string]string{"yomi": filepath.Join(wpDir, "mine.png")}}); err != nil {
		t.Fatal(err)
	}
	if yomi := findSummary(t, env.svc, "yomi"); yomi.Builtin {
		t.Error("List calls a user copy built-in, so the theme panel offers no way to remove it")
	}

	rep, err := env.svc.Delete("yomi", theme.DeleteOptions{})
	if err != nil {
		t.Fatalf("Delete of a user copy: %v", err)
	}
	if !rep.BuiltinRestored || !rep.RemovedThemeFile || rep.RemovedWallpapers != 1 {
		t.Errorf("report = %+v, want the theme file and 1 wallpaper removed and the built-in restored", rep)
	}
	for _, name := range []string{"yomi.json", filepath.Join("wallpapers", "mine.png")} {
		if _, err := os.Stat(filepath.Join(rep.BackupPath, name)); err != nil {
			t.Errorf("backup of %s: %v", name, err)
		}
	}
	if got, err := env.svc.Load("yomi"); err != nil || got.Label == "My Yomi" {
		t.Errorf("Load after delete = (%q, %v), want the built-in yomi", got.Label, err)
	}
	if yomi := findSummary(t, env.svc, "yomi"); !yomi.Builtin || !yomi.Active {
		t.Errorf("List after delete = %+v, want the built-in yomi, still active", yomi)
	}
	if _, err := os.Stat(filepath.Join(wpDir, "mine.png")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("wallpaper of the copy is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wpDir, "bundled.png")); err != nil {
		t.Errorf("wallpaper that did not come with the copy is gone: %v", err)
	}
	if got := env.svc.LoadState().Wallpapers["yomi"]; got != "" {
		t.Errorf("state still selects the removed wallpaper %q", got)
	}

	if _, err := env.svc.Delete("yomi", theme.DeleteOptions{}); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Errorf("Delete of the built-in itself: err = %v, want ErrInvalidTheme", err)
	}
	if _, err := os.Stat(filepath.Join(wpDir, "bundled.png")); err != nil {
		t.Errorf("a refused delete removed a wallpaper: %v", err)
	}
}

// Importing the copy a second time must not lose track of what the first one brought.
func TestDeleteUserCopyAfterTwoImportsLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, "", map[string]string{"one.png": "1"})
	importYomiCopy(t, env)
	if err := os.Rename(filepath.Join(env.pack, "wallpapers", "one.png"), filepath.Join(env.pack, "wallpapers", "two.png")); err != nil {
		t.Fatal(err)
	}
	importYomiCopy(t, env)
	rep, err := env.svc.Delete("yomi", theme.DeleteOptions{NoBackup: true})
	if err != nil || rep.RemovedWallpapers != 2 {
		t.Fatalf("Delete = (%+v, %v), want 2 wallpapers removed", rep, err)
	}
	if _, err := os.Stat(filepath.Join(env.dataDir, "wallpapers", "yomi")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("empty wallpaper directory left behind: %v", err)
	}
}

func findSummary(t *testing.T, svc *theme.Service, id string) theme.Summary {
	t.Helper()
	list, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range list {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("theme %q is not listed", id)
	return theme.Summary{}
}
