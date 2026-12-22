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

func TestRunCLIUIHelpAndBadArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"ui", "help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Usage: kaiki ui") {
		t.Fatalf("ui help: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}

	for _, args := range [][]string{
		{"ui", "unknown"},
		{"ui", "--mode=bogus", "calendar"},
		{"ui", "calendar", "extra"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

func TestRunCLIUIPrettyRequiresQuickshell(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"ui", "--mode=pretty", "calendar"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "quickshell") {
		t.Fatalf("ui --mode=pretty without qs: code=%d stderr=%q", code, stderr.String())
	}
}

// The apps hub goes to the shell's "apps" target; without the shell, or in
// fast mode, rofi's window switcher stands in for it.
func TestRunCLIUIApps(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	fakeBin(t, bin, "qs", log, "")
	fakeBin(t, bin, "rofi", log, "")
	t.Setenv("PATH", bin)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"ui", "apps"}, &stdout, &stderr); code != 0 {
		t.Fatalf("ui apps: code=%d err=%q", code, stderr.String())
	}
	if code := app.RunCLI(context.Background(), []string{"ui", "--mode=fast", "apps"}, &stdout, &stderr); code != 0 {
		t.Fatalf("ui --mode=fast apps: code=%d err=%q", code, stderr.String())
	}
	raw, _ := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
	want := "qs ipc -c kaiki call apps toggle\nrofi -show window\n"
	if string(raw) != want {
		t.Errorf("calls = %q, want %q", raw, want)
	}
}
