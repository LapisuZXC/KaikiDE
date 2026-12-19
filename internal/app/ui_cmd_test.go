package app_test

import (
	"bytes"
	"context"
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
