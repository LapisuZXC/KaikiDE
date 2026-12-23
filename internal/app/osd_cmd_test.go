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

// fakeBin writes an executable shell script that logs its argv to log and prints out.
func fakeBin(t *testing.T, dir, name, log, out string) {
	t.Helper()
	script := "#!/bin/sh\necho \"" + name + " $*\" >> '" + log + "'\nprintf '%s' '" + out + "'\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil { //nolint:gosec // G306: the fake must be executable.
		t.Fatal(err)
	}
}

func TestRunCLIOSDHelpAndBadArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"osd", "--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Usage: kaiki osd") {
		t.Fatalf("osd help: code=%d out=%q", code, stdout.String())
	}
	for _, args := range [][]string{
		{"osd", "volume"},
		{"osd", "brightness", "mute"},
		{"osd", "mic", "up"},
		{"osd", "volume", "up", "extra"},
	} {
		stderr.Reset()
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

func TestRunCLIOSDDryRunRunsNothing(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	fakeBin(t, dir, "wpctl", log, "Volume: 0.40")
	t.Setenv("PATH", dir)

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"osd", "--dry-run", "volume", "up"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dry-run code=%d stderr=%q", code, stderr.String())
	}
	want := "would run: wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 5%+\n" +
		"would run: wpctl get-volume @DEFAULT_AUDIO_SINK@\n" +
		"would run: qs ipc -c kaiki call osd level volume <percent> <muted>\n"
	if stdout.String() != want {
		t.Errorf("dry-run stdout = %q, want %q", stdout.String(), want)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Errorf("dry-run ran a command (log exists: %v)", err)
	}
}

func TestRunCLIOSDAppliesAndSignalsTheShell(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	fakeBin(t, dir, "brightnessctl", log, "amdgpu_bl1,backlight,6553,10%,65535")
	fakeBin(t, dir, "qs", log, "")
	t.Setenv("PATH", dir)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"osd", "brightness", "down"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if stdout.String() != "brightness 10%\n" {
		t.Errorf("stdout = %q", stdout.String())
	}
	calls, err := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
	if err != nil {
		t.Fatal(err)
	}
	want := "brightnessctl -m s 10%-\nqs ipc -c kaiki call osd level brightness 10 false\n"
	if string(calls) != want {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

func TestRunCLIOSDWithoutShellStillApplies(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	fakeBin(t, dir, "wpctl", log, "Volume: 0.40 [MUTED]")
	t.Setenv("PATH", dir)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"osd", "volume", "mute"}, &stdout, &stderr); code != 0 {
		t.Fatalf("a missing shell must not fail the key: code=%d stderr=%q", code, stderr.String())
	}
	if stdout.String() != "volume 40% muted\n" {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestRunCLIOSDFailedCommandFails(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"osd", "volume", "up"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "wpctl") {
		t.Fatalf("code=%d stderr=%q, want 1 naming wpctl", code, stderr.String())
	}
}
