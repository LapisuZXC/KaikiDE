package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// hyprlock.conf has no quoting and runs `text = cmd[...]`, so a line break in a
// wallpaper's file name would let an imported theme add a command to the lock screen.
const hostileWallpaper = "a\n}\nlabel {\n    text = cmd[update:1000] id\n}\nbackground {\n    path = x.png"

// newToolsEnv is newPackEnv with every program installed, so all targets apply.
func newToolsEnv(t *testing.T, packJSON string, wallpapers map[string]string) packEnv {
	t.Helper()
	env := newPackEnv(t, packJSON, wallpapers)
	if err := os.MkdirAll(filepath.Join(env.home, ".config", "hypr"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(env.home, ".config", "kaiki"), 0o750); err != nil {
		t.Fatal(err)
	}
	env.svc = newWithBaseThemes(t, theme.Deps{
		HomeDir:  env.home,
		CacheDir: filepath.Join(env.home, ".cache", "kaiki"),
		DataDir:  env.dataDir,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	return env
}

func TestImportRefusesControlCharactersInFileNames(t *testing.T) {
	t.Parallel()
	for _, name := range []string{hostileWallpaper, "a\rb.png", "a\x1b[2Jb.png"} {
		env := newPackEnv(t, `{"theme": "kage"}`, map[string]string{name: "png-bytes"})
		if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); !errors.Is(err, theme.ErrInvalidBundle) {
			t.Errorf("Import with a wallpaper named %q: err = %v, want ErrInvalidBundle", name, err)
		}
	}
}

func TestWallpaperWithControlCharactersIsNeverSelected(t *testing.T) {
	t.Parallel()
	env := newToolsEnv(t, "", nil)
	dir := filepath.Join(env.dataDir, "wallpapers", "kage")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{hostileWallpaper, "z.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("png-bytes"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if _, err := env.svc.Apply(ctx, "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.SetWallpaper(ctx, filepath.Join(dir, hostileWallpaper), true); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Errorf("SetWallpaper: err = %v, want ErrInvalidTheme", err)
	}
	for range 2 {
		res, err := env.svc.CycleWallpaper(ctx, "next", true)
		if err != nil {
			t.Fatal(err)
		}
		if res.Name != "z.png" || res.Total != 1 {
			t.Errorf("CycleWallpaper = %q of %d, want z.png of 1", res.Name, res.Total)
		}
	}
	conf := readFileStr(t, filepath.Join(env.home, ".config", "hypr", "hyprlock.conf"))
	if strings.Contains(conf, "] id") {
		t.Errorf("hyprlock.conf took a command from a file name:\n%s", conf)
	}
}

// "#" starts a comment in hyprlang and is written "##".
func TestHyprlockEscapesHashInWallpaperPath(t *testing.T) {
	t.Parallel()
	env := newToolsEnv(t, `{"theme": "kage", "default": "sunset #2.png"}`, map[string]string{"sunset #2.png": "png-bytes"})
	ctx := context.Background()
	if _, err := env.svc.Apply(ctx, "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Import(ctx, env.pack, theme.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	conf := readFileStr(t, filepath.Join(env.home, ".config", "hypr", "hyprlock.conf"))
	if !strings.Contains(conf, "sunset ##2.png\n") {
		t.Errorf("hyprlock.conf does not escape #:\n%s", conf[:400])
	}
}

func TestSetWallpaperLeavesSwitchedOffTargetsAlone(t *testing.T) {
	t.Parallel()
	env := newToolsEnv(t, `{"theme": "kage"}`, map[string]string{"a.png": "a"})
	writeJSONFile(t, filepath.Join(env.home, ".config", "kaiki", "targets.json"), `{"builtin":{"hyprlock":false,"rofi":false}}`)
	lock := filepath.Join(env.home, ".config", "hypr", "hyprlock.conf")
	writeJSONFile(t, lock, "# mine\n")
	ctx := context.Background()
	if _, err := env.svc.Apply(ctx, "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Import(ctx, env.pack, theme.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.SetWallpaper(ctx, filepath.Join(env.dataDir, "wallpapers", "kage", "a.png"), true); err != nil {
		t.Fatal(err)
	}
	if got := readFileStr(t, lock); got != "# mine\n" {
		t.Errorf("hyprlock.conf was rewritten while its target is off:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(env.home, ".config", "rofi", "theme.rasi")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("rofi/theme.rasi was written while its target is off: %v", err)
	}
}
