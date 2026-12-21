package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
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

// Every subcommand is one call into the shell's "notify" IPC target.
func TestRunCLINotifyCallsTheShell(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"toggle"}, "qs ipc -c kaiki call notify toggle\n"},
		{[]string{"open"}, "qs ipc -c kaiki call notify open\n"},
		{[]string{"close"}, "qs ipc -c kaiki call notify close\n"},
		{[]string{"clear"}, "qs ipc -c kaiki call notify clear\n"},
		{[]string{"dnd"}, "qs ipc -c kaiki call notify dnd toggle\n"},
		{[]string{"dnd", "on"}, "qs ipc -c kaiki call notify dnd on\n"},
		{[]string{"dnd", "off"}, "qs ipc -c kaiki call notify dnd off\n"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, "_"), func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "calls.log")
			fakeBin(t, dir, "qs", log, "")
			t.Setenv("PATH", dir)

			var stdout, stderr bytes.Buffer
			if code := app.RunCLI(context.Background(), append([]string{"notify"}, tt.args...), &stdout, &stderr); code != 0 {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
			calls, err := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
			if err != nil {
				t.Fatal(err)
			}
			if string(calls) != tt.want {
				t.Errorf("calls = %q, want %q", calls, tt.want)
			}
		})
	}
}

func TestRunCLINotifyDryRunRunsNothing(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	fakeBin(t, dir, "qs", log, "")
	t.Setenv("PATH", dir)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "--dry-run", "dnd", "on"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if want := "would run: qs ipc -c kaiki call notify dnd on\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Errorf("dry run ran qs: %v", err)
	}
}

func TestRunCLINotifyWithoutShellFails(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"notify", "toggle"}, &stdout, &stderr); code != 1 {
		t.Errorf("code = %d, want 1 (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "quickshell") {
		t.Errorf("stderr = %q, want it to name quickshell", stderr.String())
	}
}

// The Waybar bell prints what the shell reports, one JSON line per run; Waybar
// reruns it on signal 11, which the shell sends after every change.
func TestRunCLIWaybarNotifyPrintsShellStatus(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	status := `{"text":"3","alt":"unread","class":["unread"],"tooltip":"3 unread"}`
	fakeBin(t, dir, "qs", log, status)
	t.Setenv("PATH", dir)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"waybar", "notify"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if stdout.String() != status+"\n" {
		t.Errorf("stdout = %q, want %q", stdout.String(), status+"\n")
	}
	calls, err := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
	if err != nil {
		t.Fatal(err)
	}
	if want := "qs ipc -c kaiki call notify bar\n"; string(calls) != want {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

// With the shell down the bell still renders, marked off, so Waybar never shows
// a stale count or an error string.
func TestRunCLIWaybarNotifyFallsBackWhenShellIsDown(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, dir string){
		"no qs":    func(*testing.T, string) {},
		"qs fails": func(t *testing.T, dir string) { failingBin(t, dir, "qs") },
		"qs garbage": func(t *testing.T, dir string) {
			fakeBin(t, dir, "qs", filepath.Join(dir, "log"), "No running instances")
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			setup(t, dir)
			t.Setenv("PATH", dir)
			var stdout, stderr bytes.Buffer
			if code := app.RunCLI(context.Background(), []string{"waybar", "notify"}, &stdout, &stderr); code != 0 {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
			out := stdout.String()
			if !strings.HasPrefix(out, "{") || !strings.Contains(out, `"alt":"off"`) || strings.Count(out, "\n") != 1 {
				t.Errorf("fallback = %q, want one JSON line with alt off", out)
			}
		})
	}
}

func failingBin(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho boom >&2\nexit 1\n"), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable.
		t.Fatal(err)
	}
}
