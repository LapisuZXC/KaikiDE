package theme_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestLoginTargetFollowsThemeWallpaperAndFonts(t *testing.T) {
	home := t.TempDir()
	loginDir := filepath.Join(home, "login")
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	active := ""
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir: home, ConfigDir: filepath.Join(home, ".config"), StateDir: filepath.Join(home, "state"), DataDir: dataDir,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
		LoginDir: func() string { return active },
	})
	for name, body := range map[string]string{"a.jpg": "first", "b.jpg": "second"} {
		path := filepath.Join(dataDir, "wallpapers", "shiro", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		writeRawFile(t, path, []byte(body))
	}

	if err := svc.ApplyLogin(t.Context()); !errors.Is(err, theme.ErrLoginOff) {
		t.Errorf("ApplyLogin while off = %v, want ErrLoginOff", err)
	}
	if err := os.Mkdir(loginDir, 0o750); err != nil {
		t.Fatal(err)
	}
	// Turned on while the service lives, as with a running kaikid.
	active = loginDir
	if _, err := svc.Apply(t.Context(), "shiro", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	conf := readFileStr(t, filepath.Join(loginDir, "theme.conf"))
	for _, want := range []string{`variant="light"`, `background="` + filepath.Join(loginDir, "background") + `"`, "radius=6"} {
		if !strings.Contains(conf, want) {
			t.Errorf("theme.conf lacks %s:\n%s", want, conf)
		}
	}
	first := readFileStr(t, filepath.Join(loginDir, "background"))
	if _, err := svc.CycleWallpaper(t.Context(), "next", true); err != nil {
		t.Fatal(err)
	}
	if got := readFileStr(t, filepath.Join(loginDir, "background")); got == first {
		t.Errorf("the background is still %q after a wallpaper change", got)
	}
	for _, name := range []string{"theme.conf", "background"} {
		info, err := os.Stat(filepath.Join(loginDir, name))
		if err != nil || info.Mode().Perm() != 0o644 {
			t.Errorf("%s: mode %v, %v; the greeter must be able to read it", name, info.Mode(), err)
		}
	}
	entries, _ := os.ReadDir(loginDir)
	if len(entries) != 2 {
		t.Errorf("login dir holds %d files, want theme.conf and background only", len(entries))
	}
}
