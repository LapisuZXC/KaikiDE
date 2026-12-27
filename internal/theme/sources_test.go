package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func newSourcesService(t *testing.T) (*theme.Service, string) {
	t.Helper()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		CacheDir:  filepath.Join(home, ".cache", "kaiki"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:    &fakeFontRunner{},
	})
	return svc, filepath.Join(cfgDir, "kaiki")
}

func writeSourcesFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFieldSourcesNamesTheThemeFileInTheExtendsChain(t *testing.T) {
	t.Parallel()

	svc, kaikiDir := newSourcesService(t)
	child := filepath.Join(kaikiDir, "themes", "mine.json")
	writeSourcesFile(t, child, `{"extends":"kage","anim":{"speed":"fast"},"ui":{"radius":4}}`)

	got, err := svc.FieldSources("mine")
	if err != nil {
		t.Fatalf("FieldSources: %v", err)
	}
	want := map[string]origin.Source{
		"anim.speed":        {Layer: origin.Theme, Theme: "mine", File: child},
		"ui.radius":         {Layer: origin.Theme, Theme: "mine", File: child},
		"anim.window_style": {Layer: origin.Theme, Theme: "kage"},
		"clock.style":       {Layer: origin.Theme, Theme: "kage"},
		"fonts.ui":          {Layer: origin.Theme, Theme: "kage"},
		"ui.border_width":   {Layer: origin.Theme, Theme: "kage"},
	}
	for key, src := range want {
		if got[key] != src {
			t.Errorf("FieldSources[%q] = %+v, want %+v", key, got[key], src)
		}
	}
	if _, ok := got["anim.engine"]; ok {
		t.Errorf("anim.engine has a theme source %+v, but no theme sets it", got["anim.engine"])
	}
}

func TestFieldSourcesFlagsAUserFileThatShadowsABuiltinTheme(t *testing.T) {
	t.Parallel()

	svc, kaikiDir := newSourcesService(t)
	shadow := filepath.Join(kaikiDir, "themes", "kage.json")
	writeSourcesFile(t, shadow, `{"colors":{"bg0":"#101010","fg0":"#f0f0f0","accent1":"#ff5555"},"anim":{"speed":"smooth"}}`)

	got, err := svc.FieldSources("kage")
	if err != nil {
		t.Fatalf("FieldSources: %v", err)
	}
	want := origin.Source{Layer: origin.Theme, Theme: "kage", File: shadow, ShadowsBuiltin: true}
	if got["anim.speed"] != want {
		t.Errorf("anim.speed = %+v, want %+v", got["anim.speed"], want)
	}
	// The user file replaces the built-in one whole, so nothing of the
	// built-in kage is left to name.
	if _, ok := got["clock.style"]; ok {
		t.Errorf("clock.style = %+v, want no theme source", got["clock.style"])
	}
}

func TestFieldSourcesUnknownTheme(t *testing.T) {
	t.Parallel()

	svc, _ := newSourcesService(t)
	if _, err := svc.FieldSources("nope"); err == nil {
		t.Fatal("FieldSources of an unknown theme succeeded")
	}
}

func TestListFontsNamesTheLayerOfEachFont(t *testing.T) {
	t.Parallel()

	svc, kaikiDir := newSourcesService(t)
	ctx := context.Background()
	if _, err := svc.Apply(ctx, "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	cat, err := svc.ListFonts(ctx)
	if err != nil {
		t.Fatalf("ListFonts: %v", err)
	}
	fromKage := origin.Source{Layer: origin.Theme, Theme: "kage"}
	want := origin.Sources{"ui": fromKage, "mono": fromKage, "cjk": fromKage, "size": fromKage}
	if !reflect.DeepEqual(cat.Sources, want) {
		t.Errorf("sources without an override = %+v, want %+v", cat.Sources, want)
	}

	size := 13
	cat, err = svc.ApplyFonts(ctx, "", theme.FontConfig{UI: "Inter", Size: &size}, theme.FontsReset{})
	if err != nil {
		t.Fatalf("ApplyFonts: %v", err)
	}
	mine := origin.Source{Layer: origin.UserTheme, Theme: "kage", File: filepath.Join(kaikiDir, "fonts.json")}
	want = origin.Sources{"ui": mine, "size": mine, "mono": fromKage, "cjk": fromKage}
	if !reflect.DeepEqual(cat.Sources, want) {
		t.Errorf("sources with an override = %+v, want %+v", cat.Sources, want)
	}

	cat, err = svc.ApplyFonts(ctx, "", theme.FontConfig{}, theme.FontsReset{Theme: true})
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if cat.Sources["ui"] != fromKage || cat.Sources["size"] != fromKage {
		t.Errorf("sources after reset = %+v, want the theme again", cat.Sources)
	}
}

func TestListFontsDefaultLayerForAThemeWithoutFonts(t *testing.T) {
	t.Parallel()

	svc, kaikiDir := newSourcesService(t)
	writeSourcesFile(t, filepath.Join(kaikiDir, "themes", "bare.json"),
		`{"colors":{"bg0":"#101010","fg0":"#f0f0f0","accent1":"#ff5555"}}`)
	ctx := context.Background()
	if _, err := svc.Apply(ctx, "bare", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	cat, err := svc.ListFonts(ctx)
	if err != nil {
		t.Fatalf("ListFonts: %v", err)
	}
	for _, key := range []string{"ui", "mono", "cjk", "size"} {
		if cat.Sources[key] != (origin.Source{Layer: origin.Default}) {
			t.Errorf("sources[%q] = %+v, want the default layer", key, cat.Sources[key])
		}
	}
	if _, ok := cat.Sources["fallback"]; ok {
		t.Errorf("fallback has a source %+v, but nothing sets it", cat.Sources["fallback"])
	}
}
