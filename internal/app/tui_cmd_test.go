package app_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func TestRunCLITUIHelpAndValidation(t *testing.T) {
	setupIsolatedEnv(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"tui", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("tui --help code=%d err=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "kaiki tui") {
		t.Errorf("help output = %q", stdout.String())
	}

	for _, bad := range [][]string{
		{"tui", "unknown-mode"},
		{"tui", "wifi", "extra"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := app.RunCLI(context.Background(), bad, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code=%d, want 2 (stderr=%q)", bad, code, stderr.String())
		}
	}

	ctxCanceled, cancel := context.WithCancel(context.Background())
	cancel()
	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(ctxCanceled, []string{"tui", "theme"}, &stdout, &stderr); code != 1 {
		t.Errorf("RunCLI(tui theme) with canceled ctx code=%d, want 1 (stderr=%q)", code, stderr.String())
	}
}
