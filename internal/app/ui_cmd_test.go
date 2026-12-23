package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
		{"ui", "settings", "bogus"},
		{"ui", "settings", "fonts", "extra"},
		{"ui", "wallpaper", "fonts"},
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

// The settings hub opens on a section by name; without one the shell picks the
// last section used. `kaiki ui wallpaper` is the hub's old name and stays, so
// keybind files and bar configs written for it keep working.
func TestRunCLIUISettingsCallsTheShell(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ui", "settings"}, "qs ipc -c kaiki call kaiki toggle settings\n"},
		{[]string{"ui", "settings", "fonts"}, "qs ipc -c kaiki call kaiki toggleSection settings fonts\n"},
		{[]string{"ui", "--mode=pretty", "settings", "clock"}, "qs ipc -c kaiki call kaiki toggleSection settings clock\n"},
		{[]string{"ui", "wallpaper"}, "qs ipc -c kaiki call kaiki toggleSection settings wallpapers\n"},
		{[]string{"ui", "theme"}, "qs ipc -c kaiki call kaiki toggle theme\n"},
	} {
		bin := t.TempDir()
		log := filepath.Join(bin, "log")
		fakeBin(t, bin, "qs", log, "")
		t.Setenv("PATH", bin)
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), tc.args, &stdout, &stderr); code != 0 {
			t.Errorf("RunCLI(%v) code = %d (stderr=%q)", tc.args, code, stderr.String())
		}
		raw, _ := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
		if string(raw) != tc.want {
			t.Errorf("RunCLI(%v) calls = %q, want %q", tc.args, raw, tc.want)
		}
	}
}

func TestRunCLIUISettingsUnknownSectionNamesTheValidOnes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"ui", "settings", "bogus"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), `unknown settings section "bogus"`) ||
		!strings.Contains(stderr.String(), "wallpapers, animations, clock, fonts") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

// Fast mode has no settings panel. It prints the commands that change the same
// settings and, when nobody is reading the output (a keybind), says so in a
// desktop notification instead of doing nothing.
func TestRunCLIUISettingsFastModePrintsTheCommands(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	fakeBin(t, bin, "qs", log, "")
	fakeBin(t, bin, "notify-send", log, "")
	t.Setenv("PATH", bin)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"ui", "--mode=fast", "settings"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"fast mode has no settings panel", "kaiki theme wallpaper", "kaiki anim set", "kaiki overlay clock", "kaiki theme fonts set"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout.String())
		}
	}
	// Every command it names must exist: the watermark's is gone.
	if strings.Contains(stdout.String(), "kaiki overlay activate") {
		t.Errorf("stdout names the removed kaiki overlay activate:\n%s", stdout.String())
	}
	raw, _ := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
	if calls := string(raw); strings.Contains(calls, "qs ") || !strings.HasPrefix(calls, "notify-send -a kaiki ") || !strings.Contains(calls, "fast mode has no settings panel") {
		t.Errorf("calls = %q, want one notify-send with the reason and no qs", calls)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"ui", "--mode=fast", "settings", "fonts"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if out := stdout.String(); !strings.Contains(out, "kaiki theme fonts set") || strings.Contains(out, "kaiki anim") {
		t.Errorf("a named section prints only its own commands:\n%s", out)
	}
}

// The card shape (`ui.json` field `layout`) shapes only notification cards, so
// its command is listed with the notifications, not with the desktop's look.
func TestRunCLIUISettingsFastModeListsTheCardShapeWithNotifications(t *testing.T) {
	bin := t.TempDir()
	fakeBin(t, bin, "notify-send", filepath.Join(bin, "log"), "")
	t.Setenv("PATH", bin)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"ui", "--mode=fast", "settings", "notifications"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if out := stdout.String(); !strings.Contains(out, "kaiki theme ui set [--layout=glass|ledger|shrine]") {
		t.Errorf("notifications lack the card shape command:\n%s", out)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"ui", "--mode=fast", "settings", "desktop"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if out := stdout.String(); !strings.Contains(out, "kaiki theme ui set [--radius=<n>]") || strings.Contains(out, "--layout") {
		t.Errorf("desktop must list the look without the card shape:\n%s", out)
	}
}

// Without Quickshell the hub cannot open: the reason and the commands are
// shown, and the exit code says the panel did not open.
func TestRunCLIUISettingsWithoutQuickshell(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	fakeBin(t, bin, "notify-send", log, "")
	t.Setenv("PATH", bin)

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"ui", "wallpaper"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stdout.String(), "the Quickshell shell is not running") || !strings.Contains(stdout.String(), "kaiki theme wallpaper") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, _ := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
	if !strings.Contains(string(raw), "the Quickshell shell is not running") {
		t.Errorf("notify-send = %q, want the reason", raw)
	}
}

// Output piped into a pager is still read by someone: with a terminal on
// either stream the reason is on screen and no notification is sent.
func TestRunCLIUISettingsFastModeAtATerminalSendsNoNotification(t *testing.T) {
	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal here: %v", err)
	}
	defer func() { _ = tty.Close() }()
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	fakeBin(t, bin, "notify-send", log, "")
	t.Setenv("PATH", bin)

	var stdout bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"ui", "--mode=fast", "settings"}, &stdout, tty); code != 0 {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(stdout.String(), "kaiki anim set") {
		t.Errorf("stdout lacks the commands:\n%s", stdout.String())
	}
	if raw, _ := os.ReadFile(log); len(raw) != 0 { //nolint:gosec // G304: the path is the test's own temp file.
		t.Errorf("notify-send ran with a terminal on stderr: %q", raw)
	}
}

// The section names the CLI accepts are the hub's own, in the order of its
// column: the hub lists its sections as `<Name>Tab { ... }` and each tab file
// names its `sectionId`, so a section added to the shell alone fails here.
func TestUISettingsSectionsMatchTheShell(t *testing.T) {
	shellDir := filepath.Join("..", "..", "shell")
	hub, err := os.ReadFile(filepath.Join(shellDir, "SettingsHub.qml")) //nolint:gosec // G304: a file of this repository.
	if err != nil {
		t.Fatal(err)
	}
	idRe := regexp.MustCompile(`(?m)^\s*sectionId:\s*"([a-z]+)"`)
	var shell []string
	for _, m := range regexp.MustCompile(`(?m)^\s*(\w+Tab)\s*\{`).FindAllSubmatch(hub, -1) {
		f := filepath.Join(shellDir, string(m[1])+".qml")
		raw, err := os.ReadFile(f) //nolint:gosec // G304: files of this repository.
		if err != nil {
			t.Fatal(err)
		}
		id := idRe.FindSubmatch(raw)
		if id == nil {
			t.Fatalf("%s names no sectionId", f)
		}
		shell = append(shell, string(id[1]))
	}
	if cli := app.UISettingsSections(); len(shell) == 0 || !slices.Equal(cli, shell) {
		t.Errorf("CLI sections %v, shell sections %v", cli, shell)
	}
}
