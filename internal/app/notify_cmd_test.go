package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func TestRunCLINotifyHelpAndBadArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Usage: kaiki notify") {
		t.Fatalf("notify help: code=%d out=%q", code, stdout.String())
	}
	for _, args := range [][]string{
		{"notify", "bogus"},
		{"notify", "dnd", "maybe"},
		{"notify", "toggle", "extra"},
		{"notify", "clear", "now"},
	} {
		stderr.Reset()
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

// Every subcommand is one call to kaikid, which owns the notifications
// (ADR-0010): the keybind, the Waybar bell and a terminal drive one state.
func TestRunCLINotifyCallsKaikid(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	state := func() notify.State {
		t.Helper()
		var st notify.State
		if err := client.Call(context.Background(), protocol.MethodNotifyState, nil, &st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	run := func(args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), append([]string{"notify"}, args...), &stdout, &stderr); code != 0 {
			t.Fatalf("notify %v: code=%d stderr=%q", args, code, stderr.String())
		}
	}
	run("dnd", "on")
	if !state().DND {
		t.Error("dnd on did not reach kaikid")
	}
	run("dnd")
	if state().DND {
		t.Error("dnd (toggle) did not turn it off")
	}
	run("toggle")
	if !state().HubOpen {
		t.Error("toggle did not open the hub")
	}
	run("close")
	if state().HubOpen {
		t.Error("close did not close the hub")
	}
	run("open")
	run("clear")
	if st := state(); !st.HubOpen || len(st.History) != 0 {
		t.Errorf("after open and clear: %+v", st)
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"waybar", "notify"}, &stdout, &stderr); code != 0 {
		t.Fatalf("waybar notify: code=%d stderr=%q", code, stderr.String())
	}
	if out := stdout.String(); !strings.Contains(out, `"alt":"none"`) || strings.Count(out, "\n") != 1 {
		t.Errorf("waybar notify = %q, want kaikid's bell on one line", out)
	}
}

func TestRunCLINotifyDryRunCallsNothing(t *testing.T) {
	setupTestDaemonSocket(t) // no daemon: a dry run must not need one
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "--dry-run", "dnd", "on"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if want := "would call v1/notify.dnd {\"mode\":\"on\"}\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestRunCLINotifyWithoutKaikidFails(t *testing.T) {
	setupTestDaemonSocket(t)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "toggle"}, &stdout, &stderr); code != 1 {
		t.Errorf("code = %d, want 1 (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "kaikid") {
		t.Errorf("stderr = %q, want it to name kaikid", stderr.String())
	}
}

// With kaikid down the bell still renders, marked off, so Waybar never shows
// a stale count or an error string.
func TestRunCLIWaybarNotifyFallsBackWhenKaikidIsDown(t *testing.T) {
	setupTestDaemonSocket(t)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"waybar", "notify"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	out := stdout.String()
	if !strings.HasPrefix(out, "{") || !strings.Contains(out, `"alt":"off"`) || !strings.Contains(out, "kaikid") || strings.Count(out, "\n") != 1 {
		t.Errorf("fallback = %q, want one JSON line with alt off naming kaikid", out)
	}
}

// The hub layout is a setting in ~/.config/kaiki/notifications.json, which the
// shell watches; the file keeps any other keys a user put there.
func TestRunCLINotifyLayoutReadsAndWritesTheSetting(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	path := filepath.Join(cfg, "kaiki", "notifications.json")

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "layout"}, &stdout, &stderr); code != 0 || stdout.String() != "talismans\n" {
		t.Fatalf("default layout: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"history": false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"notify", "layout", "stacks"}, &stdout, &stderr); code != 0 {
		t.Fatalf("set stacks: code=%d err=%q", code, stderr.String())
	}
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the path is the test's own temp file.
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"layout": "stacks"`) || !strings.Contains(string(raw), `"history": false`) {
		t.Errorf("notifications.json = %s, want layout stacks and the history key kept", raw)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"notify", "layout"}, &stdout, &stderr); code != 0 || stdout.String() != "stacks\n" {
		t.Errorf("layout after set: code=%d out=%q", code, stdout.String())
	}
}

func TestRunCLINotifyLayoutRejectsUnknownAndBrokenFile(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "layout", "timeline"}, &stdout, &stderr); code != 2 {
		t.Errorf("unknown layout code = %d, want 2", code)
	}
	path := filepath.Join(cfg, "kaiki", "notifications.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := app.RunCLI(context.Background(), []string{"notify", "layout", "stacks"}, &stdout, &stderr); code != 1 {
		t.Errorf("broken file code = %d, want 1", code)
	}
	if raw, _ := os.ReadFile(path); string(raw) != `{broken` { //nolint:gosec // G304: the path is the test's own temp file.
		t.Errorf("a broken file was overwritten: %q", raw)
	}
}

// JSON null decodes into a nil map without an error; it is a broken file too,
// not a reason to panic.
func TestRunCLINotifyLayoutRejectsNullFile(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	path := filepath.Join(cfg, "kaiki", "notifications.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "layout", "stacks"}, &stdout, &stderr); code != 1 {
		t.Errorf("null file code = %d, want 1 (err=%q)", code, stderr.String())
	}
	if raw, _ := os.ReadFile(path); string(raw) != "null" { //nolint:gosec // G304: the path is the test's own temp file.
		t.Errorf("a null file was overwritten: %q", raw)
	}
}

func TestRunCLINotifyLayoutDryRunWritesNothing(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "--dry-run", "layout", "stacks"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d err=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "would set layout to stacks") {
		t.Errorf("stdout = %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(cfg, "kaiki", "notifications.json")); !os.IsNotExist(err) {
		t.Errorf("dry run wrote notifications.json: %v", err)
	}
}
