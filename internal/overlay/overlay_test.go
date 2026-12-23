package overlay_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/overlay"
)

func TestStylesCanvasSizeAndValidation(t *testing.T) {
	t.Parallel()

	styles := overlay.Styles()
	if len(styles) != 6 {
		t.Fatalf("len(Styles) = %d, want 6", len(styles))
	}
	for _, meta := range styles {
		wS, hS := overlay.CanvasSize(meta.ID, overlay.SizeS)
		wM, hM := overlay.CanvasSize(meta.ID, overlay.SizeM)
		wL, hL := overlay.CanvasSize(meta.ID, overlay.SizeL)
		if wS >= wM || wM >= wL || hS >= hM || hM >= hL {
			t.Errorf("style %s sizes not strictly increasing: S=(%d,%d) M=(%d,%d) L=(%d,%d)", meta.ID, wS, hS, wM, hM, wL, hL)
		}
		wantSec := meta.ID == overlay.StyleCyber || meta.ID == overlay.StyleAnalog
		if got := overlay.StyleHasSeconds(meta.ID); got != wantSec {
			t.Errorf("StyleHasSeconds(%s) = %v, want %v", meta.ID, got, wantSec)
		}
	}

	def := overlay.DefaultConfig()
	if err := overlay.ValidateConfig(def); err != nil {
		t.Fatalf("ValidateConfig(DefaultConfig) err = %v", err)
	}

	badStyle := def
	badStyle.Clock.Style = "bogus"
	if err := overlay.ValidateConfig(badStyle); !errors.Is(err, overlay.ErrInvalidStyle) {
		t.Errorf("bad style err = %v, want ErrInvalidStyle", err)
	}

	badPos := def
	badPos.Clock.Position = "middle-earth"
	if err := overlay.ValidateConfig(badPos); !errors.Is(err, overlay.ErrInvalidPosition) {
		t.Errorf("bad position err = %v, want ErrInvalidPosition", err)
	}

	badSize := def
	badSize.Clock.Size = "XL"
	if err := overlay.ValidateConfig(badSize); !errors.Is(err, overlay.ErrInvalidSize) {
		t.Errorf("bad size err = %v, want ErrInvalidSize", err)
	}

	badLang := def
	badLang.ActivateLinux.Lang = "jp"
	if err := overlay.ValidateConfig(badLang); !errors.Is(err, overlay.ErrInvalidLang) {
		t.Errorf("bad lang err = %v, want ErrInvalidLang", err)
	}
}

func TestManagerPersistenceAndToggle(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})

	cfg, err := mgr.Config()
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if !cfg.Clock.Enabled || cfg.ActivateLinux.Enabled || cfg.Clock.Style != overlay.StyleStacked {
		t.Fatalf("unexpected default cfg: %+v", cfg)
	}

	updated := overlay.Config{
		Clock: overlay.ClockConfig{
			Enabled:  true,
			Style:    overlay.StyleCyber,
			Position: overlay.PosBottomLeft,
			Size:     overlay.SizeL,
		},
		ActivateLinux: overlay.ActivateConfig{
			Enabled: true,
			Lang:    overlay.LangEN,
		},
	}
	if _, err := mgr.Update("", overlay.Patch{
		Clock:         overlay.ClockPreset{Style: overlay.StyleCyber, Position: overlay.PosBottomLeft, Size: overlay.SizeL},
		ActivateLinux: overlay.ActivatePatch{Enabled: boolPtr(true)},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	reopened := overlay.NewManager(overlay.Deps{HomeDir: home})
	loaded, err := reopened.Config()
	if err != nil {
		t.Fatalf("reopened.Config: %v", err)
	}
	if loaded.Clock != updated.Clock || loaded.ActivateLinux != updated.ActivateLinux {
		t.Fatalf("reloaded = %+v, want %+v", loaded, updated)
	}

	toggledClock, err := reopened.Toggle("clock")
	if err != nil || toggledClock.Clock.Enabled {
		t.Fatalf("Toggle(clock) = (%+v, %v), want clock disabled", toggledClock, err)
	}
	toggledAct, err := reopened.Toggle("activate-linux")
	if err != nil || toggledAct.ActivateLinux.Enabled {
		t.Fatalf("Toggle(activate-linux) = (%+v, %v), want activate disabled", toggledAct, err)
	}
}

func TestManagerRejectsCorruptOverlayState(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	stateFile := filepath.Join(home, ".config", "kaiki", "overlay.json")
	if err := os.MkdirAll(filepath.Dir(stateFile), 0o750); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})

	for _, raw := range []string{"null\n", `{"clock":{"enabled":true,"style":"bad","position":"top-right","size":"M"},"activate_linux":{"enabled":false,"lang":"ru"}}`} {
		if err := os.WriteFile(stateFile, []byte(raw), 0o600); err != nil {
			t.Fatalf("write state: %v", err)
		}
		if _, err := mgr.Config(); !errors.Is(err, overlay.ErrInvalidState) {
			t.Errorf("Config(%q) err = %v, want ErrInvalidState", raw, err)
		}
	}
	if _, err := mgr.Toggle("unknown"); !errors.Is(err, overlay.ErrInvalidTarget) {
		t.Errorf("Toggle(unknown) err = %v, want ErrInvalidTarget", err)
	}
}

func TestManagerApplyThemeClockDefaults(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})

	mgr.ApplyThemeClockDefaults(overlay.StyleOutline, overlay.PosTopLeft, overlay.SizeS)
	cfg, err := mgr.Config()
	if err != nil {
		t.Fatalf("Config failed: %v", err)
	}
	if cfg.Clock.Style != overlay.StyleOutline || cfg.Clock.Position != overlay.PosTopLeft || cfg.Clock.Size != overlay.SizeS {
		t.Errorf("Clock after ApplyThemeClockDefaults = %+v, want outline/top-left/S", cfg.Clock)
	}

	// Once user persists overlay.json, theme defaults must not override it.
	if _, err := mgr.Update("", overlay.Patch{ActivateLinux: overlay.ActivatePatch{Lang: overlay.LangRU}}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	mgr.ApplyThemeClockDefaults(overlay.StyleJapanese, overlay.PosBottomRight, overlay.SizeL)
	cfgAfter, err := mgr.Config()
	if err != nil {
		t.Fatalf("Config after Update failed: %v", err)
	}
	if cfgAfter.Clock.Style != overlay.StyleOutline || cfgAfter.Clock.Position != overlay.PosTopLeft {
		t.Errorf("persisted overlay.json was overridden by theme defaults: %+v", cfgAfter.Clock)
	}
}

func TestManagerPerThemeClockSwitchOverrideAndReset(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})

	kagePreset := overlay.ClockPreset{Style: overlay.StyleEditorial, Position: overlay.PosTopCenter, Size: overlay.SizeM}
	yomiPreset := overlay.ClockPreset{Style: overlay.StyleOutline, Position: overlay.PosTopLeft, Size: overlay.SizeM}
	shiroPreset := overlay.ClockPreset{Style: overlay.StyleJapanese, Position: overlay.PosTopCenter, Size: overlay.SizeM}

	if cfg, err := mgr.ApplyThemePreset("kage", kagePreset); err != nil || cfg.Clock.Style != overlay.StyleEditorial {
		t.Fatalf("ApplyThemePreset(kage) = (%+v, %v)", cfg, err)
	}
	if cfg, err := mgr.ApplyThemePreset("yomi", yomiPreset); err != nil || cfg.Clock.Style != overlay.StyleOutline || cfg.Clock.Position != overlay.PosTopLeft {
		t.Fatalf("ApplyThemePreset(yomi) = (%+v, %v)", cfg, err)
	}
	if cfg, err := mgr.ApplyThemePreset("shiro", shiroPreset); err != nil || cfg.Clock.Style != overlay.StyleJapanese {
		t.Fatalf("ApplyThemePreset(shiro) = (%+v, %v)", cfg, err)
	}

	// Customize kage to cyber/bottom-left/L without affecting yomi or shiro.
	customKage := overlay.ClockPreset{Style: overlay.StyleCyber, Position: overlay.PosBottomLeft, Size: overlay.SizeL}
	if _, err := mgr.Update("kage", overlay.Patch{Clock: customKage}); err != nil {
		t.Fatalf("Update(kage): %v", err)
	}

	if cfg, err := mgr.ApplyThemePreset("yomi", yomiPreset); err != nil || cfg.Clock.Style != overlay.StyleOutline {
		t.Fatalf("switch back to yomi = (%+v, %v), want outline", cfg, err)
	}
	if cfg, err := mgr.ApplyThemePreset("kage", kagePreset); err != nil || cfg.Clock.Style != overlay.StyleCyber || cfg.Clock.Position != overlay.PosBottomLeft || cfg.Clock.Size != overlay.SizeL {
		t.Fatalf("switch back to kage = (%+v, %v), want saved cyber/bottom-left/L", cfg, err)
	}

	// Resetting kage clears its override and restores kagePreset while preserving yomi.
	resetCfg, err := mgr.ResetThemeOverride("kage", kagePreset)
	if err != nil || resetCfg.Clock.Style != overlay.StyleEditorial || resetCfg.Clock.Position != overlay.PosTopCenter {
		t.Fatalf("ResetThemeOverride(kage) = (%+v, %v), want editorial/top-center", resetCfg, err)
	}
	if _, exists := resetCfg.Themes["kage"]; exists {
		t.Errorf("kage override still present after reset")
	}
}
