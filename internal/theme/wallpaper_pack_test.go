package theme_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// packEnv is a throwaway HOME with a wallpaper pack for the built-in yomi on disk.
type packEnv struct {
	home, dataDir, pack string
	svc                 *theme.Service
}

func newPackEnv(t *testing.T, packJSON string, wallpapers map[string]string) packEnv {
	t.Helper()
	home := t.TempDir()
	pack := filepath.Join(t.TempDir(), "yomi-katana")
	if err := os.MkdirAll(filepath.Join(pack, "wallpapers"), 0o750); err != nil {
		t.Fatal(err)
	}
	if packJSON != "" {
		writeJSONFile(t, filepath.Join(pack, "pack.json"), packJSON)
	}
	for name, body := range wallpapers {
		if err := os.WriteFile(filepath.Join(pack, "wallpapers", name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	svc := theme.New(theme.Deps{
		HomeDir:       home,
		CacheDir:      filepath.Join(home, ".cache", "kaiki"),
		DataDir:       dataDir,
		SystemDataDir: filepath.Join(home, "system"),
		LookPath:      func(string) (string, error) { return "", os.ErrNotExist },
	})
	return packEnv{home: home, dataDir: dataDir, pack: pack, svc: svc}
}

// A pack adds wallpapers to an existing theme instead of making a new one, and
// its default becomes that theme's wallpaper: that is the point of importing it.
func TestImportWallpaperPackAddsWallpapersAndSelectsDefault(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, `{"theme": "yomi", "default": "katana.png"}`, map[string]string{
		"katana.png": "png-bytes",
		"night.jpg":  "jpg-bytes",
	})

	rep, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	want := filepath.Join(env.dataDir, "wallpapers", "yomi", "katana.png")
	if !rep.Pack || rep.ThemeID != "yomi" || rep.Wallpapers != 2 || rep.DefaultWallpaper != want {
		t.Errorf("report = %+v, want a yomi pack of 2 with default %s", rep, want)
	}
	for name, body := range map[string]string{"katana.png": "png-bytes", "night.jpg": "jpg-bytes"} {
		got, err := os.ReadFile(filepath.Join(env.dataDir, "wallpapers", "yomi", name)) //nolint:gosec // test-owned temp path
		if err != nil || string(got) != body {
			t.Errorf("installed %s = %q, %v", name, got, err)
		}
	}
	if got := env.svc.LoadState().Wallpapers["yomi"]; got != want {
		t.Errorf("state wallpaper for yomi = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(env.home, ".config", "kaiki", "themes", "yomi.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a pack must not write a user theme that shadows the built-in: stat err = %v", err)
	}
}

// Without "default" the pack only adds wallpapers and leaves the choice alone.
func TestImportWallpaperPackWithoutDefaultKeepsSelection(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, `{"theme": "yomi"}`, map[string]string{"katana.png": "png"})

	rep, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if rep.DefaultWallpaper != "" || env.svc.LoadState().Wallpapers["yomi"] != "" {
		t.Errorf("default = %q, state = %v; want both untouched", rep.DefaultWallpaper, env.svc.LoadState().Wallpapers)
	}
}

func TestImportWallpaperPackDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, `{"theme": "yomi", "default": "katana.png"}`, map[string]string{"katana.png": "png"})

	rep, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{DryRun: true})
	if err != nil || !rep.DryRun || !rep.Pack {
		t.Fatalf("dry run = %+v, %v", rep, err)
	}
	if _, err := os.Stat(filepath.Join(env.dataDir, "wallpapers", "yomi")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dry run created the wallpaper dir: %v", err)
	}
	if len(env.svc.LoadState().Wallpapers) != 0 {
		t.Errorf("dry run changed state: %v", env.svc.LoadState())
	}
}

func TestImportWallpaperPackRejectsBadPacks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		pack  string
		files map[string]string
		want  error
	}{
		{"unknown theme", `{"theme": "nope"}`, map[string]string{"a.png": "x"}, theme.ErrNotFound},
		{"no theme", `{}`, map[string]string{"a.png": "x"}, theme.ErrInvalidBundle},
		{"default not in the pack", `{"theme": "yomi", "default": "b.png"}`, map[string]string{"a.png": "x"}, theme.ErrInvalidBundle},
		{"no wallpapers", `{"theme": "yomi"}`, nil, theme.ErrInvalidBundle},
		{"bad json", `{"theme":`, map[string]string{"a.png": "x"}, theme.ErrInvalidBundle},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := newPackEnv(t, tc.pack, tc.files)
			if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); !errors.Is(err, tc.want) {
				t.Errorf("Import err = %v, want %v", err, tc.want)
			}
		})
	}
}

// A file the user already has under the same name is theirs: a pack never
// replaces a different one silently. Re-importing the same pack is fine.
func TestImportWallpaperPackKeepsUserFiles(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, `{"theme": "yomi"}`, map[string]string{"katana.png": "pack"})
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); err != nil {
		t.Fatalf("first import: %v", err)
	}
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); err != nil {
		t.Fatalf("re-import of the same pack: %v", err)
	}

	dst := filepath.Join(env.dataDir, "wallpapers", "yomi", "katana.png")
	if err := os.WriteFile(dst, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); !errors.Is(err, theme.ErrAlreadyExists) {
		t.Fatalf("import over a different user file: err = %v, want ErrAlreadyExists", err)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, []byte("mine")) { //nolint:gosec // test-owned temp path
		t.Errorf("user file replaced: %q", got)
	}
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{Force: true}); err != nil {
		t.Fatalf("--force: %v", err)
	}
	if got, _ := os.ReadFile(dst); !bytes.Equal(got, []byte("pack")) { //nolint:gosec // test-owned temp path
		t.Errorf("--force did not replace: %q", got)
	}
}

// On the active theme the default is applied the way the wallpaper panel does it.
func TestImportWallpaperPackOnActiveThemeAppliesDefault(t *testing.T) {
	t.Parallel()
	env := newPackEnv(t, `{"theme": "yomi", "default": "katana.png"}`, map[string]string{"katana.png": "png"})
	if err := env.svc.SaveState(theme.State{Theme: "yomi"}); err != nil {
		t.Fatal(err)
	}
	rep, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{})
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	st := env.svc.LoadState()
	if st.Theme != "yomi" || st.Wallpapers["yomi"] != rep.DefaultWallpaper {
		t.Errorf("state = %+v, want yomi active with %s", st, rep.DefaultWallpaper)
	}
}

// A config pack (kaiki pack apply) also has a pack.json, so its manifest,
// which carries "version" and "modules", must not pass for a wallpaper pack:
// the error says which command the directory is for.
func TestImportRejectsConfigPackManifest(t *testing.T) {
	t.Parallel()
	for name, manifest := range map[string]string{
		"config pack":  `{"version": 1, "name": "kaiki-nvim", "modules": {"wm": {}}}`,
		"both kinds":   `{"theme": "yomi", "version": 1}`,
		"modules only": `{"theme": "yomi", "modules": {}}`,
	} {
		env := newPackEnv(t, manifest, map[string]string{"katana.png": "png"})
		_, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{})
		if !errors.Is(err, theme.ErrInvalidBundle) || !strings.Contains(err.Error(), "kaiki pack apply") {
			t.Errorf("%s: err = %v, want ErrInvalidBundle pointing to kaiki pack apply", name, err)
		}
	}
}
