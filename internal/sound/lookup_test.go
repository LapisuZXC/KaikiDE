package sound_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// tree writes files (path -> content) under a new temp dir and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestFinderFind(t *testing.T) {
	root := tree(t, map[string]string{
		// The user's data dir comes first.
		"home/sounds/mine/index.theme":                          "[Sound Theme]\nName=Mine\nInherits=kaiki-shrine\nDirectories=stereo\n",
		"home/sounds/mine/stereo/device-added.oga":              "",
		"home/sounds/mine/stereo/power-plug.disabled":           "",
		"home/sounds/mine/stereo/dialog-error.wav":              "",
		"home/sounds/mine/stereo/dialog-error.ogg":              "",
		"sys/sounds/kaiki-shrine/index.theme":                   "[Sound Theme]\nInherits=freedesktop\nDirectories=stereo\n\n[stereo]\nOutputProfile=stereo\n",
		"sys/sounds/kaiki-shrine/stereo/message.wav":            "",
		"sys/sounds/kaiki-shrine/stereo/power-plug.wav":         "",
		"sys/sounds/kaiki-shrine/stereo/device-added.wav":       "",
		"sys/sounds/freedesktop/stereo/bell.oga":                "",
		"sys/sounds/freedesktop/stereo/message-new-instant.oga": "",
		"sys/sounds/freedesktop/stereo/power-plug.oga":          "",
		// Not a regular file: must not be played.
		"sys/sounds/freedesktop/stereo/complete.oga/x": "",
		// Two profiles, listed surround first; and a loop of parents.
		"sys/sounds/wide/index.theme":               "# comment\n[Other]\nInherits=nope\n[Sound Theme]\nDirectories = 5.1 , stereo, ../escape\nInherits=loop\n",
		"sys/sounds/wide/5.1/bell.oga":              "",
		"sys/sounds/wide/stereo/bell.oga":           "",
		"sys/sounds/wide/stereo/screen-capture.wav": "",
		"sys/sounds/loop/index.theme":               "[Sound Theme]\nInherits=wide,loop\n",
		"sys/sounds/loop/stereo/trash-empty.ogg":    "",
		"sys/sounds/escape/bell.oga":                "",
	})
	f := sound.Finder{DataDirs: []string{filepath.Join(root, "home"), filepath.Join(root, "sys"), filepath.Join(root, "absent")}}
	tests := []struct {
		name        string
		theme, find string
		want        string
		err         error
	}{
		{"in the theme itself", "kaiki-shrine", "message", "sys/sounds/kaiki-shrine/stereo/message.wav", nil},
		{"the theme's own file beats its parent's", "mine", "device-added", "home/sounds/mine/stereo/device-added.oga", nil},
		{"from the parent", "mine", "message", "sys/sounds/kaiki-shrine/stereo/message.wav", nil},
		{"from freedesktop, two levels up", "mine", "bell", "sys/sounds/freedesktop/stereo/bell.oga", nil},
		{"the full name in a parent beats a truncated name in the theme", "kaiki-shrine", "message-new-instant", "sys/sounds/freedesktop/stereo/message-new-instant.oga", nil},
		{"truncated at the last dash, twice", "kaiki-shrine", "message-sent-email", "sys/sounds/kaiki-shrine/stereo/message.wav", nil},
		{"disabled in the theme: no fallback to the parent", "mine", "power-plug", "", sound.ErrDisabled},
		{"the same sound in the parent itself still plays", "kaiki-shrine", "power-plug", "sys/sounds/kaiki-shrine/stereo/power-plug.wav", nil},
		{".oga before .ogg before .wav", "mine", "dialog-error", "home/sounds/mine/stereo/dialog-error.ogg", nil},
		{"nowhere", "mine", "kaiki-theme-switch", "", sound.ErrNotFound},
		{"a directory is not a sound", "kaiki-shrine", "complete", "", sound.ErrNotFound},
		{"a theme that is not installed still falls back to freedesktop", "gone", "bell", "sys/sounds/freedesktop/stereo/bell.oga", nil},
		{"profiles in the index's order", "wide", "bell", "sys/sounds/wide/5.1/bell.oga", nil},
		{"the second profile", "wide", "screen-capture", "sys/sounds/wide/stereo/screen-capture.wav", nil},
		{"parents that loop are visited once", "wide", "trash-empty", "sys/sounds/loop/stereo/trash-empty.ogg", nil},
		{"a theme name cannot leave the sounds dir", "../sounds/escape", "bell", "sys/sounds/freedesktop/stereo/bell.oga", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.Find(tt.theme, tt.find)
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			want := ""
			if tt.want != "" {
				want = filepath.Join(root, filepath.FromSlash(tt.want))
			}
			if got != want {
				t.Errorf("got %s\nwant %s", got, want)
			}
		})
	}
	if !f.HasTheme("mine") || !f.HasTheme("kaiki-shrine") || f.HasTheme("gone") {
		t.Error("HasTheme: want mine and kaiki-shrine installed, gone not")
	}
}

func TestResolverFilePrefersOverrides(t *testing.T) {
	root := tree(t, map[string]string{
		"data/sounds/kaiki-shrine/stereo/device-added.wav":    "",
		"data/sounds/kaiki-shrine/stereo/message.wav":         "",
		"data/sounds/kaiki-shrine/stereo/power-plug.disabled": "",
		"home/sounds/usb.oga":                                 "",
		"abs/plug.wav":                                        "",
	})
	home := filepath.Join(root, "home")
	r := sound.Resolver{Finder: sound.Finder{DataDirs: []string{filepath.Join(root, "data")}}, Home: home}
	themed := filepath.Join(root, "data/sounds/kaiki-shrine/stereo/device-added.wav")
	abs := filepath.Join(root, "abs/plug.wav")
	settings := func(local, config string) sound.Settings {
		s := sound.DefaultSettings()
		if local != "" {
			s.Local["device-added"] = local
		}
		if config != "" {
			s.Config.Events = map[string]sound.EventConfig{"device-added": {File: config}}
		}
		return s
	}
	tests := []struct {
		name          string
		local, config string
		want, source  string
	}{
		{"the theme without overrides", "", "", themed, "theme"},
		{"sounds.json beats the theme", "", abs, abs, "config"},
		{"local.json beats sounds.json; ~/ is the home", "~/sounds/usb.oga", abs, filepath.Join(home, "sounds/usb.oga"), "local"},
		{"a missing local file falls through to sounds.json", "~/gone.oga", abs, abs, "config"},
		{"both missing fall through to the theme", "/gone.oga", "/gone/too.wav", themed, "theme"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, source, err := r.File(settings(tt.local, tt.config), "device-added")
			if err != nil || path != tt.want || source != tt.source {
				t.Errorf("File = %s, %q, %v\nwant %s, %q", path, source, err, tt.want, tt.source)
			}
		})
	}
	if got := r.MissingOverrides(settings("~/gone.oga", abs), "device-added"); !reflect.DeepEqual(got, []string{filepath.Join(home, "gone.oga")}) {
		t.Errorf("MissingOverrides = %v", got)
	}
	if _, _, err := r.File(sound.DefaultSettings(), "power-plug"); !errors.Is(err, sound.ErrDisabled) {
		t.Errorf("disabled by the theme: err = %v", err)
	}
	if _, _, err := r.File(sound.DefaultSettings(), "desktop-login"); !errors.Is(err, sound.ErrNotFound) {
		t.Errorf("not in any theme: err = %v", err)
	}
	// Without a home, ~/ cannot be expanded and is skipped.
	noHome := sound.Resolver{Finder: r.Finder}
	if path, source, _ := noHome.File(settings("~/sounds/usb.oga", ""), "device-added"); path != themed || source != "theme" {
		t.Errorf("without a home: %s, %q", path, source)
	}
}

// The base directory specification says a relative data directory is not
// valid: an empty entry of XDG_DATA_DIRS must not turn into a lookup under
// the working directory, nor a file name that a player reads as an option.
func TestFinderIgnoresRelativeDataDirs(t *testing.T) {
	root := tree(t, map[string]string{
		"sounds/kaiki-shrine/stereo/message.wav":       "",
		"-data/sounds/kaiki-shrine/stereo/message.wav": "",
	})
	t.Chdir(root)
	f := sound.Finder{DataDirs: []string{"", ".", "-data"}}
	if path, err := f.Find("kaiki-shrine", "message"); !errors.Is(err, sound.ErrNotFound) {
		t.Errorf("Find = %q, %v; want ErrNotFound", path, err)
	}
	if f.HasTheme("kaiki-shrine") {
		t.Error("HasTheme found a theme under a relative data directory")
	}
}

func TestResolverNamed(t *testing.T) {
	root := tree(t, map[string]string{
		"data/sounds/kaiki-shrine/stereo/message.wav": "",
		"data/sounds/freedesktop/stereo/bell.oga":     "",
		"abs/ding.wav": "",
	})
	r := sound.Resolver{Finder: sound.Finder{DataDirs: []string{filepath.Join(root, "data")}}}
	s := sound.DefaultSettings()
	abs := filepath.Join(root, "abs/ding.wav")
	tests := []struct {
		name, sound, want string
	}{
		{"a name through the active theme", "message-new-instant", filepath.Join(root, "data/sounds/kaiki-shrine/stereo/message.wav")},
		{"a name only freedesktop has", "bell", filepath.Join(root, "data/sounds/freedesktop/stereo/bell.oga")},
		{"an absolute path", abs, abs},
		{"a missing path", filepath.Join(root, "abs/gone.wav"), ""},
		{"a name with a separator", "../abs/ding", ""},
		{"an unknown name", "nope", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Named(s, tt.sound)
			if got != tt.want || (err == nil) != (tt.want != "") {
				t.Errorf("Named = %s, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestDescribe(t *testing.T) {
	root := tree(t, map[string]string{
		"data/sounds/kaiki-shrine/stereo/device-added.wav":    "",
		"data/sounds/kaiki-shrine/stereo/power-plug.disabled": "",
	})
	r := sound.Resolver{Finder: sound.Finder{DataDirs: []string{filepath.Join(root, "data")}}}
	s := sound.DefaultSettings()
	s.Config.Volume = 35
	s.Config.Events = map[string]sound.EventConfig{"device-added": {Enabled: ptr(false)}, "desktop-logout": {Enabled: ptr(true)}}
	st := r.Describe(s)
	if !st.Enabled || st.Theme != "kaiki-shrine" || st.Volume != 35 || len(st.Events) != 20 {
		t.Fatalf("status = %+v", st)
	}
	byID := map[string]sound.EventStatus{}
	for _, e := range st.Events {
		byID[e.ID] = e
	}
	if e := byID["device-added"]; e.Enabled || !e.Default || e.Source != "theme" || e.File != filepath.Join(root, "data/sounds/kaiki-shrine/stereo/device-added.wav") {
		t.Errorf("device-added = %+v", e)
	}
	if e := byID["desktop-logout"]; !e.Enabled || e.Default || e.File != "" || e.Source != "" {
		t.Errorf("desktop-logout = %+v", e)
	}
	if e := byID["power-plug"]; !e.DisabledByTheme || e.File != "" {
		t.Errorf("power-plug = %+v", e)
	}
}

func TestDescribeNamesTheLayerOfEachSetting(t *testing.T) {
	root := tree(t, map[string]string{
		"data/sounds/kaiki-shrine/stereo/device-added.wav": "",
		"mine/plug.wav":  "",
		"mine/login.wav": "",
	})
	r := sound.Resolver{Finder: sound.Finder{DataDirs: []string{filepath.Join(root, "data")}}}
	s := sound.DefaultSettings()
	s.ConfigFile, s.LocalFile = "/c/sounds.json", "/c/local.json"
	s.Config.Volume = 35
	s.Config.Events = map[string]sound.EventConfig{
		"device-added": {Enabled: ptr(false)},
		"power-plug":   {File: filepath.Join(root, "mine/plug.wav")},
	}
	s.Local = sound.Local{"desktop-login": filepath.Join(root, "mine/login.wav")}

	got := r.Describe(s).Sources
	def := origin.Source{Layer: origin.Default}
	user := origin.Source{Layer: origin.User, File: "/c/sounds.json"}
	want := map[string]origin.Source{
		"enabled":                     def,
		"theme":                       def,
		"volume":                      user,
		"events.device-added.enabled": user,
		"events.device-added.file":    def,
		"events.power-plug.enabled":   def,
		"events.power-plug.file":      user,
		"events.desktop-login.file":   {Layer: origin.Local, File: "/c/local.json"},
	}
	for key, src := range want {
		if got[key] != src {
			t.Errorf("sources[%q] = %+v, want %+v", key, got[key], src)
		}
	}
	// Three settings and two fields for each of the 20 events.
	if len(got) != 43 {
		t.Errorf("sources list %d fields, want 43", len(got))
	}
}
