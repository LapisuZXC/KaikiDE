package sound_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

func ptr[T any](v T) *T { return &v }

func TestEventsDefaults(t *testing.T) {
	on := map[string]bool{}
	breaks := []string{}
	for _, e := range sound.Events() {
		on[e.ID] = e.Default
		if e.BreaksDND {
			breaks = append(breaks, e.ID)
		}
	}
	want := map[string]bool{
		"message": false, "message-new-instant": true, "dialog-warning": true,
		"kaiki-notification-dismiss": false, "dialog-error": true,
		"audio-volume-change": true, "kaiki-brightness-change": false,
		"device-added": true, "device-removed": true, "power-plug": true, "power-unplug": true,
		"battery-caution": true, "battery-low": true, "screen-capture": true,
		"kaiki-theme-switch": true, "window-slide-in": false, "window-slide-out": false,
		"alarm-clock-elapsed": true, "desktop-login": true, "desktop-logout": false,
	}
	if !reflect.DeepEqual(on, want) {
		t.Errorf("defaults = %v\nwant %v", on, want)
	}
	if !reflect.DeepEqual(breaks, []string{"dialog-warning", "battery-low"}) {
		t.Errorf("events that break Do Not Disturb = %v", breaks)
	}
}

func TestParseConfig(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want sound.Config
	}{
		{"no file is the defaults", "", sound.Config{Theme: "kaiki-shrine", Volume: 60, Enabled: true}},
		{"absent keys keep their defaults", `{"volume": 30}`, sound.Config{Theme: "kaiki-shrine", Volume: 30, Enabled: true}},
		{"zero values are kept", `{"volume": 0, "enabled": false, "theme": "ocean"}`, sound.Config{Theme: "ocean", Volume: 0, Enabled: false}},
		{
			"events, including one from a newer version",
			`{"events": {"device-added": {"enabled": false, "file": "~/plug.oga"}, "future-event": {"enabled": true}}}`,
			sound.Config{Theme: "kaiki-shrine", Volume: 60, Enabled: true, Events: map[string]sound.EventConfig{
				"device-added": {Enabled: ptr(false), File: "~/plug.oga"},
				"future-event": {Enabled: ptr(true)},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sound.ParseConfig([]byte(tt.raw))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestParseConfigRejectsBadValues(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want error
	}{
		{"volume over 100", `{"volume": 101}`, sound.ErrBadVolume},
		{"negative volume", `{"volume": -1}`, sound.ErrBadVolume},
		{"theme that walks out of the sounds dir", `{"theme": "../../etc"}`, sound.ErrBadTheme},
		{"empty theme", `{"theme": ""}`, sound.ErrBadTheme},
		{"relative file", `{"events": {"device-added": {"file": "plug.oga"}}}`, sound.ErrBadFile},
		{"file that is not audio", `{"events": {"device-added": {"file": "/etc/passwd"}}}`, sound.ErrBadFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sound.ParseConfig([]byte(tt.raw))
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			// The bad value is not in force.
			if !reflect.DeepEqual(got, sound.DefaultConfig()) {
				t.Errorf("config = %+v, want the defaults", got)
			}
		})
	}
	if got, err := sound.ParseConfig([]byte(`{`)); err == nil || !reflect.DeepEqual(got, sound.DefaultConfig()) {
		t.Errorf("broken JSON = %+v, %v; want the defaults and an error", got, err)
	}
}

// One bad value must not undo the rest of the file: a user who switched
// sounds off does not get them back because of a typo in a path.
func TestParseConfigKeepsTheValidValuesBesideABadOne(t *testing.T) {
	got, err := sound.ParseConfig([]byte(`{"enabled": false, "volume": 300, "theme": "ocean", "events": {
		"message": {"enabled": true, "file": "rel.wav"},
		"device-added": {"file": "/usb.oga"}}}`))
	if !errors.Is(err, sound.ErrBadVolume) || !errors.Is(err, sound.ErrBadFile) {
		t.Errorf("err = %v, want both bad values named", err)
	}
	want := sound.Config{Theme: "ocean", Volume: 60, Enabled: false, Events: map[string]sound.EventConfig{
		"message":      {Enabled: ptr(true)},
		"device-added": {File: "/usb.oga"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("config = %+v\nwant %+v", got, want)
	}
}

func TestChangeCheck(t *testing.T) {
	tests := []struct {
		name string
		ch   sound.Change
		want error
	}{
		{"master switch", sound.Change{Enabled: ptr(false)}, nil},
		{"volume", sound.Change{Volume: ptr(100)}, nil},
		{"theme", sound.Change{Theme: ptr("freedesktop")}, nil},
		{"event on", sound.Change{Event: "desktop-logout", EventEnabled: ptr(true)}, nil},
		{"event file", sound.Change{Event: "device-added", EventFile: ptr("/a/b.wav")}, nil},
		{"event file under home, machine-local", sound.Change{Event: "device-added", EventFile: ptr("~/b.FLAC"), Local: true}, nil},
		{"clearing a file", sound.Change{Event: "device-added", EventFile: ptr("")}, nil},
		{"nothing", sound.Change{}, sound.ErrBadChange},
		{"event without a new state", sound.Change{Event: "device-added"}, sound.ErrBadChange},
		{"state without an event", sound.Change{EventEnabled: ptr(true)}, sound.ErrBadChange},
		{"local without a file", sound.Change{Event: "device-added", EventEnabled: ptr(true), Local: true}, sound.ErrBadChange},
		{"unknown event", sound.Change{Event: "coffee-ready", EventEnabled: ptr(true)}, sound.ErrUnknownEvent},
		{"volume out of range", sound.Change{Volume: ptr(150)}, sound.ErrBadVolume},
		{"bad theme", sound.Change{Theme: ptr("a/b")}, sound.ErrBadTheme},
		{"relative file", sound.Change{Event: "device-added", EventFile: ptr("b.wav")}, sound.ErrBadFile},
		{"wrong extension", sound.Change{Event: "device-added", EventFile: ptr("/a/b.mp3")}, sound.ErrBadFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.ch.Check(); !errors.Is(err, tt.want) {
				t.Errorf("Check = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestConfigApply(t *testing.T) {
	base := sound.DefaultConfig()
	t.Run("top-level fields", func(t *testing.T) {
		got := base.Apply(sound.Change{Enabled: ptr(false), Volume: ptr(20), Theme: ptr("ocean")})
		if want := (sound.Config{Theme: "ocean", Volume: 20, Enabled: false}); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
	t.Run("an event off its default is recorded", func(t *testing.T) {
		got := base.Apply(sound.Change{Event: "desktop-logout", EventEnabled: ptr(true)})
		if e := got.Events["desktop-logout"]; e.Enabled == nil || !*e.Enabled {
			t.Errorf("events = %+v", got.Events)
		}
		if len(base.Events) != 0 {
			t.Error("Apply must not change the receiver's map")
		}
	})
	t.Run("an event back at its default is dropped", func(t *testing.T) {
		off := base.Apply(sound.Change{Event: "device-added", EventEnabled: ptr(false)})
		on := off.Apply(sound.Change{Event: "device-added", EventEnabled: ptr(true)})
		if len(on.Events) != 0 {
			t.Errorf("events = %+v, want none", on.Events)
		}
		if _, ok := off.Events["device-added"]; !ok {
			t.Error("Apply must not change the receiver's map")
		}
	})
	t.Run("a file is set and cleared, keeping the switch", func(t *testing.T) {
		c := base.Apply(sound.Change{Event: "device-added", EventEnabled: ptr(false)})
		c = c.Apply(sound.Change{Event: "device-added", EventFile: ptr("/a/plug.oga")})
		if e := c.Events["device-added"]; e.File != "/a/plug.oga" || e.Enabled == nil {
			t.Errorf("event = %+v", e)
		}
		c = c.Apply(sound.Change{Event: "device-added", EventFile: ptr("")})
		if e := c.Events["device-added"]; e.File != "" || e.Enabled == nil {
			t.Errorf("event = %+v", e)
		}
	})
	t.Run("a machine-local file stays out of the config", func(t *testing.T) {
		got := base.Apply(sound.Change{Event: "device-added", EventFile: ptr("/a/plug.oga"), Local: true})
		if len(got.Events) != 0 {
			t.Errorf("events = %+v, want none", got.Events)
		}
	})
}

func TestParseLocal(t *testing.T) {
	local, err := sound.ParseLocal([]byte(`{"monitors": ["x"], "sounds": {"events": {"device-added": {"file": "~/usb.oga"}, "message": {}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := (sound.Local{"device-added": "~/usb.oga"}); !reflect.DeepEqual(local, want) {
		t.Errorf("local = %v, want %v", local, want)
	}
	if local, err := sound.ParseLocal(nil); err != nil || len(local) != 0 {
		t.Errorf("no file = %v, %v", local, err)
	}
	// A bad entry is reported and skipped; the others stay.
	local, err = sound.ParseLocal([]byte(`{"sounds": {"events": {"device-added": {"file": "usb.txt"}, "message": {"file": "/m.wav"}}}}`))
	if !errors.Is(err, sound.ErrBadFile) {
		t.Errorf("err = %v, want ErrBadFile", err)
	}
	if want := (sound.Local{"message": "/m.wav"}); !reflect.DeepEqual(local, want) {
		t.Errorf("local = %v, want %v", local, want)
	}
}

func TestEditLocalKeepsEverythingElse(t *testing.T) {
	const before = `{"monitors": ["x"], "sounds": {"later": 1, "events": {"message": {"file": "/m.wav", "note": "mine"}}}}`
	out, err := sound.EditLocal([]byte(before), "device-added", "~/usb.oga")
	if err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"monitors": []any{"x"},
		"sounds": map[string]any{"later": 1.0, "events": map[string]any{
			"message":      map[string]any{"file": "/m.wav", "note": "mine"},
			"device-added": map[string]any{"file": "~/usb.oga"},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestEditLocalClearingLeavesNoTrace(t *testing.T) {
	out, err := sound.EditLocal(nil, "device-added", "/usb.oga")
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"sounds\": {\n    \"events\": {\n      \"device-added\": {\n        \"file\": \"/usb.oga\"\n      }\n    }\n  }\n}\n"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
	out, err = sound.EditLocal(out, "device-added", "")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "{}\n" {
		t.Errorf("after clearing: %q, want an empty object", out)
	}
	if _, err := sound.EditLocal([]byte(`{"sounds": []}`), "device-added", "/usb.oga"); err == nil {
		t.Error("a sounds key of another shape must be an error, not overwritten")
	}
}
