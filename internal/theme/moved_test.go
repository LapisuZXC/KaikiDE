package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// upgradedHome is a machine whose KaikiDE had shiro and yomi built in.
type upgradedHome struct {
	home, data, system string
	runner             *fakeFontRunner
	svc                *theme.Service
}

func newUpgradedHome(t *testing.T, state, settings string) upgradedHome {
	t.Helper()
	home := t.TempDir()
	u := upgradedHome{
		home: home, data: filepath.Join(home, ".local", "share", "kaiki"),
		system: filepath.Join(home, "system"), runner: &fakeFontRunner{},
	}
	for path, body := range map[string]string{
		filepath.Join(home, ".local", "state", "kaiki", "state.json"): state,
		filepath.Join(home, ".config", "kaiki", "theme.json"):         settings,
		filepath.Join(u.system, "wallpapers", "kage", "moon.jpg"):     "moon",
	} {
		if body != "" {
			writeUnder(t, path, body)
		}
	}
	u.svc = theme.New(theme.Deps{
		HomeDir: home, DataDir: u.data, SystemDataDir: u.system,
		WaylandDisplay: "wayland-test", Runner: u.runner,
		LookPath: func(name string) (string, error) {
			if name == "awww" {
				return "/usr/bin/awww", nil
			}
			return "", os.ErrNotExist
		},
	})
	return u
}

func (f *fakeFontRunner) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	for i, call := range f.calls {
		out[i] = strings.Join(call, " ")
	}
	return out
}

func (f *fakeFontRunner) ran(prefix string) bool {
	return slices.ContainsFunc(f.commands(), func(c string) bool { return strings.HasPrefix(c, prefix) })
}

func writeUnder(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (u upgradedHome) userTheme(id string) string {
	return filepath.Join(u.home, ".config", "kaiki", "themes", id+".json")
}

func TestOnlyKageIsOfferedOnANewMachine(t *testing.T) {
	t.Parallel()
	u := newUpgradedHome(t, "", "")
	ids, err := u.svc.DiscoverIDs()
	if err != nil || !slices.Equal(ids, []string{"kage"}) {
		t.Errorf("ids = %v, %v; want kage alone", ids, err)
	}
	if adopted, err := u.svc.AdoptMoved(); err != nil || len(adopted) != 0 {
		t.Errorf("adopted = %v, %v; want nothing", adopted, err)
	}
	if _, err := os.Stat(u.userTheme("shiro")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a theme nobody uses was written: %v", err)
	}
	_, err = u.svc.ResolveTargetID("shiro")
	if !errors.Is(err, theme.ErrNotFound) || !strings.Contains(err.Error(), "kaiki theme import "+theme.BaseThemesRepo) {
		t.Errorf("err = %v, want how to get the theme", err)
	}
}

// Each way a machine can count on a moved theme keeps it, before kaikid has
// written it out and after.
func TestAMovedThemeInUseSurvivesTheUpgrade(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, state, settings, child, id, active string
	}{
		{name: "active", state: `{"theme": "shiro"}`, id: "shiro", active: "shiro"},
		{name: "default", settings: `{"default_theme": "yomi"}`, id: "yomi", active: "yomi"},
		{name: "extended", child: `{"extends": "yomi", "label": "Mine"}`, id: "yomi", active: "kage"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			u := newUpgradedHome(t, tc.state, tc.settings)
			if tc.child != "" {
				writeUnder(t, u.userTheme("mine"), tc.child)
			}
			before, err := u.svc.Load(tc.id)
			if err != nil {
				t.Fatalf("before adoption: %v", err)
			}
			if cur, err := u.svc.CurrentID(); err != nil || cur != tc.active {
				t.Errorf("current = %q, %v; want %q", cur, err, tc.active)
			}
			if ids, err := u.svc.AdoptMoved(); err != nil || !slices.Equal(ids, []string{tc.id}) {
				t.Fatalf("adopted = %v, %v; want %s", ids, err, tc.id)
			}
			after, err := u.svc.Load(tc.id)
			if err != nil || after.Label != before.Label || after.Colors != before.Colors || after.Fastfetch != before.Fastfetch {
				t.Errorf("adopted theme = %+v (%v), want %+v", after, err, before)
			}
			for _, path := range []string{u.userTheme(tc.id), filepath.Join(u.data, "logos", tc.id+".png")} {
				if _, err := os.Stat(path); err != nil {
					t.Error(err)
				}
			}
			if ids, err := u.svc.AdoptMoved(); err != nil || len(ids) != 0 {
				t.Errorf("second adoption = %v, %v; want nothing", ids, err)
			}
		})
	}
}

func TestAnAdoptedThemeStaysAfterASwitchAndCanBeDeleted(t *testing.T) {
	t.Parallel()
	u := newUpgradedHome(t, `{"theme": "shiro"}`, "")
	if _, err := u.svc.Apply(context.Background(), "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatal(err)
	}
	if ids, err := u.svc.DiscoverIDs(); err != nil || !slices.Contains(ids, "shiro") {
		t.Fatalf("ids = %v, %v; want shiro kept", ids, err)
	}
	if _, err := u.svc.Delete("shiro", theme.DeleteOptions{NoBackup: true}); err != nil {
		t.Fatal(err)
	}
	if ids, err := u.svc.DiscoverIDs(); err != nil || slices.Contains(ids, "shiro") {
		t.Errorf("ids = %v, %v; want shiro gone", ids, err)
	}
	if _, err := os.Stat(filepath.Join(u.data, "logos", "shiro.png")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("its logo stayed: %v", err)
	}
}

func TestAdoptionLeavesTheUsersFileAlone(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"edited": `{"extends": "kage", "label": "My Shiro"}`,
		"broken": `{"label": `,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUpgradedHome(t, `{"theme": "shiro"}`, "")
			writeUnder(t, u.userTheme("shiro"), body)
			if ids, err := u.svc.AdoptMoved(); err != nil || len(ids) != 0 {
				t.Errorf("adopted = %v, %v; want nothing", ids, err)
			}
			if got, err := os.ReadFile(u.userTheme("shiro")); err != nil || string(got) != body {
				t.Errorf("file = %q, %v; want it untouched", got, err)
			}
		})
	}
}

// The wallpapers go with the package. Kage's covers for them until the import
// brings them back, and is never recorded as the user's choice.
func TestAMovedThemeWithoutItsWallpaperIsNotBlack(t *testing.T) {
	t.Parallel()
	gone := "/usr/share/kaiki/wallpapers/shiro/gone.jpg"
	u := newUpgradedHome(t, `{"theme": "shiro", "wallpapers": {"shiro": "`+gone+`"}}`, "")
	if _, err := u.svc.AdoptMoved(); err != nil {
		t.Fatal(err)
	}
	if err := u.svc.CoverMissingWallpaper(context.Background()); err != nil {
		t.Fatal(err)
	}
	moon := filepath.Join(u.system, "wallpapers", "kage", "moon.jpg")
	if !u.runner.ran("awww img " + moon) {
		t.Errorf("commands = %v, want awww to show %s", u.runner.commands(), moon)
	}
	if got := u.svc.LoadState().Wallpapers["shiro"]; got != gone {
		t.Errorf("choice = %q, want it untouched", got)
	}

	raw, err := os.ReadFile(u.userTheme("shiro"))
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "shiro")
	writeBundle(t, bundle, string(raw), map[string]string{"wallpapers/pines.jpg": "pines"})
	if rep, err := u.svc.Import(context.Background(), bundle, theme.ImportOptions{}); err != nil || !rep.Kept {
		t.Fatalf("Import = %+v, %v; want the adopted theme kept", rep, err)
	}
	pines := filepath.Join(u.data, "wallpapers", "shiro", "pines.jpg")
	if !u.runner.ran("awww img "+pines) || u.svc.LoadState().Wallpapers["shiro"] != pines {
		t.Errorf("commands = %v, state = %v; want %s shown and chosen", u.runner.commands(), u.svc.LoadState(), pines)
	}
	if err := u.svc.CoverMissingWallpaper(context.Background()); err != nil {
		t.Fatal(err)
	}
	if last := u.runner.commands(); strings.Contains(last[len(last)-1], moon) {
		t.Errorf("a theme with wallpapers was covered: %v", last)
	}
}
