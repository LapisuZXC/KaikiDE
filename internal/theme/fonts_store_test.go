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

// fonts.json holds the overrides of every theme. One stray comma must not let
// the next change replace them all with a single entry.
func TestBrokenFontsStoreIsAnErrorAndIsNotOverwritten(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		CacheDir:  filepath.Join(home, ".cache", "kaiki"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:    &fakeFontRunner{fcList: "Inter\t0\t/usr/share/fonts/Inter.ttf\n"},
	})
	ctx := context.Background()
	if _, err := svc.Apply(ctx, "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply yomi: %v", err)
	}

	fontsFile := filepath.Join(cfgDir, "kaiki", "fonts.json")
	if err := os.MkdirAll(filepath.Dir(fontsFile), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, broken := range []string{
		`{"themes": {"kage": {"ui": "Inter"}, "shiro": {"mono": "Iosevka"},}}`,
		``,
		`[]`,
	} {
		writeRawFile(t, fontsFile, []byte(broken))

		_, err := svc.ApplyFonts(ctx, "", theme.FontConfig{UI: "Inter"}, theme.FontsReset{})
		if !errors.Is(err, theme.ErrInvalidFontsStore) || !strings.Contains(err.Error(), "fonts.json") {
			t.Errorf("ApplyFonts over %q: err = %v, want ErrInvalidFontsStore naming the file", broken, err)
		}
		if _, err := svc.ApplyFonts(ctx, "", theme.FontConfig{}, theme.FontsReset{Theme: true}); !errors.Is(err, theme.ErrInvalidFontsStore) {
			t.Errorf("reset over %q: err = %v, want ErrInvalidFontsStore", broken, err)
		}
		if got := readFileStr(t, fontsFile); got != broken {
			t.Errorf("broken fonts.json was rewritten: %q -> %q", broken, got)
		}
	}

	// The desktop keeps working on the theme's own fonts while the file is broken.
	if resolved, err := svc.Load("yomi"); err != nil || resolved.Fonts.UI != "JetBrainsMono Nerd Font" {
		t.Errorf("Load(yomi) with a broken store = (%+v, %v), want theme defaults", resolved.Fonts, err)
	}

	// Once repaired, a change keeps the other themes' entries.
	writeRawFile(t, fontsFile, []byte(`{"themes": {"kage": {"ui": "Inter"}}}`))
	if _, err := svc.ApplyFonts(ctx, "", theme.FontConfig{UI: "Inter"}, theme.FontsReset{}); err != nil {
		t.Fatalf("ApplyFonts after repair: %v", err)
	}
	if got := readFileStr(t, fontsFile); !strings.Contains(got, `"kage"`) || !strings.Contains(got, `"yomi"`) {
		t.Errorf("fonts.json after repair lost an entry:\n%s", got)
	}
}

// A problem in targets.json has nothing to do with the font or the radius the
// user picked: the change is saved, and the error must say so.
func TestSavedChangeWithABrokenTargetSaysItIsSaved(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	mustWriteThemeFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"), `{"builtin":{"btop":false}}`)
	svc := newWithBaseThemes(t, theme.Deps{HomeDir: home, ProcDir: t.TempDir()})
	ctx := context.Background()

	radius := 3
	_, fontErr := svc.ApplyFonts(ctx, "", theme.FontConfig{UI: "Inter"}, theme.FontsReset{})
	_, uiErr := svc.ApplyUI(ctx, "", theme.UIOverride{Radius: &radius}, theme.UIReset{})
	for name, err := range map[string]error{"fonts": fontErr, "ui": uiErr} {
		if !errors.Is(err, theme.ErrTargetFailed) || errors.Is(err, theme.ErrInvalidFont) {
			t.Errorf("%s: err = %v, want ErrTargetFailed only", name, err)
			continue
		}
		if !strings.HasPrefix(err.Error(), "saved, but ") || !strings.Contains(err.Error(), "targets.json") {
			t.Errorf("%s: err = %q, want it to say the change is saved and name targets.json", name, err)
		}
	}
	cur, err := svc.CurrentID()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Load(cur); err != nil || got.Fonts.UI != "Inter" || got.UI.Radius != 3 {
		t.Errorf("theme = %+v, %v; want both changes in it", got, err)
	}
}
