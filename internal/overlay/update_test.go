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
	want := overlay.ClockPreset{Style: overlay.StyleCyber, Position: overlay.PosBottomLeft, Size: overlay.SizeM}
	if got := cfg.Themes["kage"]; got != want {
		t.Errorf("Themes[kage] = %+v, want %+v", got, want)
	}

	if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Style: "bogus"}}); !errors.Is(err, overlay.ErrInvalidStyle) {
		t.Errorf("Update(bogus style) err = %v, want ErrInvalidStyle", err)
	}
}

// The clock's on/off switch is global: changing it must not pin the theme's
// clock look as a user override.
func TestManagerUpdateOfGlobalFieldsCreatesNoThemeOverride(t *testing.T) {
	t.Parallel()

	mgr := overlay.NewManager(overlay.Deps{HomeDir: t.TempDir()})
	for name, patch := range map[string]overlay.Patch{
		"clock off": {Clock: overlay.ClockPreset{Enabled: boolPtr(false)}},
		// What a client written against the full-replace contract sends when
		// only the switch changed: the clock block repeats current values.
		"full config": {
			Clock: overlay.ClockPreset{Enabled: boolPtr(false), Style: overlay.StyleStacked, Position: overlay.PosTopRight, Size: overlay.SizeM},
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
	if err != nil || cfg.Clock.Enabled {
		t.Errorf("Config = (%+v, %v), want clock off", cfg, err)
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
			_, err := m.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Enabled: boolPtr(false)}})
			return err
		},
		"Toggle": func(m *overlay.Manager) error { _, err := m.Toggle("clock"); return err },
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
  "themes": {"kage": {"style": "cyber", "position": "top-right", "size": "M"}, "shiro": {"style": "japanese"}}
}`)
			if err := mutate(mgr); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			raw := readOverlayFile(t, home)
			if !strings.Contains(raw, `"shiro"`) {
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

// Deleting overlay.json is how a user resets it. What kaikid read from the
// file before must not come back, neither on a read nor through the next write.
func TestManagerForgetsDeletedFile(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
	mgr.ApplyThemeClockDefaults(overlay.StyleOutline, overlay.PosTopLeft, overlay.SizeS)
	if _, err := mgr.Update("kage", overlay.Patch{
		Clock: overlay.ClockPreset{Style: overlay.StyleCyber, Enabled: boolPtr(false)},
	}); err != nil {
		t.Fatalf("seed Update: %v", err)
	}
	if err := os.Remove(overlayFile(home)); err != nil {
		t.Fatalf("remove overlay.json: %v", err)
	}

	wantClock := overlay.ClockConfig{Enabled: true, Style: overlay.StyleOutline, Position: overlay.PosTopLeft, Size: overlay.SizeS}
	cfg, err := mgr.Config()
	if err != nil || cfg.Clock != wantClock || len(cfg.Themes) != 0 {
		t.Errorf("Config after delete = (%+v, %v), want the theme's clock defaults and nothing saved", cfg, err)
	}
	wantClock.Enabled = false
	cfg, err = mgr.Toggle("clock")
	if err != nil || cfg.Clock != wantClock || len(cfg.Themes) != 0 {
		t.Errorf("Toggle after delete = (%+v, %v), want the theme's defaults with the clock hidden", cfg, err)
	}
	if raw := readOverlayFile(t, home); strings.Contains(raw, "cyber") || strings.Contains(raw, `"themes"`) {
		t.Errorf("deleted content written back:\n%s", raw)
	}
}

// A patch that changes nothing must not touch the file: not create it, and
// not reformat one the user wrote.
func TestManagerUpdateWithoutChangeWritesNothing(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
	if _, err := mgr.Update("kage", overlay.Patch{}); err != nil {
		t.Fatalf("empty Update: %v", err)
	}
	if _, err := os.Stat(overlayFile(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("overlay.json exists after an empty patch (stat err = %v)", err)
	}

	const handWritten = `{"clock":{"enabled":true,"style":"cyber","position":"center","size":"L"},"activate_linux":{"enabled":false,"lang":"ru"}}`
	writeOverlayFile(t, home, handWritten)
	cfg, err := mgr.Update("kage", overlay.Patch{
		Clock: overlay.ClockPreset{Style: overlay.StyleCyber, Enabled: boolPtr(true)},
	})
	if err != nil || cfg.Clock.Style != overlay.StyleCyber || len(cfg.Themes) != 0 {
		t.Errorf("no-op Update = (%+v, %v), want the config as it is", cfg, err)
	}
	if got := readOverlayFile(t, home); got != handWritten {
		t.Errorf("no-op Update rewrote the file:\n%s", got)
	}
}

// Whether the clock shows used to be saved per theme. Those entries are dead
// now, and a file kaikid writes should not keep them around to mislead.
func TestManagerDropsLegacyPerThemeEnabledOnSave(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	writeOverlayFile(t, home, `{
  "clock": {"enabled": true, "style": "cyber", "position": "center", "size": "L"},
  "activate_linux": {"enabled": false, "lang": "en"},
  "themes": {"kage": {"enabled": false, "style": "cyber"}, "yomi": {"enabled": true, "size": "S"}}
}`)
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
	cfg, err := mgr.Toggle("clock")
	if err != nil || cfg.Themes["kage"].Style != overlay.StyleCyber || cfg.Themes["yomi"].Size != overlay.SizeS {
		t.Fatalf("Toggle = (%+v, %v), want both theme looks kept", cfg, err)
	}
	if raw := readOverlayFile(t, home); strings.Count(raw, `"enabled"`) != 1 {
		t.Errorf("overlay.json still records enabled per theme:\n%s", raw)
	}
}

// A file that parses but holds a value kaiki does not know is as broken as a
// typo, and the error has to say which file to open.
func TestManagerNamesFileWithInvalidValue(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	writeOverlayFile(t, home, `{"clock":{"enabled":true,"style":"neon","position":"center","size":"L"},"activate_linux":{"enabled":false,"lang":"en"}}`)
	_, err := overlay.NewManager(overlay.Deps{HomeDir: home}).Config()
	if !errors.Is(err, overlay.ErrInvalidState) || !strings.Contains(err.Error(), overlayFile(home)) {
		t.Errorf("Config err = %v, want ErrInvalidState naming %s", err, overlayFile(home))
	}
}

// The watermark left the core in 0.3. A file from before still has its block:
// it loads whatever the block holds, and the next write leaves the block out.
func TestManagerIgnoresAndDropsRemovedWatermarkBlock(t *testing.T) {
	t.Parallel()

	for name, block := range map[string]string{
		"as written by 0.4": `{"enabled": true, "lang": "ru"}`,
		"unknown language":  `{"enabled": false, "lang": "jp"}`,
		"not an object":     `"yes"`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			writeOverlayFile(t, home, `{
  "clock": {"enabled": true, "style": "cyber", "position": "center", "size": "L"},
  "activate_linux": `+block+`,
  "themes": {"kage": {"style": "cyber"}}
}`)
			mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
			cfg, err := mgr.Config()
			if err != nil || cfg.Clock.Style != overlay.StyleCyber || cfg.Themes["kage"].Style != overlay.StyleCyber {
				t.Fatalf("Config = (%+v, %v), want the clock and themes as written", cfg, err)
			}
			if raw := readOverlayFile(t, home); !strings.Contains(raw, "activate_linux") {
				t.Errorf("a read rewrote the file:\n%s", raw)
			}
			if _, err := mgr.Toggle("clock"); err != nil {
				t.Fatalf("Toggle(clock): %v", err)
			}
			raw := readOverlayFile(t, home)
			if strings.Contains(raw, "activate_linux") || !strings.Contains(raw, `"kage"`) {
				t.Errorf("overlay.json after a write:\n%s", raw)
			}
		})
	}
}

// The watermark's toggle targets are gone with it.
func TestManagerToggleRejectsRemovedWatermarkTargets(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
	for _, target := range []string{"activate", "activate-linux"} {
		if _, err := mgr.Toggle(target); !errors.Is(err, overlay.ErrInvalidTarget) {
			t.Errorf("Toggle(%s) err = %v, want ErrInvalidTarget", target, err)
		}
	}
	if _, err := os.Stat(overlayFile(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a rejected toggle created overlay.json (stat err = %v)", err)
	}
}

// A key of a newer KaikiDE is not a retired one: it stays.
func TestManagerKeepsUnknownKeysOnSave(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	writeOverlayFile(t, home, `{
  "clock": {"enabled": true, "style": "cyber", "position": "center", "size": "L", "tilt": 4},
  "future": 1,
  "themes": {"kage": {"style": "cyber", "shade": "x"}}
}`)
	if _, err := overlay.NewManager(overlay.Deps{HomeDir: home}).Toggle("clock"); err != nil {
		t.Fatal(err)
	}
	raw := readOverlayFile(t, home)
	for _, key := range []string{`"tilt"`, `"future"`, `"shade"`} {
		if !strings.Contains(raw, key) {
			t.Errorf("overlay.json lost %s:\n%s", key, raw)
		}
	}
}
