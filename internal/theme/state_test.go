package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestStateLivesInXDGStateDir(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o750); err != nil {
		t.Fatal(err)
	}
	// Starship is the one installed app, so the write guard records one file in its ledger.
	svc := theme.New(theme.Deps{
		HomeDir:  home,
		ProcDir:  t.TempDir(),
		Runner:   &fakeRunner{},
		Signaler: &fakeSignaler{},
		LookPath: func(bin string) (string, error) {
			if bin == "starship" {
				return "/usr/bin/starship", nil
			}
			return "", os.ErrNotExist
		},
	})
	if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := readFileStr(t, filepath.Join(home, ".local", "state", "kaiki", "state.json")); got == "" {
		t.Error("state.json empty")
	}
	if _, err := os.Stat(filepath.Join(home, ".cache", "kaiki", "state.json")); !os.IsNotExist(err) {
		t.Errorf("state.json written to the cache: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "kaiki", "written.json")); err != nil {
		t.Errorf("write ledger not in the state dir: %v", err)
	}
}

func TestCurrentIDFallsBackToDefaultTheme(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		settings string
		state    string
		want     string
	}{
		{name: "no settings and no state picks the first theme", want: "kage"},
		{name: "default_theme applies on a fresh install", settings: `{"default_theme": "shiro"}`, want: "shiro"},
		{name: "state wins over default_theme", settings: `{"default_theme": "shiro"}`, state: `{"theme": "yomi"}`, want: "yomi"},
		{name: "unknown default_theme is ignored", settings: `{"default_theme": "nope"}`, want: "kage"},
		{name: "broken settings are ignored", settings: `{`, want: "kage"},
		{name: "stale state falls back to default_theme", settings: `{"default_theme": "shiro"}`, state: `{"theme": "gone"}`, want: "shiro"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			cfg := filepath.Join(home, ".config", "kaiki")
			stateDir := filepath.Join(home, ".local", "state", "kaiki")
			for _, d := range []string{cfg, stateDir} {
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if tt.settings != "" {
				writeJSONFile(t, filepath.Join(cfg, "theme.json"), tt.settings)
			}
			if tt.state != "" {
				writeJSONFile(t, filepath.Join(stateDir, "state.json"), tt.state)
			}
			svc := theme.New(theme.Deps{HomeDir: home})
			got, err := svc.CurrentID()
			if err != nil || got != tt.want {
				t.Errorf("CurrentID() = (%q, %v), want %q", got, err, tt.want)
			}
		})
	}
}
