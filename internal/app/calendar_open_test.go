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

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

type calendarOpenOutput struct {
	Vault  string `json:"vault"`
	Source string `json:"source"`
	Day    string `json:"day"`
	Path   string `json:"path"`
	URI    string `json:"uri"`
	Opens  string `json:"opens"`
	DryRun bool   `json:"dry_run"`
}

// fakeOpeners puts an xdg-open and a qs on PATH that only record their
// arguments, one call per line, and returns the two record files.
func fakeOpeners(t *testing.T) (xdgLog, qsLog string) {
	t.Helper()
	bin := t.TempDir()
	xdgLog = filepath.Join(bin, "xdg-open.log")
	qsLog = filepath.Join(bin, "qs.log")
	for name, log := range map[string]string{"xdg-open": xdgLog, "qs": qsLog} {
		script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\n"
		//nolint:gosec // G306: a test stub has to be executable.
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return xdgLog, qsLog
}

func readLog(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func runCalendarOpen(t *testing.T, args ...string) calendarOpenOutput {
	t.Helper()
	var stdout, stderr bytes.Buffer
	argv := append([]string{"calendar", "--json", "open"}, args...)
	if code := app.RunCLI(context.Background(), argv, &stdout, &stderr); code != 0 {
		t.Fatalf("kaiki %s: code=%d err=%q", strings.Join(argv, " "), code, stderr.String())
	}
	var res calendarOpenOutput
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal calendar open output %q: %v", stdout.String(), err)
	}
	return res
}

func TestCalendarOpenDryRunOnAFreshHomePrintsTheNotePath(t *testing.T) {
	home := setupIsolatedEnv(t)
	xdgLog, qsLog := fakeOpeners(t)
	notePath := filepath.Join(home, "data", "kaiki", "calendar", "daily_notes", "2026-12-17.md")

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"calendar", "open", "--dry-run", "2026-12-17"}, &stdout, &stderr)
	if code != 0 || strings.Contains(stdout.String(), "obsidian://") || !strings.HasPrefix(stdout.String(), notePath+"\n") {
		t.Fatalf("calendar open --dry-run code=%d out=%q err=%q, want the note path first", code, stdout.String(), stderr.String())
	}

	res := runCalendarOpen(t, "--dry-run", "2026-12-17")
	want := calendarOpenOutput{Vault: "Local", Source: "local", Day: "2026-12-17", Path: notePath, Opens: "panel", DryRun: true}
	if res != want {
		t.Errorf("calendar open --dry-run = %+v, want %+v", res, want)
	}
	if got := readLog(t, xdgLog) + readLog(t, qsLog); got != "" {
		t.Errorf("a dry run started a program: %q", got)
	}
}

// The Local vault has no obsidian:// handler: an existing note opens as a file.
func TestCalendarOpenLocalNoteOpensTheFile(t *testing.T) {
	home := setupIsolatedEnv(t)
	xdgLog, qsLog := fakeOpeners(t)
	notePath := filepath.Join(home, "data", "kaiki", "calendar", "daily_notes", "2026-12-17.md")
	if err := os.MkdirAll(filepath.Dir(notePath), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(notePath, []byte("- [ ] Tea\n"), 0o600); err != nil {
		t.Fatalf("write note: %v", err)
	}

	res := runCalendarOpen(t, "2026-12-17")
	if res.Opens != "file" || res.URI != "" || res.Path != notePath {
		t.Errorf("calendar open = %+v, want the file", res)
	}
	if got := readLog(t, xdgLog); got != notePath+"\n" {
		t.Errorf("xdg-open calls = %q, want %q", got, notePath)
	}
	if got := readLog(t, qsLog); got != "" {
		t.Errorf("qs calls = %q, want none", got)
	}
}

// Without a note there is no file to show, and opening must not create one:
// the panel is where the first entry is added.
func TestCalendarOpenWithoutALocalNoteOpensThePanel(t *testing.T) {
	home := setupIsolatedEnv(t)
	xdgLog, qsLog := fakeOpeners(t)

	res := runCalendarOpen(t, "2026-12-17")
	if res.Opens != "panel" || res.URI != "" {
		t.Errorf("calendar open = %+v, want the panel", res)
	}
	if got := readLog(t, qsLog); got != "ipc -c kaiki call kaiki open calendar\n" {
		t.Errorf("qs calls = %q", got)
	}
	if got := readLog(t, xdgLog); got != "" {
		t.Errorf("xdg-open calls = %q, want none", got)
	}
	if _, err := os.Stat(filepath.Join(home, "data", "kaiki", "calendar")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("calendar open created the vault directory (err=%v)", err)
	}
}

func TestCalendarOpenObsidianVaultUsesTheObsidianURI(t *testing.T) {
	home := setupIsolatedEnv(t)
	xdgLog, qsLog := fakeOpeners(t)
	seedObsidianVaultPair(t, home)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"calendar", "set-vault", "vault-two"}, &stdout, &stderr); code != 0 {
		t.Fatalf("calendar set-vault code=%d err=%q", code, stderr.String())
	}

	res := runCalendarOpen(t, "2026-12-17")
	const wantURI = "obsidian://open?vault=vault-two&file=daily_notes%2F2026-12-17"
	if res.Opens != "obsidian" || res.Source != "obsidian" || res.URI != wantURI {
		t.Errorf("calendar open = %+v, want %s", res, wantURI)
	}
	if got := readLog(t, xdgLog); got != wantURI+"\n" {
		t.Errorf("xdg-open calls = %q", got)
	}
	if got := readLog(t, qsLog); got != "" {
		t.Errorf("qs calls = %q, want none", got)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"calendar", "open", "--dry-run", "2026-12-17"}, &stdout, &stderr); code != 0 || stdout.String() != wantURI+"\n" {
		t.Errorf("calendar open --dry-run code=%d out=%q, want the URI", code, stdout.String())
	}
}
