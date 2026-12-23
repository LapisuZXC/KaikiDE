package anim_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/origin"
)

func TestSourcesFollowTheLayerThatSetEachField(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := anim.New(anim.Deps{HomeDir: home})
	kage := anim.ThemePreset{WindowStyle: anim.StyleSmoke, Speed: anim.SpeedSmooth}
	themeSrc := origin.Sources{
		"window_style": {Layer: origin.Theme, Theme: "kage"},
		"speed":        {Layer: origin.Theme, Theme: "base"},
	}
	def := origin.Source{Layer: origin.Default}

	// No anim.json: every value is the built-in one, even where the theme
	// would set another at the next switch.
	got, err := svc.Sources("kage", kage, themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	if got["window_style"] != def || got["speed"] != def || got["engine"] != def || got["native_wobble"] != def {
		t.Errorf("sources without a file = %+v, want the default layer", got)
	}
	if len(got) != 8 {
		t.Errorf("sources list %d fields, want the 8 of anim.json: %+v", len(got), got)
	}

	// The theme switch writes the theme's values into the file.
	if _, err := svc.ApplyThemePreset(context.Background(), "kage", kage, anim.ApplyOptions{}); err != nil {
		t.Fatalf("ApplyThemePreset: %v", err)
	}
	got, err = svc.Sources("kage", kage, themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	if got["window_style"] != themeSrc["window_style"] || got["speed"] != themeSrc["speed"] || got["intensity"] != def {
		t.Errorf("sources after the theme switch = %+v, want the theme for style and speed", got)
	}

	// A change in the hub is saved for the theme as a whole preset, but only
	// the field that differs from the theme is the user's.
	if _, err := svc.UpdateConfigForTheme("kage", anim.ThemePreset{Speed: anim.SpeedFast}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err = svc.Sources("kage", kage, themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	mine := origin.Source{Layer: origin.UserTheme, Theme: "kage", File: filepath.Join(home, ".config", "kaiki", "anim.json")}
	if got["speed"] != mine {
		t.Errorf("speed after an override = %+v, want %+v", got["speed"], mine)
	}
	if got["window_style"] != themeSrc["window_style"] || got["intensity"] != def || got["engine"] != def {
		t.Errorf("untouched fields after an override = %+v, want the theme and the defaults", got)
	}

	// Theme Default removes the override.
	if _, err := svc.ResetThemeOverride("kage", kage); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	got, err = svc.Sources("kage", kage, themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	if got["speed"] != themeSrc["speed"] {
		t.Errorf("speed after reset = %+v, want the theme again", got["speed"])
	}
}

func TestSourcesNameAHandEditedGlobalKeyAsUser(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	path := filepath.Join(home, ".config", "kaiki", "anim.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	body := `{"engine":"native","window_style":"cloth","intensity":"full","speed":"normal","drag_enabled":true,"native_wobble":false,"border_shimmer":true,"blur_enabled":true}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := anim.New(anim.Deps{HomeDir: home})
	got, err := svc.Sources("kage", anim.ThemePreset{Speed: anim.SpeedSmooth}, nil)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	user := origin.Source{Layer: origin.User, File: path}
	if got["engine"] != user || got["native_wobble"] != user || got["speed"] != user {
		t.Errorf("sources = %+v, want engine, native_wobble and speed from the user layer", got)
	}
	if got["window_style"] != (origin.Source{Layer: origin.Default}) {
		t.Errorf("window_style = %+v, want default", got["window_style"])
	}
}

func TestSourcesOfABrokenFileIsAnError(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	path := filepath.Join(home, ".config", "kaiki", "anim.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"engine":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := anim.New(anim.Deps{HomeDir: home}).Sources("kage", anim.ThemePreset{}, nil); err == nil {
		t.Fatal("Sources of a broken anim.json succeeded")
	}
}
