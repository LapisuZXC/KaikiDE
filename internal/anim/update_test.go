package anim_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
)

func animFile(home string) string {
	return filepath.Join(home, ".config", "kaiki", "anim.json")
}

func animBool(v bool) *bool { return &v }

// Two patches that name different fields must both survive, and neither may
// touch another theme's saved preset.
func TestUpdateConfigForThemeMergesPartialPatches(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := anim.New(anim.Deps{HomeDir: home})
	if _, err := svc.UpdateConfigForTheme("yomi", anim.ThemePreset{WindowStyle: anim.StyleSwarm}); err != nil {
		t.Fatalf("seed yomi: %v", err)
	}

	if _, err := svc.UpdateConfigForTheme("kage", anim.ThemePreset{Engine: anim.EngineNative}); err != nil {
		t.Fatalf("Update(engine): %v", err)
	}
	cfg, err := svc.UpdateConfigForTheme("kage", anim.ThemePreset{BlurEnabled: animBool(false)})
	if err != nil {
		t.Fatalf("Update(blur): %v", err)
	}
	if cfg.Engine != anim.EngineNative || cfg.BlurEnabled || !cfg.DragEnabled || !cfg.NativeWobble || !cfg.BorderShimmer ||
		cfg.WindowStyle != anim.StyleSwarm || cfg.Speed != anim.SpeedNormal {
		t.Errorf("config after two patches = %+v, want native engine, blur off, the rest untouched", cfg)
	}
	if got := cfg.Themes["yomi"]; got.WindowStyle != anim.StyleSwarm || got.Engine != anim.EngineAuto {
		t.Errorf("Themes[yomi] = %+v, want the preset saved for yomi", got)
	}
	if got := cfg.Themes["kage"]; got.Engine != anim.EngineNative || got.BlurEnabled == nil || *got.BlurEnabled {
		t.Errorf("Themes[kage] = %+v, want native engine with blur off", got)
	}

	loaded, err := svc.LoadConfig()
	if err != nil || loaded.Engine != anim.EngineNative || loaded.BlurEnabled || len(loaded.Themes) != 2 {
		t.Errorf("LoadConfig = (%+v, %v), want the merged config on disk", loaded, err)
	}

	if _, err := svc.UpdateConfigForTheme("kage", anim.ThemePreset{Speed: "warp"}); !errors.Is(err, anim.ErrInvalidConfig) {
		t.Errorf("Update(bogus speed) err = %v, want ErrInvalidConfig", err)
	}
}

// A patch that changes nothing is not a user choice: it must not turn the
// theme's defaults into a saved override.
func TestUpdateConfigForThemeWithoutChangeWritesNothing(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := anim.New(anim.Deps{HomeDir: home})
	for name, patch := range map[string]anim.ThemePreset{
		"empty":         {},
		"current value": {Engine: anim.EngineAuto, BlurEnabled: animBool(true)},
	} {
		cfg, err := svc.UpdateConfigForTheme("kage", patch)
		if err != nil || cfg.Engine != anim.EngineAuto || len(cfg.Themes) != 0 {
			t.Errorf("%s: Update = (%+v, %v), want defaults and no override", name, cfg, err)
		}
	}
	if _, err := os.Stat(animFile(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("anim.json exists after no-op patches (stat err = %v)", err)
	}
}

func TestUpdateConfigForThemeLeavesBrokenFileUntouched(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	const broken = `{"engine": "native",}`
	if err := os.MkdirAll(filepath.Dir(animFile(home)), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(animFile(home), []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := anim.New(anim.Deps{HomeDir: home})
	if _, err := svc.UpdateConfigForTheme("kage", anim.ThemePreset{Speed: anim.SpeedFast}); !errors.Is(err, anim.ErrInvalidConfig) {
		t.Errorf("Update err = %v, want ErrInvalidConfig", err)
	}
	raw, err := os.ReadFile(filepath.Clean(animFile(home)))
	if err != nil || string(raw) != broken {
		t.Errorf("broken anim.json was rewritten: (%q, %v)", raw, err)
	}
}

// A file that parses but holds a value kaiki does not know is as broken as a
// typo, and the error has to say which file to open.
func TestLoadConfigNamesFileWithInvalidValue(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(animFile(home)), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"engine":"auto","window_style":"cloth","intensity":"full","speed":"warp"}`,
		`{"engine":"auto","window_style":"cloth","intensity":"full","speed":"fast","themes":{"kage":{"speed":"warp"}}}`,
	} {
		if err := os.WriteFile(animFile(home), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := anim.New(anim.Deps{HomeDir: home}).LoadConfig()
		if !errors.Is(err, anim.ErrInvalidConfig) || !strings.Contains(err.Error(), animFile(home)) {
			t.Errorf("LoadConfig(%s) err = %v, want ErrInvalidConfig naming %s", body, err, animFile(home))
		}
	}
}
