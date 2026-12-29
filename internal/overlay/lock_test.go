package overlay_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

// whileLocked runs edit while another writer holds the settings directory, which
// writes meanwhile to path. The edit has to wait and start from that file.
func whileLocked(t *testing.T, path, meanwhile string, edit func() error) {
	t.Helper()
	unlock, err := dirlock.Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- edit() }()
	select {
	case err := <-done:
		unlock()
		t.Fatalf("the edit did not wait for the other writer (%v)", err)
	case <-time.After(50 * time.Millisecond):
	}
	err = os.WriteFile(path, []byte(meanwhile), 0o600)
	unlock()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the edit still waits after the lock was released")
	}
}

func TestEveryWriterOfOverlayJSONWaitsForTheOthers(t *testing.T) {
	const other = `{"clock": {"enabled": true}, "themes": {"other": {"size": "L"}, "mine": {"size": "L"}}}`
	for name, edit := range map[string]func(*overlay.Manager) error{
		"toggle": func(m *overlay.Manager) error { _, err := m.Toggle("clock"); return err },
		"edit": func(m *overlay.Manager) error {
			off := false
			_, err := m.Update("mine", overlay.Patch{Clock: overlay.ClockPreset{Enabled: &off}})
			return err
		},
		"theme switch": func(m *overlay.Manager) error {
			_, err := m.ApplyThemePreset("mine", overlay.ClockPreset{})
			return err
		},
		"reset": func(m *overlay.Manager) error {
			_, err := m.ResetThemeOverride("mine", overlay.ClockPreset{})
			return err
		},
		"remove": func(m *overlay.Manager) error { return m.RemoveThemeOverride("mine") },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "kaiki", "overlay.json")
			mgr := overlay.NewManager(overlay.Deps{ConfigDir: dir})
			whileLocked(t, path, other, func() error { return edit(mgr) })
			if cfg, err := mgr.Config(); err != nil || cfg.Themes["other"].Size != overlay.SizeL {
				t.Errorf("the other writer's entry is gone: %+v, %v", cfg.Themes, err)
			}
		})
	}
}
