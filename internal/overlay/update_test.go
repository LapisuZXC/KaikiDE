package overlay_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/overlay"
)

func overlayFile(home string) string {
	return filepath.Join(home, ".config", "kaiki", "overlay.json")
}

func boolPtr(v bool) *bool { return &v }

// Two patches that name different fields must both survive: the second one
// carries no stale copy of the first.
func TestManagerUpdateMergesPartialPatches(t *testing.T) {
	t.Parallel()

	mgr := overlay.NewManager(overlay.Deps{HomeDir: t.TempDir()})
	if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Style: overlay.StyleCyber}}); err != nil {
		t.Fatalf("Update(style): %v", err)
	}
	cfg, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Position: overlay.PosBottomLeft}})
	if err != nil {
		t.Fatalf("Update(position): %v", err)
	}
	if cfg.Clock.Style != overlay.StyleCyber || cfg.Clock.Position != overlay.PosBottomLeft || cfg.Clock.Size != overlay.SizeM || !cfg.Clock.Enabled {
		t.Errorf("clock after two patches = %+v, want cyber/bottom-left/M enabled", cfg.Clock)
	}
	if cfg.ActivateLinux.Enabled || cfg.ActivateLinux.Lang != overlay.LangEN {
		t.Errorf("activate_linux changed by clock patches: %+v", cfg.ActivateLinux)
	}
	want := overlay.ClockPreset{Style: overlay.StyleCyber, Position: overlay.PosBottomLeft, Size: overlay.SizeM}
	if got := cfg.Themes["kage"]; got != want {
		t.Errorf("Themes[kage] = %+v, want %+v", got, want)
	}

	if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Style: "bogus"}}); !errors.Is(err, overlay.ErrInvalidStyle) {
		t.Errorf("Update(bogus style) err = %v, want ErrInvalidStyle", err)
	}
	if _, err := mgr.Update("kage", overlay.Patch{ActivateLinux: overlay.ActivatePatch{Lang: "xx"}}); !errors.Is(err, overlay.ErrInvalidLang) {
		t.Errorf("Update(bogus lang) err = %v, want ErrInvalidLang", err)
	}
}

// The watermark and the clock's on/off switch are global: changing them must
// not pin the theme's clock look as a user override.
func TestManagerUpdateOfGlobalFieldsCreatesNoThemeOverride(t *testing.T) {
	t.Parallel()

	mgr := overlay.NewManager(overlay.Deps{HomeDir: t.TempDir()})
	for name, patch := range map[string]overlay.Patch{
		"watermark on":   {ActivateLinux: overlay.ActivatePatch{Enabled: boolPtr(true)}},
		"watermark lang": {ActivateLinux: overlay.ActivatePatch{Lang: overlay.LangRU}},
		"clock off":      {Clock: overlay.ClockPreset{Enabled: boolPtr(false)}},
		// What a client written against the full-replace contract sends when
		// only the watermark changed: the clock block repeats current values.
		"full config": {
			Clock:         overlay.ClockPreset{Enabled: boolPtr(false), Style: overlay.StyleStacked, Position: overlay.PosTopRight, Size: overlay.SizeM},
			ActivateLinux: overlay.ActivatePatch{Enabled: boolPtr(true), Lang: overlay.LangRU},
		},
	} {
		cfg, err := mgr.Update("kage", patch)
		if err != nil {
			t.Fatalf("%s: Update: %v", name, err)
		}
		if len(cfg.Themes) != 0 {
			t.Errorf("%s: Themes = %+v, want no per-theme clock override", name, cfg.Themes)
		}
	}
	cfg, err := mgr.Config()
	if err != nil || !cfg.ActivateLinux.Enabled || cfg.ActivateLinux.Lang != overlay.LangRU || cfg.Clock.Enabled {
		t.Errorf("Config = (%+v, %v), want watermark on/ru and clock off", cfg, err)
	}
}

// A clock hidden with toggle stays hidden across theme switches, also when the
// theme has an override saved by a version that recorded "enabled" per theme.
func TestToggledOffClockSurvivesThemeSwitch(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	writeOverlayFile(t, home, `{
  "clock": {"enabled": true, "style": "cyber", "position": "center", "size": "L"},
  "activate_linux": {"enabled": false, "lang": "en"},
  "themes": {"kage": {"enabled": true, "style": "cyber", "position": "center", "size": "L"}}
}`)
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
	if cfg, err := mgr.Update("yomi", overlay.Patch{Clock: overlay.ClockPreset{Style: overlay.StyleOutline}}); err != nil || cfg.Themes["yomi"].Enabled != nil {
		t.Fatalf("Update(yomi) = (%+v, %v), want an override without enabled", cfg, err)
	}
	if cfg, err := mgr.Toggle("clock"); err != nil || cfg.Clock.Enabled {
		t.Fatalf("Toggle(clock) = (%+v, %v), want disabled", cfg, err)
	}
	themeDefault := overlay.ClockPreset{Style: overlay.StyleEditorial}
	for _, id := range []string{"kage", "yomi", "shiro"} {
		cfg, err := mgr.ApplyThemePreset(id, themeDefault)
		if err != nil || cfg.Clock.Enabled {
			t.Errorf("ApplyThemePreset(%s) = (%+v, %v), want the clock to stay disabled", id, cfg.Clock, err)
		}
	}
	if cfg, err := mgr.ResetThemeOverride("kage", themeDefault); err != nil || cfg.Clock.Enabled || cfg.Clock.Style != overlay.StyleEditorial {
		t.Errorf("ResetThemeOverride(kage) = (%+v, %v), want editorial and still disabled", cfg.Clock, err)
	}
}

// overlay.json is a file the user edits: every write starts from what is on
// disk now, not from what kaikid read earlier.
func TestManagerRereadsFileBeforeEveryWrite(t *testing.T) {
	t.Parallel()

	mutations := map[string]func(m *overlay.Manager) error{
		"Update": func(m *overlay.Manager) error {
			_, err := m.Update("kage", overlay.Patch{ActivateLinux: overlay.ActivatePatch{Enabled: boolPtr(true)}})
			return err
		},
		"Toggle": func(m *overlay.Manager) error { _, err := m.Toggle("activate"); return err },
		"ApplyThemePreset": func(m *overlay.Manager) error {
			_, err := m.ApplyThemePreset("yomi", overlay.ClockPreset{Style: overlay.StyleOutline})
			return err
		},
		"ResetThemeOverride": func(m *overlay.Manager) error {
			_, err := m.ResetThemeOverride("kage", overlay.ClockPreset{})
			return err
		},
		"RemoveThemeOverride": func(m *overlay.Manager) error { return m.RemoveThemeOverride("kage") },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
			if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Style: overlay.StyleCyber}}); err != nil {
				t.Fatalf("seed Update: %v", err)
			}
			// A hand edit while the manager holds its earlier read.
			writeOverlayFile(t, home, `{
  "clock": {"enabled": true, "style": "cyber", "position": "top-right", "size": "M"},
  "activate_linux": {"enabled": false, "lang": "ru"},
  "themes": {"kage": {"style": "cyber", "position": "top-right", "size": "M"}, "shiro": {"style": "japanese"}}
}`)
			if err := mutate(mgr); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			raw := readOverlayFile(t, home)
			if !strings.Contains(raw, `"lang": "ru"`) || !strings.Contains(raw, `"shiro"`) {
				t.Errorf("%s wrote a stale copy over the hand edit:\n%s", name, raw)
			}
		})
	}
}

func TestManagerLeavesBrokenFileUntouched(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
	// Warm the manager first: a broken file must stop writes even after a good read.
	if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Style: overlay.StyleCyber}}); err != nil {
		t.Fatalf("seed Update: %v", err)
	}
	const broken = `{"clock": {"style": "cyber",},}`
	writeOverlayFile(t, home, broken)

	if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Size: overlay.SizeL}}); !errors.Is(err, overlay.ErrInvalidState) {
		t.Errorf("Update err = %v, want ErrInvalidState", err)
	}
	if _, err := mgr.Toggle("clock"); !errors.Is(err, overlay.ErrInvalidState) {
		t.Errorf("Toggle err = %v, want ErrInvalidState", err)
	}
	if _, err := mgr.ApplyThemePreset("yomi", overlay.ClockPreset{}); !errors.Is(err, overlay.ErrInvalidState) {
		t.Errorf("ApplyThemePreset err = %v, want ErrInvalidState", err)
	}
	if got := readOverlayFile(t, home); got != broken {
		t.Errorf("broken overlay.json was rewritten:\n%s", got)
	}
}

func writeOverlayFile(t *testing.T, home, body string) {
	t.Helper()
	path := overlayFile(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write overlay.json: %v", err)
	}
}

func readOverlayFile(t *testing.T, home string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(overlayFile(home)))
	if err != nil {
		t.Fatalf("read overlay.json: %v", err)
	}
	return string(raw)
}
