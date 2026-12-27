package theme_test

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const mineJSON = `{"id": "mine", "extends": "kage", "label": "Mine"}`

func tinyPNG(t *testing.T) string {
	t.Helper()
	return pngBytes(t, image.NewGray(image.Rect(0, 0, 1, 1)))
}

// newThemeBundle writes a theme bundle next to a throwaway HOME. files are
// paths inside the bundle.
func newThemeBundle(t *testing.T, themeJSON string, files map[string]string) packEnv {
	t.Helper()
	env := newPackEnv(t, "", nil)
	writeBundle(t, env.pack, themeJSON, files)
	return env
}

func writeBundle(t *testing.T, dir, themeJSON string, files map[string]string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(dir, "theme.json"), themeJSON)
}

func (e packEnv) themeFile(id string) string {
	return filepath.Join(e.home, ".config", "kaiki", "themes", id+".json")
}

func (e packEnv) mustImport(t *testing.T, opts theme.ImportOptions) theme.ImportReport {
	t.Helper()
	rep, err := e.svc.Import(context.Background(), e.pack, opts)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	return rep
}

// The second import of a theme brings what the first one did not have and leaves
// the user's file alone; deleting the theme then takes the files of both.
func TestImportOfTheSameThemeAddsItsFiles(t *testing.T) {
	t.Parallel()
	env := newThemeBundle(t, mineJSON, map[string]string{"wallpapers/a.png": "a", "logos/mine.png": tinyPNG(t)})
	env.mustImport(t, theme.ImportOptions{})
	before, err := os.ReadFile(env.themeFile("mine"))
	if err != nil {
		t.Fatal(err)
	}

	writeBundle(t, env.pack, mineJSON, map[string]string{"wallpapers/a.png": "a", "wallpapers/b.png": "b"})
	rep := env.mustImport(t, theme.ImportOptions{})
	if !rep.Kept || rep.Overwritten || rep.BackupPath != "" {
		t.Errorf("report = %+v, want the theme kept, nothing overwritten", rep)
	}
	if after, err := os.ReadFile(env.themeFile("mine")); err != nil || string(after) != string(before) {
		t.Errorf("theme file changed (%v):\n%s\nwas:\n%s", err, after, before)
	}

	wallpapers := filepath.Join(env.dataDir, "wallpapers", "mine")
	logo := filepath.Join(env.dataDir, "logos", "mine.png")
	for _, path := range []string{filepath.Join(wallpapers, "b.png"), logo} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("after the second import: %v", err)
		}
	}
	if _, err := env.svc.Delete("mine", theme.DeleteOptions{NoBackup: true}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{wallpapers, logo} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s stayed after the theme was deleted: %v", path, err)
		}
	}
}

func TestImportOfTheSameThemeKeepsTheChosenWallpaper(t *testing.T) {
	t.Parallel()
	env := newThemeBundle(t, mineJSON, map[string]string{"wallpapers/a.png": "a", "wallpapers/b.png": "b"})
	env.mustImport(t, theme.ImportOptions{})
	chosen := filepath.Join(env.dataDir, "wallpapers", "mine", "b.png")
	stateDir := filepath.Join(env.home, ".local", "state", "kaiki")
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(stateDir, "state.json"), `{"theme": "kage", "wallpapers": {"mine": "`+chosen+`"}}`)
	env.mustImport(t, theme.ImportOptions{})
	if got := env.svc.LoadState().Wallpapers["mine"]; got != chosen {
		t.Errorf("wallpaper = %q, want %q", got, chosen)
	}
}

// A copy of a built-in theme would hide it, and its fixes with it.
func TestImportOfABuiltinThemeWritesNoCopy(t *testing.T) {
	t.Parallel()
	raw, err := configs.Themes.ReadFile("themes/kage.json")
	if err != nil {
		t.Fatal(err)
	}
	env := newThemeBundle(t, string(raw), map[string]string{"wallpapers/a.png": "a"})
	if rep := env.mustImport(t, theme.ImportOptions{}); !rep.Kept {
		t.Errorf("report = %+v, want the theme kept", rep)
	}
	if _, err := os.Stat(env.themeFile("kage")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a copy of the built-in theme was written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.dataDir, "wallpapers", "kage", "a.png")); err != nil {
		t.Error(err)
	}
}

func TestImportOfTheSameThemeRefusesWhatIsNotTheSame(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		json string
		wall string
	}{
		{"an edited theme", `{"id": "mine", "extends": "kage", "label": "Edited"}`, "a"},
		{"another wallpaper of the same name", mineJSON, "other"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := newThemeBundle(t, mineJSON, map[string]string{"wallpapers/a.png": "a"})
			env.mustImport(t, theme.ImportOptions{})
			writeBundle(t, env.pack, tc.json, map[string]string{"wallpapers/a.png": tc.wall, "wallpapers/new.png": "n"})

			if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); !errors.Is(err, theme.ErrAlreadyExists) {
				t.Fatalf("Import err = %v, want ErrAlreadyExists", err)
			}
			dir := filepath.Join(env.dataDir, "wallpapers", "mine")
			if got, err := os.ReadFile(filepath.Join(dir, "a.png")); err != nil || string(got) != "a" { //nolint:gosec // test-owned temp path
				t.Errorf("a.png = %q, %v; want it untouched", got, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "new.png")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a refused import left new.png: %v", err)
			}
			if rep := env.mustImport(t, theme.ImportOptions{Force: true}); !rep.Overwritten || rep.Kept {
				t.Errorf("forced report = %+v, want overwritten", rep)
			}
		})
	}
}

func TestImportOfTheSameThemeDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	env := newThemeBundle(t, mineJSON, nil)
	env.mustImport(t, theme.ImportOptions{})
	writeBundle(t, env.pack, mineJSON, map[string]string{"wallpapers/a.png": "a"})
	if rep := env.mustImport(t, theme.ImportOptions{DryRun: true}); !rep.Kept || !rep.DryRun {
		t.Errorf("report = %+v", rep)
	}
	if _, err := os.Stat(filepath.Join(env.dataDir, "wallpapers", "mine")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a dry run wrote wallpapers: %v", err)
	}
}

// Fonts and cursors of the first import still belong to the theme when the
// second bundle has none.
func TestImportOfTheSameThemeKeepsWhatItOwned(t *testing.T) {
	t.Parallel()
	env := newThemeBundle(t, mineJSON, map[string]string{"logos/one.png": tinyPNG(t)})
	env.mustImport(t, theme.ImportOptions{})
	writeBundle(t, env.pack, mineJSON, map[string]string{"logos/two.png": tinyPNG(t)})
	env.mustImport(t, theme.ImportOptions{})

	raw, err := os.ReadFile(filepath.Join(env.dataDir, "manifests", "mine.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Logos []string `json:"logos"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if want := []string{"one.png", "two.png"}; !slices.Equal(m.Logos, want) {
		t.Errorf("owned logos = %v, want %v", m.Logos, want)
	}
}
