package anim_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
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

func TestEveryWriterOfAnimJSONWaitsForTheOthers(t *testing.T) {
	const other = `{"themes": {"other": {"speed": "fast"}, "mine": {"speed": "fast"}}}`
	for name, edit := range map[string]func(*anim.Service) error{
		"edit": func(s *anim.Service) error {
			_, err := s.UpdateConfigForTheme("mine", anim.ThemePreset{WindowStyle: anim.StylePaper})
			return err
		},
		"theme switch": func(s *anim.Service) error {
			_, err := s.ApplyThemePreset(context.Background(), "mine", anim.ThemePreset{}, anim.ApplyOptions{Quiet: true})
			return err
		},
		"reset": func(s *anim.Service) error {
			_, err := s.ResetThemeOverride("mine", anim.ThemePreset{})
			return err
		},
		"remove": func(s *anim.Service) error { return s.RemoveThemeOverride("mine") },
	} {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			svc := anim.New(anim.Deps{HomeDir: tmp, ConfigDir: filepath.Join(tmp, "config"), CacheDir: filepath.Join(tmp, "cache"), DataDir: filepath.Join(tmp, "data")})
			whileLocked(t, svc.ConfigPath(), other, func() error { return edit(svc) })
			if cfg, err := svc.LoadConfig(); err != nil || cfg.Themes["other"].Speed != anim.SpeedFast {
				t.Errorf("the other writer's entry is gone: %+v, %v", cfg.Themes, err)
			}
		})
	}
}
