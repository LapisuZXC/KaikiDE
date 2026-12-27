package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestStateLivesInXDGStateDir(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o750); err != nil {
		t.Fatal(err)
	}
	// Starship is the one installed app, so the write guard records one file in its ledger.
	svc := newWithBaseThemes(t, theme.Deps{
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
			svc := newWithBaseThemes(t, theme.Deps{HomeDir: home})
			got, err := svc.CurrentID()
			if err != nil || got != tt.want {
				t.Errorf("CurrentID() = (%q, %v), want %q", got, err, tt.want)
			}
		})
	}
}

// state.json holds the wallpaper of every theme. A file that does not parse is
// kept aside before the next change replaces it.
func TestDamagedStateIsKeptAside(t *testing.T) {
	t.Parallel()
	const damaged = `{"theme": "yomi", "wallpapers": {"kage": "/w/k.png",}}`
	for name, change := range map[string]func(*theme.Service, string) error{
		"switch": func(svc *theme.Service, broken string) error {
			rep, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{NoNotify: true})
			if err == nil && !slices.Contains(rep.Backups, broken) {
				t.Errorf("Backups = %v, want %s named", rep.Backups, broken)
			}
			return err
		},
		"wallpaper": func(svc *theme.Service, _ string) error {
			_, err := svc.CycleWallpaper(context.Background(), "next", true)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			state := filepath.Join(home, ".local", "state", "kaiki", "state.json")
			mustWriteThemeFile(t, state, damaged)
			mustWriteThemeFile(t, filepath.Join(home, ".local", "share", "kaiki", "wallpapers", "kage", "a.png"), "png")
			svc := newWithBaseThemes(t, theme.Deps{HomeDir: home, ProcDir: t.TempDir()})
			// A dry run changes nothing.
			if _, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{DryRun: true}); err != nil {
				t.Fatal(err)
			}
			if got := readFileStr(t, state); got != damaged || pathExistsForTest(state+".kaiki-backup") {
				t.Errorf("a dry run touched state.json: %q", got)
			}
			if err := change(svc, state+".kaiki-backup"); err != nil {
				t.Fatal(err)
			}
			if got := readFileStr(t, state+".kaiki-backup"); got != damaged {
				t.Errorf("state.json.kaiki-backup = %q, want the damaged file", got)
			}
			if st := svc.LoadState(); st.Theme != "kage" {
				t.Errorf("state after the change = %+v", st)
			}
		})
	}
}

// A wallpaper picked for another theme while a switch renders its targets must
// survive the switch.
func TestApplyKeepsStateWrittenMeanwhile(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	hypr := &stateWritingHypr{}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir: home, ProcDir: t.TempDir(), WaylandDisplay: "wayland-test", Hypr: hypr,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	})
	hypr.save = func() error {
		return svc.SaveState(theme.State{Theme: "yomi", Wallpapers: map[string]string{"shiro": "/w/s.png"}})
	}
	if err := os.MkdirAll(filepath.Join(home, ".config", "hypr"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	if !hypr.called {
		t.Fatal("the hyprland target did not run")
	}
	if st := svc.LoadState(); st.Theme != "kage" || st.Wallpapers["shiro"] != "/w/s.png" {
		t.Errorf("state = %+v, want kage active and shiro's wallpaper kept", st)
	}
}

// stateWritingHypr changes state.json in the middle of a switch.
type stateWritingHypr struct {
	save   func() error
	called bool
}

func (*stateWritingHypr) Exec(context.Context, string) error { return nil }

func (*stateWritingHypr) ExecOn(context.Context, string, string) error { return nil }

func (*stateWritingHypr) Monitors(context.Context) ([]hypripc.Monitor, error) { return nil, nil }

func (*stateWritingHypr) Clients(context.Context) ([]hypripc.ClientInfo, error) { return nil, nil }

func (h *stateWritingHypr) Reload(context.Context) error {
	h.called = true
	return h.save()
}

func (h *stateWritingHypr) SetCursor(context.Context, string, int) error { return nil }
