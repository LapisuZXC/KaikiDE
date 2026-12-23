package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

func subscribeSound(t *testing.T, env soundEnv) *ipc.Subscription {
	t.Helper()
	listener, err := ipc.Dial(context.Background(), env.sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	sub, err := listener.Subscribe(context.Background(), []protocol.Topic{protocol.TopicSound})
	if err != nil {
		t.Fatalf("subscribe sound: %v", err)
	}
	return sub
}

func nextSoundStatus(t *testing.T, sub *ipc.Subscription) sound.Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ev, err := sub.Next(ctx)
	var st sound.Status
	if err != nil || ev.Type != "updated" || json.Unmarshal(ev.Data, &st) != nil {
		t.Fatalf("event = (%+v, %v), want sound/updated with the status", ev, err)
	}
	return st
}

// What the settings hub's Sounds section draws from: the themes to pick
// from, what a reset goes back to, and the override files it shows read-only.
func TestDaemonSoundStatusCarriesWhatTheHubShows(t *testing.T) {
	env := setupSoundEnv(t)
	mine := filepath.Join(env.tmp, "mine.oga")
	writeTestFile(t, mine, "oga")
	writeTestFile(t, filepath.Join(env.tmp, "data", "sounds", "ocean", "index.theme"), "[Sound Theme]\n")
	if err := os.MkdirAll(filepath.Dir(env.localPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, env.localPath(), `{"sounds": {"events": {"device-added": {"file": "`+mine+`"}}}}`)
	c := startSoundDaemon(t, env)

	var st sound.Status
	mustCall(t, c, protocol.MethodSoundStatus, nil, &st)
	if want := []string{"kaiki-shrine", "ocean"}; !reflect.DeepEqual(st.Themes, want) {
		t.Errorf("themes = %v, want %v", st.Themes, want)
	}
	if st.Defaults != (sound.Defaults{Enabled: true, Theme: "kaiki-shrine", Volume: 60}) || st.Problem != "" {
		t.Errorf("defaults = %+v, problem = %q", st.Defaults, st.Problem)
	}
	if e := st.Events[7]; e.ID != "device-added" || e.LocalFile != mine || e.Source != "local" {
		t.Errorf("device-added = %+v, want the machine-local file", e)
	}
}

// The hub writes one field per call, and other clients hear of it.
func TestDaemonSoundSetAnnouncesTheNewStatus(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)
	sub := subscribeSound(t, env)

	var st sound.Status
	mustCall(t, c, protocol.MethodSoundSet, map[string]any{"volume": 40}, &st)
	if got := nextSoundStatus(t, sub); got.Volume != 40 {
		t.Errorf("announced volume = %d, want 40", got.Volume)
	}
	mustCall(t, c, protocol.MethodSoundSet, map[string]any{"event": "desktop-logout", "event_enabled": true}, &st)
	if got := nextSoundStatus(t, sub); !got.Events[19].Enabled || got.Volume != 40 {
		t.Errorf("announced status = volume %d, logout %+v", got.Volume, got.Events[19])
	}
	// The row's reset: back to the event's default, which leaves the file without it.
	mustCall(t, c, protocol.MethodSoundSet, map[string]any{"event": "desktop-logout", "event_enabled": false}, &st)
	if got := readAppTestFile(t, env.configPath()); strings.Contains(got, "desktop-logout") || !strings.Contains(got, `"volume": 40`) {
		t.Errorf("sounds.json after the reset:\n%s", got)
	}
}

// An edit by hand reaches an open hub too.
func TestDaemonAnnouncesAHandEditOfSoundsJSON(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)
	sub := subscribeSound(t, env)
	if err := os.MkdirAll(filepath.Dir(env.configPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	// kaikid's watch may not be in place yet, and a write before it is not
	// seen: write again when nothing is announced. Each try waits longer
	// than the watch's debounce.
	for try := 0; ; try++ {
		writeTestFile(t, env.configPath(), `{"volume": 15}`+strings.Repeat("\n", try))
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		ev, err := sub.Next(ctx)
		cancel()
		var st sound.Status
		if err == nil && ev.Type == "updated" && json.Unmarshal(ev.Data, &st) == nil && st.Volume == 15 {
			break
		}
		if try == 4 {
			t.Fatalf("no sound/updated event carried the volume written by hand (last: %+v, %v)", ev, err)
		}
	}
	var st sound.Status
	mustCall(t, c, protocol.MethodSoundStatus, nil, &st)
	if st.Volume != 15 {
		t.Errorf("status volume = %d, want 15", st.Volume)
	}
}

// A broken sounds.json is a state the hub must show, not a silent fallback.
func TestSoundStatusNamesABrokenSettingsFile(t *testing.T) {
	env := setupSoundEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.configPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, env.configPath(), `{"volume": `)
	c := startSoundDaemon(t, env)

	var st sound.Status
	mustCall(t, c, protocol.MethodSoundStatus, nil, &st)
	if !strings.Contains(st.Problem, "sounds.json") || st.Volume != 60 {
		t.Errorf("status = problem %q, volume %d; want the file named and the defaults", st.Problem, st.Volume)
	}
	err := c.Call(context.Background(), protocol.MethodSoundSet, map[string]any{"volume": 40}, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeValidationFailed {
		t.Errorf("sound.set on a broken file: err = %v, want validation_failed", err)
	}
	if got := readAppTestFile(t, env.configPath()); got != `{"volume": ` {
		t.Errorf("the broken sounds.json was rewritten: %q", got)
	}

	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "--json", "status"); code != 0 {
		t.Fatalf("json status: code=%d err=%q", code, stderr.String())
	}
	var cli sound.Status
	if err := json.Unmarshal(stdout.Bytes(), &cli); err != nil || !strings.Contains(cli.Problem, "sounds.json") {
		t.Errorf("kaiki sound --json status = (%q, %v), want the problem in it", cli.Problem, err)
	}
}

func TestSoundSetThatChangesNothingWritesNothing(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)

	for _, same := range []map[string]any{
		{"volume": 60},
		{"enabled": true},
		{"theme": "kaiki-shrine"},
		{"event": "device-added", "event_enabled": true},
	} {
		mustCall(t, c, protocol.MethodSoundSet, same, nil)
	}
	if _, err := os.Stat(env.configPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("setting the values in effect created sounds.json (err=%v)", err)
	}

	// A file the user formatted is not reformatted either.
	mine := "{\n\t\"volume\": 30\n}\n"
	if err := os.MkdirAll(filepath.Dir(env.configPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, env.configPath(), mine)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "volume", "30"); code != 0 {
		t.Fatalf("sound volume: code=%d err=%q", code, stderr.String())
	}
	if got := readAppTestFile(t, env.configPath()); got != mine {
		t.Errorf("sounds.json was rewritten for the value it already had:\n%q", got)
	}
}

// The preview key plays an event that is switched off, with sounds off and
// during Do Not Disturb: hearing it is how one decides.
func TestDaemonSoundPreviewPlaysThroughTheSwitches(t *testing.T) {
	env := setupSoundEnv(t)
	writeTestFile(t, filepath.Join(env.stereo, "desktop-logout.wav"), "wav")
	c := startSoundDaemon(t, env)
	mustCall(t, c, protocol.MethodSoundSet, map[string]any{"enabled": false}, nil)
	mustCall(t, c, protocol.MethodNotifyDND, map[string]string{"mode": "on"}, nil)

	if got := playOutcome(t, c, map[string]any{"event": "desktop-logout"}); got != "off" {
		t.Errorf("a plain play with sounds off: %q, want off", got)
	}
	if got := playOutcome(t, c, map[string]any{"event": "desktop-logout", "preview": true}); got != "played" {
		t.Fatalf("preview: %q, want played", got)
	}
	env.waitForPlay(t, "pw-play --volume=0.60 --media-role=Notification -- "+filepath.Join(env.stereo, "desktop-logout.wav"))

	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "play", "--preview", "message-new-instant"); code != 0 || stdout.String() != "message-new-instant: played\n" {
		t.Fatalf("kaiki sound play --preview: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	env.waitForPlay(t, filepath.Join(env.stereo, "message-new-instant.wav"))
	if got := playOutcome(t, c, map[string]any{"event": "battery-low", "preview": true}); got != "no-file" {
		t.Errorf("preview of an event the theme lacks: %q, want no-file", got)
	}
	if code := runCLI(t, &stdout, &stderr, "sound", "play", "--bogus", "message"); code != 2 {
		t.Errorf("kaiki sound play --bogus: code=%d, want 2", code)
	}
}

// A preview is not the event: it must not use up the once-per-login mark, or
// previewing the login sound would silence the next real one.
func TestDaemonSoundPreviewLeavesTheOnceMark(t *testing.T) {
	env := setupSoundEnv(t)
	writeTestFile(t, filepath.Join(env.stereo, "desktop-login.wav"), "wav")
	c := startSoundDaemon(t, env)

	if got := playOutcome(t, c, map[string]any{"event": "desktop-login", "preview": true, "once": true}); got != "played" {
		t.Fatalf("preview with once: %q, want played", got)
	}
	env.waitForPlay(t, filepath.Join(env.stereo, "desktop-login.wav"))
	if got := playOutcome(t, c, map[string]any{"event": "desktop-login", "once": true}); got == "already-played" {
		t.Errorf("the login sound after a preview: %q, the preview took the once mark", got)
	}
}
