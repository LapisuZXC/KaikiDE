package app_test

import (
	"bytes"
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

// treeOf reads every file and directory under root, so that two moments can
// be compared.
func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			tree[path] = "dir"
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // kaikid's socket
		}
		raw, err := fs.ReadFile(os.DirFS(root), path)
		tree[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// Every command that writes the user's notes or settings can be asked what it
// would do; it then prints that and leaves the disk alone, with kaikid
// running or not.
func TestDryRunShowsTheChangeAndMakesNone(t *testing.T) {
	const day = "2026-12-11"
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"calendar", "add", "--dry-run", "--day=" + day, "--time=9:30", "Call"}, "would write to "},
		{[]string{"calendar", "add", "--dry-run", "--day=" + day, "--time=9:30", "Call"}, "[ ] 09:30 Call"},
		{[]string{"calendar", "toggle", "--dry-run", day, "1"}, "[x] pay rent"},
		{[]string{"calendar", "delete", "--dry-run", day, "1"}, "would delete " + day + " line 1"},
		{[]string{"calendar", "set-vault", "--dry-run", "Local"}, "would make the active vault: Local"},
		{[]string{"desktop", "set", "--dry-run", "--osd-timeout=900", "--idle-lock=600"}, "900 ms"},
		{[]string{"desktop", "set", "--dry-run", "--idle-lock=600"}, "hypridle.conf"},
		{[]string{"desktop", "reset", "--dry-run"}, "desktop.json"},
		{[]string{"overlay", "clock", "--dry-run", "--style=cyber"}, "style=cyber"},
		{[]string{"overlay", "clock", "--dry-run", "--style=cyber"}, "overlay.json"},
	}
	refused := [][]string{
		{"calendar", "toggle", "--dry-run", day, "0"},
		{"calendar", "delete", "--dry-run", "--line=- [ ] other", day, "1"},
		{"calendar", "set-vault", "--dry-run", "nowhere"},
		{"desktop", "set", "--dry-run", "--osd-timeout=1"},
		{"desktop", "set", "--dry-run"},
		{"overlay", "clock", "--dry-run", "--style=round"},
	}
	for _, daemon := range []bool{false, true} {
		sockPath := setupTestDaemonSocket(t)
		tmp := filepath.Dir(filepath.Dir(sockPath))
		notes := filepath.Join(tmp, "data", "kaiki", "calendar", "daily_notes")
		if err := os.MkdirAll(notes, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(notes, day+".md"), []byte("## Schedule\n- [ ] pay rent\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		stop := func() {}
		if daemon {
			cancel, done := startTestDaemon(t, sockPath)
			stop = func() {
				cancel()
				<-done
			}
		}
		run := func(args []string) (int, string) {
			var out bytes.Buffer
			code := app.RunCLI(context.Background(), args, &out, &out)
			return code, out.String()
		}
		// kaikid and the first command make their own directories.
		if code, out := run([]string{"calendar", "day", day}); code != 0 {
			t.Fatalf("calendar day: %d %s", code, out)
		}
		check := func(args []string) (int, string) {
			t.Helper()
			before := treeOf(t, filepath.Join(tmp, "data"))
			code, out := run(args)
			if after := treeOf(t, filepath.Join(tmp, "data")); !maps.Equal(before, after) {
				t.Errorf("%v (kaikid %v) changed the notes: %q, before %q", args, daemon, after, before)
			}
			for _, made := range []string{"config/kaiki/desktop.json", "config/kaiki/overlay.json", "config/kaiki/calendar.json", "config/hypr", "state/kaiki/calendar.json"} {
				if _, err := os.Stat(filepath.Join(tmp, made)); err == nil {
					t.Errorf("%v (kaikid %v) made %s", args, daemon, made)
				}
			}
			return code, out
		}
		for _, tt := range tests {
			if code, out := check(tt.args); code != 0 || !strings.Contains(out, tt.want) {
				t.Errorf("%v (kaikid %v) = %d %q, want %q", tt.args, daemon, code, out, tt.want)
			}
		}
		for _, args := range refused {
			if code, out := check(args); code == 0 {
				t.Errorf("%v (kaikid %v) = 0 %q, want the refusal the real command gives", args, daemon, out)
			}
		}
		stop()
	}

	// After "--" it is part of the title.
	setupIsolatedEnv(t)
	var out bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"calendar", "add", "--day=" + day, "--", "try", "--dry-run"}, &out, &out); code != 0 || !strings.Contains(out.String(), "[ ] try --dry-run") || strings.Contains(out.String(), "would") {
		t.Errorf("add with -- = %d %q, want a task named after the flag", code, out.String())
	}
}
