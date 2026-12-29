package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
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

func TestEveryWriterOfFontsJSONWaitsForTheOthers(t *testing.T) {
	const other = `{"themes": {"other": {"ui": "Kept"}, "yomi": {"ui": "Old"}}}`
	for name, edit := range map[string]func(*theme.Service) error{
		"edit": func(s *theme.Service) error {
			_, err := s.ApplyFonts(context.Background(), "yomi", theme.FontConfig{UI: "New"}, theme.FontsReset{})
			return err
		},
		"theme delete": func(s *theme.Service) error {
			_, err := s.Delete("yomi", theme.DeleteOptions{NoBackup: true})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			svc := newWithBaseThemes(t, theme.Deps{HomeDir: home})
			path := filepath.Join(home, ".config", "kaiki", "fonts.json")
			writeRawFile(t, path, []byte(`{"themes": {"yomi": {"ui": "Old"}}}`))
			whileLocked(t, path, other, func() error { return edit(svc) })
			if got := readFileStr(t, path); !strings.Contains(got, "Kept") || strings.Contains(got, "Old") {
				t.Errorf("fonts.json after both writers:\n%s", got)
			}
		})
	}
}
