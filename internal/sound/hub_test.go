package sound_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// The settings hub offers the installed themes to pick from.
func TestFinderThemesListsInstalledThemes(t *testing.T) {
	root := tree(t, map[string]string{
		"home/sounds/mine/index.theme":            "[Sound Theme]\nInherits=kaiki-shrine\n",
		"home/sounds/kaiki-shrine/stereo/x.wav":   "",
		"sys/sounds/kaiki-shrine/index.theme":     "[Sound Theme]\n",
		"sys/sounds/freedesktop/stereo/bell.oga":  "",
		"sys/sounds/ocean/index.theme":            "[Sound Theme]\n",
		"sys/sounds/not a theme/index.theme":      "[Sound Theme]\n",
		"sys/sounds/empty-dir/readme.txt":         "",
		"sys/sounds/stray-file":                   "",
		"relative/sounds/skipped/index.theme":     "[Sound Theme]\n",
		"sys/sounds/.hidden/index.theme":          "[Sound Theme]\n",
		"sys/sounds/profile-only/5.1/bell.oga":    "",
		"sys/sounds/profile-only/5.1/index.theme": "",
	})
	f := sound.Finder{DataDirs: []string{filepath.Join(root, "home"), filepath.Join(root, "sys"), "relative", filepath.Join(root, "absent")}}
	want := []string{"freedesktop", "kaiki-shrine", "mine", "ocean"}
	if got := f.Themes(); !reflect.DeepEqual(got, want) {
		t.Errorf("Themes() = %v, want %v", got, want)
	}
}

// The list is a JSON array in the status, also when it is empty.
func TestFinderThemesWithoutAnyIsEmptyNotNil(t *testing.T) {
	if got := (sound.Finder{DataDirs: []string{t.TempDir()}}).Themes(); got == nil || len(got) != 0 {
		t.Errorf("Themes() = %#v, want an empty list", got)
	}
}

// The status tells a settings surface what it may offer and what a reset
// goes back to, and names an event's override files even when one is missing.
func TestDescribeCarriesThemesDefaultsAndOverrides(t *testing.T) {
	root := tree(t, map[string]string{
		"data/sounds/kaiki-shrine/stereo/device-added.wav": "",
		"data/sounds/ocean/index.theme":                    "[Sound Theme]\n",
		"home/mine.oga":                                    "",
	})
	r := sound.Resolver{Finder: sound.Finder{DataDirs: []string{filepath.Join(root, "data")}}, Home: filepath.Join(root, "home")}
	s := sound.DefaultSettings()
	s.Config.Volume = 35
	s.Config.Enabled = false
	s.Config.Theme = "ocean"
	s.Config.Events = map[string]sound.EventConfig{"power-plug": {File: "~/gone.oga"}}
	s.Local = sound.Local{"device-added": "~/mine.oga", "power-plug": "~/also-gone.oga"}

	st := r.Describe(s)
	if want := []string{"kaiki-shrine", "ocean"}; !reflect.DeepEqual(st.Themes, want) {
		t.Errorf("themes = %v, want %v", st.Themes, want)
	}
	if st.Defaults != (sound.Defaults{Enabled: true, Theme: "kaiki-shrine", Volume: 60}) {
		t.Errorf("defaults = %+v", st.Defaults)
	}
	byID := map[string]sound.EventStatus{}
	for _, e := range st.Events {
		byID[e.ID] = e
	}
	if e := byID["device-added"]; e.LocalFile != "~/mine.oga" || e.ConfigFile != "" || e.Source != "local" || e.File != filepath.Join(root, "home/mine.oga") {
		t.Errorf("device-added = %+v, want the machine-local file in force", e)
	}
	// Both overrides are missing: nothing plays, and the status still says
	// what the files ask for.
	if e := byID["power-plug"]; e.LocalFile != "~/also-gone.oga" || e.ConfigFile != "~/gone.oga" || e.File != "" {
		t.Errorf("power-plug = %+v, want both overrides named and no file", e)
	}
	if e := byID["battery-low"]; e.LocalFile != "" || e.ConfigFile != "" {
		t.Errorf("battery-low = %+v, want no overrides", e)
	}
}

// A preview is how the user decides whether to switch an event on: it plays
// whatever the switches and Do Not Disturb say.
func TestPreviewPlaysThroughTheSwitchesAndDoNotDisturb(t *testing.T) {
	f := newFixture(t)
	s := sound.DefaultSettings()
	s.Config.Enabled = false
	s.Config.Volume = 30
	s.Config.Events = map[string]sound.EventConfig{"device-added": {Enabled: ptr(false)}}
	f.svc.SetSettings(s)
	f.dnd = true

	for _, event := range []string{"device-added", "desktop-logout", "message-new-instant"} {
		if out := f.svc.Preview(event); out != sound.Played {
			t.Errorf("Preview(%s) = %q, want played", event, out)
		}
	}
	f.svc.Wait()
	if got := f.player.played(); len(got) != 3 {
		t.Errorf("played %v, want the three events", got)
	}
	for _, p := range f.player.played() {
		if p.volume != 30 {
			t.Errorf("%s previewed at volume %d, want the set volume 30", p.file, p.volume)
		}
	}
}

func TestPreviewStillHasNothingToPlayWithoutAFile(t *testing.T) {
	f := newFixture(t)
	for event, want := range map[string]sound.Outcome{
		"screen-capture": sound.Disabled, // the theme's .disabled marker
		"desktop-login":  sound.NoFile,
		"bell":           sound.UnknownEvent,
	} {
		if out := f.svc.Preview(event); out != want {
			t.Errorf("Preview(%s) = %q, want %q", event, out, want)
		}
	}
	f.svc.Wait()
	if n := len(f.player.played()); n != 0 {
		t.Errorf("%d sounds played", n)
	}
}

// A held preview key must not stack players either.
func TestPreviewKeepsTheRateLimit(t *testing.T) {
	f := newFixture(t)
	if out := f.svc.Preview("device-added"); out != sound.Played {
		t.Fatalf("first preview = %q", out)
	}
	if out := f.svc.Preview("device-added"); out != sound.RateLimited {
		t.Errorf("second preview at the same instant = %q, want rate-limited", out)
	}
	f.svc.Wait()
}
