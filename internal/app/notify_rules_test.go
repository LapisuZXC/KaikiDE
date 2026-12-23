package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func notifySettingsFile(sockPath string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "config", "kaiki", "notifications.json")
}

func readSettingsMap(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("settings not JSON: %s", raw)
	}
	return m
}

// The hub's Rules tab changes a rule through kaikid, which writes it to
// notifications.json and keeps every other key.
func TestNotifyRuleRPCWritesTheSettings(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := notifySettingsFile(sockPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"layout": "stacks"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()

	var st notify.State
	if err := c.Call(context.Background(), protocol.MethodNotifyRule, map[string]any{"app": "Telegram", "mute": true}, &st); err != nil {
		t.Fatal(err)
	}
	if r := st.Rules["telegram"]; !r.Mute || !r.Popup {
		t.Errorf("rules after mute = %+v", st.Rules)
	}
	if err := c.Call(context.Background(), protocol.MethodNotifyRule, map[string]any{"app": "telegram", "sound": "bell"}, &st); err != nil {
		t.Fatal(err)
	}
	if r := st.Rules["telegram"]; !r.Mute || r.Sound != "bell" {
		t.Errorf("a second change lost the first: %+v", r)
	}
	m := readSettingsMap(t, path)
	if string(m["layout"]) != `"stacks"` || !strings.Contains(string(m["rules"]), `"telegram"`) {
		t.Errorf("settings = %v, want layout kept and the rule written", m)
	}

	err = c.Call(context.Background(), protocol.MethodNotifyRule, map[string]any{"app": "telegram", "sound": "../etc/x"}, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("bad sound = %v, want invalid params", err)
	}
	st = notify.State{} // decoding into a filled map would merge
	if err := c.Call(context.Background(), protocol.MethodNotifyRule, map[string]any{"app": "telegram", "reset": true}, &st); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Rules["telegram"]; ok {
		t.Errorf("reset kept the rule: %+v", st.Rules)
	}
}

// A rule written by hand (or by kaiki notify rule) reaches kaikid without
// a restart.
func TestNotifyRulesFollowTheFile(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "notify", "rule", "Firefox", "popup", "off"); code != 0 {
		t.Fatalf("notify rule: code=%d stderr=%q", code, stderr.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if r, ok := notifyStateOf(t, sockPath).Rules["firefox"]; ok && !r.Popup {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("kaikid did not pick up the rule from the file")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func runCLI(t *testing.T, stdout, stderr *bytes.Buffer, args ...string) int {
	t.Helper()
	stdout.Reset()
	stderr.Reset()
	return app.RunCLI(context.Background(), args, stdout, stderr)
}

func TestRunCLINotifyRules(t *testing.T) {
	sockPath := setupTestDaemonSocket(t) // no daemon: rules are a file
	path := notifySettingsFile(sockPath)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "notify", "--dry-run", "rule", "telegram", "mute"); code != 0 || !strings.Contains(stdout.String(), "would") {
		t.Fatalf("dry run: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("dry run wrote the settings")
	}
	for _, args := range [][]string{
		{"notify", "rule", "Telegram", "mute"},
		{"notify", "rule", "telegram", "sound", "message-new-instant"},
		{"notify", "rule", "firefox", "popup", "off"},
	} {
		if code := runCLI(t, &stdout, &stderr, args...); code != 0 {
			t.Fatalf("%v: code=%d err=%q", args, code, stderr.String())
		}
	}
	if code := runCLI(t, &stdout, &stderr, "notify", "rules"); code != 0 {
		t.Fatalf("rules: code=%d", code)
	}
	if want := "firefox   no popup\ntelegram  mute, sound message-new-instant\n"; stdout.String() != want {
		t.Errorf("rules =\n%s\nwant\n%s", stdout.String(), want)
	}
	runCLI(t, &stdout, &stderr, "notify", "rule", "firefox", "reset")
	runCLI(t, &stdout, &stderr, "notify", "rule", "telegram", "sound", "none")
	runCLI(t, &stdout, &stderr, "notify", "rule", "telegram", "unmute")
	m := readSettingsMap(t, path)
	if s := string(m["rules"]); s != "{}" {
		t.Errorf("rules after undoing everything = %s, want {}", s)
	}
	for _, args := range [][]string{
		{"notify", "rule"},
		{"notify", "rule", "x"},
		{"notify", "rule", "x", "popup", "maybe"},
		{"notify", "rule", "x", "sound", "../a.oga"},
		{"notify", "rule", "x", "dance"},
	} {
		if code := runCLI(t, &stdout, &stderr, args...); code != 2 {
			t.Errorf("%v: code=%d, want 2", args, code)
		}
	}
}

// A rule's sound plays through pw-play, resolved from the sound theme.
func TestNotifySoundPreviewPlaysTheThemeFile(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	bin, data := filepath.Join(tmp, "bin"), filepath.Join(tmp, "share")
	stereo := filepath.Join(data, "sounds", "freedesktop", "stereo")
	for _, dir := range []string{bin, stereo} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(stereo, "bell.oga"), []byte("ogg"), 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(tmp, "play.log")
	fakeBin(t, bin, "pw-play", log, "")
	t.Setenv("PATH", bin)
	t.Setenv("XDG_DATA_DIRS", data)

	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Call(context.Background(), protocol.MethodNotifySound, map[string]any{"sound": "bell"}, nil); err != nil {
		t.Fatal(err)
	}
	want := "pw-play --volume=0.60 --media-role=Notification -- " + filepath.Join(stereo, "bell.oga")
	deadline := time.Now().Add(3 * time.Second)
	for {
		raw, _ := os.ReadFile(filepath.Clean(log))
		if strings.Contains(string(raw), want) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("play log = %q, want %q", raw, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
