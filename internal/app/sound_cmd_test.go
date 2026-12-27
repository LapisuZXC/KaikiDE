package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// soundEnv is an isolated home with a small kaiki-shrine theme in its data
// directory and a pw-play that logs its arguments instead of playing.
type soundEnv struct {
	tmp, sock, stereo, playLog string
}

func setupSoundEnv(t *testing.T) soundEnv {
	t.Helper()
	sock := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sock))
	env := soundEnv{tmp: tmp, sock: sock, playLog: filepath.Join(tmp, "play.log")}
	env.stereo = filepath.Join(tmp, "data", "sounds", "kaiki-shrine", "stereo")
	bin := filepath.Join(tmp, "bin")
	for _, dir := range []string{env.stereo, bin, filepath.Join(tmp, "data", "sounds", "ocean")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"message-new-instant", "dialog-warning", "screen-capture", "desktop-login", "device-added", "kaiki-theme-switch", "audio-volume-change"} {
		writeTestFile(t, filepath.Join(env.stereo, name+".wav"), "wav")
	}
	fakeBin(t, bin, "pw-play", env.playLog, "")
	t.Setenv("PATH", bin)
	return env
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e soundEnv) configPath() string { return filepath.Join(e.tmp, "config", "kaiki", "sounds.json") }
func (e soundEnv) localPath() string  { return filepath.Join(e.tmp, "config", "kaiki", "local.json") }

// waitForPlay polls the fake player's log, which another process writes.
func (e soundEnv) waitForPlay(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw, _ := os.ReadFile(filepath.Clean(e.playLog))
		if strings.Contains(string(raw), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("play log = %q, want %q", raw, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (e soundEnv) plays(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(e.playLog))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(raw)), "\n", " "))
}

func TestRunCLISoundStatus(t *testing.T) {
	env := setupSoundEnv(t)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "status"); code != 0 {
		t.Fatalf("status: code=%d err=%q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"sounds on · theme kaiki-shrine · volume 60\n",
		"  on   message-new-instant         " + filepath.Join(env.stereo, "message-new-instant.wav") + "\n",
		"  on   battery-low                 (no sound in the theme)\n",
		"  off  desktop-logout              (no sound in the theme)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "\n"); n != 21 {
		t.Errorf("status has %d lines, want a header and 20 events:\n%s", n, out)
	}

	if code := runCLI(t, &stdout, &stderr, "sound", "--json", "status"); code != 0 {
		t.Fatalf("json status: code=%d err=%q", code, stderr.String())
	}
	var st sound.Status
	if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
		t.Fatalf("status JSON: %v\n%s", err, stdout.String())
	}
	if !st.Enabled || st.Theme != "kaiki-shrine" || st.Volume != 60 || len(st.Events) != 20 || st.Events[1].ID != "message-new-instant" || st.Events[1].Source != "theme" {
		t.Errorf("status = %+v", st)
	}
}

func TestRunCLISoundSettings(t *testing.T) {
	env := setupSoundEnv(t)
	mine := filepath.Join(env.tmp, "usb.oga")
	writeTestFile(t, mine, "ogg")
	writeTestFile(t, filepath.Join(env.tmp, "home.wav"), "wav")
	var stdout, stderr bytes.Buffer

	if code := runCLI(t, &stdout, &stderr, "sound", "--dry-run", "volume", "30"); code != 0 || stdout.String() != "would set volume 30 in "+env.configPath()+"\n" {
		t.Fatalf("dry run: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(env.configPath()); err == nil {
		t.Fatal("dry run wrote sounds.json")
	}

	for _, step := range []struct {
		args []string
		want string
	}{
		{[]string{"sound", "volume", "30"}, "volume 30\n"},
		{[]string{"sound", "off"}, "sounds off\n"},
		{[]string{"sound", "on"}, "sounds on\n"},
		{[]string{"sound", "theme", "ocean"}, "theme ocean\n"},
		{[]string{"sound", "theme", "kaiki-shrine"}, "theme kaiki-shrine\n"},
		{[]string{"sound", "event", "desktop-logout", "on"}, "desktop-logout on\n"},
		{[]string{"sound", "event", "device-added", "off"}, "device-added off\n"},
		{[]string{"sound", "event", "device-added", "on"}, "device-added on\n"},
		{[]string{"sound", "event", "screen-capture", "file", mine}, "screen-capture file " + mine + "\n"},
		{[]string{"sound", "event", "dialog-warning", "file", "~/home.wav"}, "dialog-warning file ~/home.wav\n"},
		{[]string{"sound", "event", "dialog-warning", "file", "none"}, "dialog-warning file the theme's sound\n"},
	} {
		if code := runCLI(t, &stdout, &stderr, step.args...); code != 0 || stdout.String() != step.want {
			t.Fatalf("%v: code=%d out=%q err=%q", step.args, code, stdout.String(), stderr.String())
		}
	}
	want := "{\n  \"theme\": \"kaiki-shrine\",\n  \"volume\": 30,\n  \"enabled\": true,\n  \"events\": {\n    \"desktop-logout\": {\n      \"enabled\": true\n    },\n    \"screen-capture\": {\n      \"file\": \"" + mine + "\"\n    }\n  }\n}\n"
	if got := readAppTestFile(t, env.configPath()); got != want {
		t.Errorf("sounds.json = %s\nwant %s", got, want)
	}
	if _, err := os.Stat(env.localPath()); err == nil {
		t.Error("local.json was written without --local")
	}
}

func readAppTestFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// A machine-local sound goes to local.json, beside whatever else is there,
// and wins over sounds.json.
func TestRunCLISoundLocalFile(t *testing.T) {
	env := setupSoundEnv(t)
	mine := filepath.Join(env.tmp, "usb.oga")
	writeTestFile(t, mine, "ogg")
	if err := os.MkdirAll(filepath.Dir(env.localPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, env.localPath(), `{"monitors": ["eDP-1"]}`)
	var stdout, stderr bytes.Buffer

	if code := runCLI(t, &stdout, &stderr, "sound", "--dry-run", "event", "device-added", "file", mine, "--local"); code != 0 || stdout.String() != "would set device-added file "+mine+" in "+env.localPath()+"\n" {
		t.Fatalf("dry run: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	if got := readAppTestFile(t, env.localPath()); got != `{"monitors": ["eDP-1"]}` {
		t.Fatalf("dry run changed local.json: %s", got)
	}
	if code := runCLI(t, &stdout, &stderr, "sound", "event", "device-added", "file", mine, "--local"); code != 0 {
		t.Fatalf("set: code=%d err=%q", code, stderr.String())
	}
	want := "{\n  \"monitors\": [\n    \"eDP-1\"\n  ],\n  \"sounds\": {\n    \"events\": {\n      \"device-added\": {\n        \"file\": \"" + mine + "\"\n      }\n    }\n  }\n}\n"
	if got := readAppTestFile(t, env.localPath()); got != want {
		t.Errorf("local.json = %s\nwant %s", got, want)
	}
	if _, err := os.Stat(env.configPath()); err == nil {
		t.Error("--local wrote sounds.json")
	}
	if code := runCLI(t, &stdout, &stderr, "sound", "status"); code != 0 || !strings.Contains(stdout.String(), "device-added                "+mine+" (local)\n") {
		t.Errorf("status after --local: code=%d\n%s", code, stdout.String())
	}
	if code := runCLI(t, &stdout, &stderr, "sound", "event", "device-added", "file", "none", "--local"); code != 0 {
		t.Fatalf("clear: code=%d err=%q", code, stderr.String())
	}
	if got := readAppTestFile(t, env.localPath()); got != "{\n  \"monitors\": [\n    \"eDP-1\"\n  ]\n}\n" {
		t.Errorf("local.json after clearing = %s", got)
	}
}

func TestRunCLISoundRejectsBadInput(t *testing.T) {
	env := setupSoundEnv(t)
	var stdout, stderr bytes.Buffer
	for _, tt := range []struct {
		args []string
		code int
	}{
		{[]string{"sound"}, 0}, // help
		{[]string{"sound", "status", "extra"}, 2},
		{[]string{"sound", "dance"}, 2},
		{[]string{"sound", "volume", "loud"}, 2},
		{[]string{"sound", "volume", "101"}, 2},
		{[]string{"sound", "theme", "../etc"}, 2},
		{[]string{"sound", "theme", "not-installed"}, 2},
		{[]string{"sound", "event", "coffee-ready", "on"}, 2},
		{[]string{"sound", "event", "device-added", "maybe"}, 2},
		{[]string{"sound", "event", "device-added", "file"}, 2},
		{[]string{"sound", "event", "device-added", "file", "relative.oga"}, 2},
		{[]string{"sound", "event", "device-added", "file", "/etc/passwd"}, 2},
		{[]string{"sound", "event", "device-added", "on", "--local"}, 2},
		{[]string{"sound", "event", "device-added", "file", filepath.Join(env.tmp, "gone.oga")}, 2},
		{[]string{"sound", "play"}, 2},
		{[]string{"sound", "play", "coffee-ready"}, 2},
		// No kaikid: nothing can play.
		{[]string{"sound", "play", "screen-capture"}, 1},
	} {
		if code := runCLI(t, &stdout, &stderr, tt.args...); code != tt.code {
			t.Errorf("%v: code=%d, want %d (stderr %q)", tt.args, code, tt.code, stderr.String())
		}
	}
	if _, err := os.Stat(env.configPath()); err == nil {
		t.Error("a rejected command wrote sounds.json")
	}
	if code := runCLI(t, &stdout, &stderr, "sound", "--dry-run", "play", "screen-capture"); code != 0 || stdout.String() != "would call v1/sound.play {\"event\":\"screen-capture\"}\n" {
		t.Errorf("dry-run play: code=%d out=%q", code, stdout.String())
	}
}

// A broken sounds.json is never written over, and status still works.
func TestRunCLISoundKeepsABrokenFile(t *testing.T) {
	env := setupSoundEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.configPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, env.configPath(), `{"volume": `)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "volume", "10"); code != 1 {
		t.Errorf("set over a broken file: code=%d, want 1", code)
	}
	if got := readAppTestFile(t, env.configPath()); got != `{"volume": ` {
		t.Errorf("the broken file was replaced: %s", got)
	}
	if code := runCLI(t, &stdout, &stderr, "sound", "status"); code != 0 || !strings.Contains(stdout.String(), "volume 60") || !strings.Contains(stderr.String(), "sounds.json") {
		t.Errorf("status: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
}

// A file with one bad value keeps its other settings in force, and is not
// written over: the fault is the file's, not the command's (status 1).
func TestRunCLISoundKeepsAFileWithABadValue(t *testing.T) {
	env := setupSoundEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.configPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	const file = `{"enabled": false, "events": {"message": {"file": "rel.wav"}}}`
	writeTestFile(t, env.configPath(), file)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "status"); code != 0 || !strings.Contains(stdout.String(), "sounds off ") || !strings.Contains(stderr.String(), "rel.wav") {
		t.Errorf("status: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	if code := runCLI(t, &stdout, &stderr, "sound", "volume", "10"); code != 1 {
		t.Errorf("set over a file with a bad value: code=%d, want 1", code)
	}
	if got := readAppTestFile(t, env.configPath()); got != file {
		t.Errorf("the file was replaced: %s", got)
	}
}

// Only the file a command writes must be sound: a broken local.json, which
// holds other machine settings too, must not keep `kaiki sound off` from
// writing sounds.json.
func TestRunCLISoundABrokenFileBlocksOnlyItsOwnEdits(t *testing.T) {
	env := setupSoundEnv(t)
	if err := os.MkdirAll(filepath.Dir(env.localPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, env.localPath(), `{"sounds": `)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "off"); code != 0 {
		t.Fatalf("off beside a broken local.json: code=%d err=%q", code, stderr.String())
	}
	if got := readAppTestFile(t, env.configPath()); !strings.Contains(got, `"enabled": false`) {
		t.Errorf("sounds.json = %s", got)
	}
	file := filepath.Join(env.stereo, "device-added.wav")
	if code := runCLI(t, &stdout, &stderr, "sound", "event", "device-added", "file", file, "--local"); code != 1 {
		t.Errorf("--local over a broken local.json: code=%d, want 1", code)
	}
	if got := readAppTestFile(t, env.localPath()); got != `{"sounds": ` {
		t.Errorf("the broken file was replaced: %s", got)
	}
}

func startSoundDaemon(t *testing.T, env soundEnv) *ipc.Client {
	t.Helper()
	cancelD, doneD := startTestDaemon(t, env.sock)
	t.Cleanup(func() {
		cancelD()
		<-doneD
	})
	c, err := ipc.Dial(context.Background(), env.sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func playOutcome(t *testing.T, c *ipc.Client, params map[string]any) string {
	t.Helper()
	var res struct {
		Outcome string `json:"outcome"`
	}
	if err := c.Call(context.Background(), protocol.MethodSoundPlay, params, &res); err != nil {
		t.Fatalf("v1/sound.play %v: %v", params, err)
	}
	return res.Outcome
}

// kaikid waits for the players it started before it returns. A player that
// is still running would outlive the daemon: at logout the sound would be
// cut by whatever cleans up next, and in a test it writes its log into a
// directory that is already being removed.
func TestDaemonWaitsForItsPlayersBeforeItReturns(t *testing.T) {
	env := setupSoundEnv(t)
	gate := filepath.Join(env.tmp, "gate")
	if err := syscall.Mkfifo(gate, 0o600); err != nil {
		t.Fatal(err)
	}
	// This player does not end until the test writes to the fifo.
	script := "#!/bin/sh\nread -r _ <'" + gate + "'\necho \"pw-play $*\" >> '" + env.playLog + "'\n"
	if err := os.WriteFile(filepath.Join(env.tmp, "bin", "pw-play"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable.
		t.Fatal(err)
	}
	cancelD, doneD := startTestDaemon(t, env.sock)
	c, err := ipc.Dial(context.Background(), env.sock)
	if err != nil {
		t.Fatal(err)
	}
	outcome := playOutcome(t, c, map[string]any{"event": "screen-capture"})
	_ = c.Close()

	cancelD()
	returnedEarly := false
	select {
	case <-doneD:
		returnedEarly = true
	case <-time.After(300 * time.Millisecond):
		// Still waiting for the player, as it should.
	}
	// Opening the fifo waits for the player to read it, then lets it go.
	if err := os.WriteFile(gate, []byte("go\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if returnedEarly {
		t.Fatal("kaikid returned while its player was still running")
	}
	<-doneD
	if plays := env.plays(t); outcome != "played" || len(plays) == 0 || plays[0] != "pw-play" {
		t.Errorf("outcome = %q, play log after kaikid returned = %q; want the player's line", outcome, plays)
	}
}

func TestDaemonSoundPlay(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)

	if got := playOutcome(t, c, map[string]any{"event": "screen-capture"}); got != "played" {
		t.Fatalf("outcome = %q, want played", got)
	}
	env.waitForPlay(t, "pw-play --volume=0.60 --media-role=Notification -- "+filepath.Join(env.stereo, "screen-capture.wav"))

	// The command line goes through the same call.
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "play", "device-added"); code != 0 || stdout.String() != "device-added: played\n" {
		t.Fatalf("kaiki sound play: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	env.waitForPlay(t, filepath.Join(env.stereo, "device-added.wav"))

	for _, tt := range []struct {
		event, want string
	}{
		{"desktop-logout", "disabled"}, // off by default
		{"battery-low", "no-file"},     // not in the test theme
	} {
		if got := playOutcome(t, c, map[string]any{"event": tt.event}); got != tt.want {
			t.Errorf("%s: outcome %q, want %q", tt.event, got, tt.want)
		}
	}
	err := c.Call(context.Background(), protocol.MethodSoundPlay, map[string]any{"event": "coffee-ready"}, nil)
	if !strings.Contains(errString(err), "unknown sound event") {
		t.Errorf("unknown event: err = %v, want invalid params", err)
	}

	// Do Not Disturb silences events, except the alarms.
	if err := c.Call(context.Background(), protocol.MethodNotifyDND, map[string]string{"mode": "on"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := playOutcome(t, c, map[string]any{"event": "message-new-instant"}); got != "dnd" {
		t.Errorf("during Do Not Disturb: %q, want dnd", got)
	}
	if got := playOutcome(t, c, map[string]any{"event": "dialog-warning"}); got != "played" {
		t.Errorf("a critical sound during Do Not Disturb: %q, want played", got)
	}
	env.waitForPlay(t, filepath.Join(env.stereo, "dialog-warning.wav"))
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// The login sound plays once per session: the shell asks on every start,
// and a restarted shell or kaikid must stay quiet.
func TestDaemonSoundLoginOncePerSession(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)
	login := map[string]any{"event": "desktop-login", "once": true}
	if got := playOutcome(t, c, login); got != "played" {
		t.Fatalf("first login: %q, want played", got)
	}
	env.waitForPlay(t, filepath.Join(env.stereo, "desktop-login.wav"))
	if got := playOutcome(t, c, login); got != "already-played" {
		t.Errorf("second login: %q, want already-played", got)
	}
	// The mark is in the runtime directory, so it outlives kaikid.
	if _, err := os.Stat(filepath.Join(env.tmp, "run", "kaiki", "sound-once-desktop-login")); err != nil {
		t.Errorf("no session mark: %v", err)
	}
	if n := strings.Count(strings.Join(env.plays(t), " "), "desktop-login.wav"); n != 1 {
		t.Errorf("the login sound played %d times", n)
	}
}

func TestDaemonSoundStatusAndSet(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)

	var st sound.Status
	if err := c.Call(context.Background(), protocol.MethodSoundStatus, nil, &st); err != nil {
		t.Fatal(err)
	}
	if !st.Enabled || st.Volume != 60 || len(st.Events) != 20 {
		t.Fatalf("status = %+v", st)
	}
	if err := c.Call(context.Background(), protocol.MethodSoundSet, map[string]any{"volume": 25, "event": "device-added", "event_enabled": false}, &st); err != nil {
		t.Fatal(err)
	}
	if st.Volume != 25 || st.Events[7].ID != "device-added" || st.Events[7].Enabled {
		t.Errorf("status after set = volume %d, %+v", st.Volume, st.Events[7])
	}
	if got := readAppTestFile(t, env.configPath()); !strings.Contains(got, `"volume": 25`) || !strings.Contains(got, `"device-added"`) {
		t.Errorf("sounds.json = %s", got)
	}
	if got := playOutcome(t, c, map[string]any{"event": "device-added"}); got != "disabled" {
		t.Errorf("after switching the event off: %q", got)
	}
	if got := playOutcome(t, c, map[string]any{"event": "screen-capture"}); got != "played" {
		t.Fatalf("outcome = %q", got)
	}
	env.waitForPlay(t, "pw-play --volume=0.25 ")

	for _, bad := range []map[string]any{
		{"volume": 200},
		{"theme": "not-installed"},
		{"event": "coffee-ready", "event_enabled": true},
		{"event": "device-added", "event_file": "/gone.oga"},
		{},
	} {
		if err := c.Call(context.Background(), protocol.MethodSoundSet, bad, nil); err == nil {
			t.Errorf("v1/sound.set %v: want an error", bad)
		}
	}
}

// kaikid follows the settings files: a change from the command line (or an
// editor) applies without a restart.
func TestDaemonFollowsSoundSettingsFiles(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "sound", "off"); code != 0 {
		t.Fatalf("sound off: code=%d err=%q", code, stderr.String())
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		var st sound.Status
		if err := c.Call(context.Background(), protocol.MethodSoundStatus, nil, &st); err != nil {
			t.Fatal(err)
		}
		if !st.Enabled {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("kaikid did not pick up sounds.json")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := playOutcome(t, c, map[string]any{"event": "screen-capture"}); got != "off" {
		t.Errorf("with sounds off: %q", got)
	}
}

// A theme switch through kaikid makes its sound.
func TestDaemonThemeSwitchPlaysItsSound(t *testing.T) {
	env := setupSoundEnv(t)
	addBaseThemes(t)
	c := startSoundDaemon(t, env)
	if err := c.Call(context.Background(), protocol.MethodThemeSwitch, map[string]any{"target": "yomi", "no_notify": true, "dry_run": true}, nil); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if err := c.Call(context.Background(), protocol.MethodThemeSwitch, map[string]any{"target": "yomi", "no_notify": true}, nil); err != nil {
		t.Fatalf("v1/theme.switch: %v", err)
	}
	env.waitForPlay(t, filepath.Join(env.stereo, "kaiki-theme-switch.wav"))
	// The dry run made none.
	if n := strings.Count(strings.Join(env.plays(t), " "), "kaiki-theme-switch.wav"); n != 1 {
		t.Errorf("the theme sound played %d times, want once", n)
	}
}

// A volume key ticks at the new level; a muted sink has nothing to hear.
func TestOSDVolumeKeyPlaysTheTick(t *testing.T) {
	env := setupSoundEnv(t)
	c := startSoundDaemon(t, env)
	bin := filepath.Join(env.tmp, "bin")
	calls := filepath.Join(env.tmp, "calls.log")
	var stdout, stderr bytes.Buffer

	fakeBin(t, bin, "wpctl", calls, "Volume: 0.40 [MUTED]")
	if code := runCLI(t, &stdout, &stderr, "osd", "volume", "up"); code != 0 {
		t.Fatalf("muted: code=%d err=%q", code, stderr.String())
	}
	fakeBin(t, bin, "wpctl", calls, "Volume: 0.45")
	if code := runCLI(t, &stdout, &stderr, "osd", "volume", "up"); code != 0 {
		t.Fatalf("code=%d err=%q", code, stderr.String())
	}
	env.waitForPlay(t, filepath.Join(env.stereo, "audio-volume-change.wav"))
	// A marker after both keys: by the time it has played, a tick for the
	// muted press would be in the log too.
	if got := playOutcome(t, c, map[string]any{"event": "screen-capture"}); got != "played" {
		t.Fatalf("marker: %q", got)
	}
	env.waitForPlay(t, "screen-capture.wav")
	if n := strings.Count(strings.Join(env.plays(t), " "), "audio-volume-change.wav"); n != 1 {
		t.Errorf("the tick played %d times, want once (not while muted)", n)
	}
}

// Commands and kaikid each write the whole file, so without a lock the slower of
// two puts back what the other changed.
func TestSoundEditsAtTheSameTimeAreAllKept(t *testing.T) {
	env := setupSoundEnv(t)
	path := filepath.Join(env.tmp, "config", "kaiki", "sounds.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, path, `{"volume": 40, "from_a_newer_version": {"a": 1}}`)
	events := sound.Events()
	codes := make([]int, len(events))
	var wg sync.WaitGroup
	for i, ev := range events {
		wg.Go(func() {
			// The other way than its default, which the file does not name.
			to := "on"
			if ev.Default {
				to = "off"
			}
			codes[i] = app.RunCLI(context.Background(), []string{"sound", "event", ev.ID, to}, io.Discard, io.Discard)
		})
	}
	wg.Wait()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := sound.ParseConfig(raw)
	if err != nil || cfg.Volume != 40 {
		t.Fatalf("config = %+v (%v)", cfg, err)
	}
	for i, ev := range events {
		if on := cfg.Events[ev.ID].Enabled; codes[i] != 0 || on == nil || *on == ev.Default {
			t.Errorf("%s: code %d, and the change is lost", ev.ID, codes[i])
		}
	}
	if !strings.Contains(string(raw), `"from_a_newer_version"`) {
		t.Errorf("a key this version does not know was lost: %s", raw)
	}
}
