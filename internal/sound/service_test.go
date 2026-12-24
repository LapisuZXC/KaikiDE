package sound_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

type played struct {
	file   string
	volume int
}

// fakePlayer records what was played. With hold set, a sound keeps
// "playing" until release is closed.
type fakePlayer struct {
	mu      sync.Mutex
	calls   []played
	err     error
	hold    bool
	started chan struct{}
	release chan struct{}
}

func newFakePlayer() *fakePlayer {
	return &fakePlayer{started: make(chan struct{}, 16), release: make(chan struct{})}
}

func (p *fakePlayer) Play(_ context.Context, file string, volume int) error {
	p.mu.Lock()
	p.calls = append(p.calls, played{file, volume})
	hold, err := p.hold, p.err
	p.mu.Unlock()
	p.started <- struct{}{}
	if hold {
		<-p.release
	}
	return err
}

func (p *fakePlayer) played() []played {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]played(nil), p.calls...)
}

type fixture struct {
	svc    *sound.Service
	player *fakePlayer
	root   string
	now    time.Time
	dnd    bool
	log    bytes.Buffer
}

func (f *fixture) theme(name string) string {
	return filepath.Join(f.root, "data/sounds/kaiki-shrine/stereo", name+".wav")
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{player: newFakePlayer(), now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	f.root = tree(t, map[string]string{
		"data/sounds/kaiki-shrine/stereo/message.wav":             "",
		"data/sounds/kaiki-shrine/stereo/message-new-instant.wav": "",
		"data/sounds/kaiki-shrine/stereo/dialog-warning.wav":      "",
		"data/sounds/kaiki-shrine/stereo/audio-volume-change.wav": "",
		"data/sounds/kaiki-shrine/stereo/battery-low.wav":         "",
		"data/sounds/kaiki-shrine/stereo/desktop-logout.wav":      "",
		"data/sounds/kaiki-shrine/stereo/device-added.wav":        "",
		"data/sounds/kaiki-shrine/stereo/device-removed.wav":      "",
		"data/sounds/kaiki-shrine/stereo/power-plug.wav":          "",
		"data/sounds/kaiki-shrine/stereo/power-unplug.wav":        "",
		"data/sounds/kaiki-shrine/stereo/screen-capture.disabled": "",
		"data/sounds/freedesktop/stereo/bell.oga":                 "",
	})
	f.svc = sound.NewService(sound.Deps{
		Player:   f.player,
		Resolver: sound.Resolver{Finder: sound.Finder{DataDirs: []string{filepath.Join(f.root, "data")}}, Home: f.root},
		DND:      func() bool { return f.dnd },
		Now:      func() time.Time { return f.now },
		Log:      &f.log,
	})
	return f
}

func TestPlayAnEvent(t *testing.T) {
	f := newFixture(t)
	if out := f.svc.Play("message-new-instant"); out != sound.Played {
		t.Fatalf("outcome = %q, want played", out)
	}
	f.svc.Wait()
	if want := []played{{f.theme("message-new-instant"), 60}}; !reflect.DeepEqual(f.player.played(), want) {
		t.Errorf("played %v, want %v", f.player.played(), want)
	}
}

func TestPlayRespectsTheSwitches(t *testing.T) {
	tests := []struct {
		name   string
		change *sound.Change
		event  string
		want   sound.Outcome
	}{
		{"an event that is off by default", nil, "desktop-logout", sound.Disabled},
		{"switched on", &sound.Change{Event: "desktop-logout", EventEnabled: ptr(true)}, "desktop-logout", sound.Played},
		{"switched off", &sound.Change{Event: "device-added", EventEnabled: ptr(false)}, "device-added", sound.Disabled},
		{"the master switch", &sound.Change{Enabled: ptr(false)}, "device-added", sound.Off},
		{"disabled by the theme", nil, "screen-capture", sound.Disabled},
		{"no theme has it", nil, "desktop-login", sound.NoFile},
		{"not an event", nil, "bell", sound.UnknownEvent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.change != nil {
				s := sound.DefaultSettings()
				s.Config = s.Config.Apply(*tt.change)
				f.svc.SetSettings(s)
			}
			if got := f.svc.Play(tt.event); got != tt.want {
				t.Errorf("outcome = %q, want %q", got, tt.want)
			}
			f.svc.Wait()
			if n := len(f.player.played()); (n == 1) != (tt.want == sound.Played) {
				t.Errorf("%d sounds played for outcome %q", n, tt.want)
			}
		})
	}
}

func TestDoNotDisturbSilencesAllButTheAlarms(t *testing.T) {
	f := newFixture(t)
	f.dnd = true
	for event, want := range map[string]sound.Outcome{
		"message-new-instant": sound.Quiet,
		"audio-volume-change": sound.Quiet,
		"dialog-warning":      sound.Played,
		"battery-low":         sound.Played,
	} {
		if got := f.svc.Play(event); got != want {
			t.Errorf("%s during Do Not Disturb = %q, want %q", event, got, want)
		}
	}
	f.svc.Wait()
	if n := len(f.player.played()); n != 2 {
		t.Errorf("%d sounds played, want the two alarms", n)
	}
}

func TestOneEventSoundsAtMostEvery80ms(t *testing.T) {
	f := newFixture(t)
	step := func(d time.Duration, event string) sound.Outcome {
		f.now = f.now.Add(d)
		out := f.svc.Play(event)
		f.svc.Wait()
		return out
	}
	got := []sound.Outcome{
		step(0, "audio-volume-change"),
		step(79*time.Millisecond, "audio-volume-change"),
		// Another event has its own clock.
		step(0, "message-new-instant"),
		// 80 ms after the last one that sounded, not after the dropped one.
		step(time.Millisecond, "audio-volume-change"),
	}
	want := []sound.Outcome{sound.Played, sound.RateLimited, sound.Played, sound.Played}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outcomes = %v, want %v", got, want)
	}
}

func TestAtMostFourPlayersAndTheRestAreDropped(t *testing.T) {
	f := newFixture(t)
	f.player.hold = true
	events := []string{"message-new-instant", "dialog-warning", "device-added", "device-removed", "power-plug"}
	var got []sound.Outcome
	for _, e := range events {
		got = append(got, f.svc.Play(e))
	}
	want := []sound.Outcome{sound.Played, sound.Played, sound.Played, sound.Played, sound.Busy}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outcomes = %v, want %v", got, want)
	}
	for range 4 {
		<-f.player.started
	}
	// A rule's sound counts against the same limit.
	if out := f.svc.PlayNamed("bell"); out != sound.Busy {
		t.Errorf("a fifth sound by name = %q, want busy", out)
	}
	close(f.player.release)
	f.svc.Wait()
	// Dropped, not queued: nothing more plays once the players are free.
	if n := len(f.player.played()); n != 4 {
		t.Errorf("%d sounds played, want 4", n)
	}
	f.now = f.now.Add(time.Second)
	if out := f.svc.Play("power-unplug"); out != sound.Played {
		t.Errorf("after the players ended: %q, want played", out)
	}
	f.svc.Wait()
}

func TestOverridesAndVolume(t *testing.T) {
	f := newFixture(t)
	local := filepath.Join(f.root, "data/sounds/freedesktop/stereo/bell.oga")
	s := sound.DefaultSettings()
	s.Config.Volume = 25
	s.Config.Events = map[string]sound.EventConfig{"power-plug": {File: "/gone/plug.wav"}}
	s.Local = sound.Local{"device-added": local}
	f.svc.SetSettings(s)
	for _, e := range []string{"device-added", "power-plug", "power-plug"} {
		f.now = f.now.Add(time.Second)
		f.svc.Play(e)
		f.svc.Wait()
	}
	want := []played{{local, 25}, {f.theme("power-plug"), 25}, {f.theme("power-plug"), 25}}
	if !reflect.DeepEqual(f.player.played(), want) {
		t.Errorf("played %v\nwant %v", f.player.played(), want)
	}
	// The missing override is reported once, not on every event.
	if n := strings.Count(f.log.String(), "/gone/plug.wav is missing"); n != 1 {
		t.Errorf("missing file logged %d times:\n%s", n, f.log.String())
	}
}

func TestPlayNamed(t *testing.T) {
	f := newFixture(t)
	// Do Not Disturb and the event switches belong to the caller here.
	f.dnd = true
	bell := filepath.Join(f.root, "data/sounds/freedesktop/stereo/bell.oga")
	got := []sound.Outcome{f.svc.PlayNamed("bell"), f.svc.PlayNamed(bell), f.svc.PlayNamed("nope"), f.svc.PlayNamed("screen-capture")}
	f.svc.Wait()
	want := []sound.Outcome{sound.Played, sound.Played, sound.NoFile, sound.Disabled}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outcomes = %v, want %v", got, want)
	}
	if want := []played{{bell, 60}, {bell, 60}}; !reflect.DeepEqual(f.player.played(), want) {
		t.Errorf("played %v", f.player.played())
	}
	off := sound.DefaultSettings()
	off.Config.Enabled = false
	f.svc.SetSettings(off)
	if out := f.svc.PlayNamed("bell"); out != sound.Off {
		t.Errorf("with sounds off: %q", out)
	}
}

func TestPlayInstead(t *testing.T) {
	f := newFixture(t)
	bell := filepath.Join(f.root, "data/sounds/freedesktop/stereo/bell.oga")
	const event = "message-new-instant"
	if out := f.svc.PlayInstead(event, bell); out != sound.Played {
		t.Errorf("a file: %q", out)
	}
	f.svc.Wait()
	if want := []played{{bell, 60}}; !reflect.DeepEqual(f.player.played(), want) {
		t.Errorf("played %v, want %v", f.player.played(), want)
	}
	// No such file: what the event alone would do.
	if out := f.svc.PlayInstead(event, "/nowhere/ping.wav"); out != sound.Played {
		t.Errorf("a missing file: %q", out)
	}
	f.svc.Wait()
	if got := f.player.played(); len(got) != 2 || got[1].file == bell {
		t.Errorf("after a missing file played %v, want the event's own sound", got)
	}
	f.dnd = true
	if out := f.svc.PlayInstead(event, bell); out != sound.Quiet {
		t.Errorf("during Do Not Disturb: %q", out)
	}
	f.dnd = false
	off := sound.DefaultSettings()
	off.Config = off.Config.Apply(sound.Change{Event: event, EventEnabled: ptr(false)})
	f.svc.SetSettings(off)
	if out := f.svc.PlayInstead(event, bell); out != sound.Disabled {
		t.Errorf("with the event off: %q", out)
	}
}

func TestAPlayerErrorIsLoggedOnce(t *testing.T) {
	f := newFixture(t)
	f.player.err = sound.ErrNoPlayer
	for range 3 {
		f.now = f.now.Add(time.Second)
		f.svc.Play("device-added")
		f.svc.Wait()
	}
	if n := strings.Count(f.log.String(), "neither pw-play nor paplay"); n != 1 {
		t.Errorf("player error logged %d times:\n%s", n, f.log.String())
	}
}

func TestStatusFollowsSettings(t *testing.T) {
	f := newFixture(t)
	s := sound.DefaultSettings()
	s.Config = s.Config.Apply(sound.Change{Volume: ptr(10), Theme: ptr("freedesktop")})
	f.svc.SetSettings(s)
	if st := f.svc.Status(); st.Volume != 10 || st.Theme != "freedesktop" || len(st.Events) != 20 {
		t.Errorf("status = %+v", st)
	}
}

func TestPlayerCommand(t *testing.T) {
	has := func(names ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, n := range names {
				if n == name {
					return "/usr/bin/" + name, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	tests := []struct {
		name   string
		look   func(string) (string, error)
		volume int
		want   []string
	}{
		{"pw-play first", has("pw-play", "paplay"), 60, []string{"/usr/bin/pw-play", "--volume=0.60", "--media-role=Notification", "--", "/s.wav"}},
		{"paplay as the fallback", has("paplay"), 50, []string{"/usr/bin/paplay", "--volume=32768", "--property=media.role=event", "--", "/s.wav"}},
		{"full volume", has("pw-play"), 100, []string{"/usr/bin/pw-play", "--volume=1.00", "--media-role=Notification", "--", "/s.wav"}},
		{"volume is clamped", has("paplay"), 250, []string{"/usr/bin/paplay", "--volume=65536", "--property=media.role=event", "--", "/s.wav"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sound.PlayerCommand(tt.look, "/s.wav", tt.volume)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, %v\nwant %v", got, err, tt.want)
			}
		})
	}
	if _, err := sound.PlayerCommand(has(), "/s.wav", 60); !errors.Is(err, sound.ErrNoPlayer) {
		t.Errorf("no player: err = %v", err)
	}
}
