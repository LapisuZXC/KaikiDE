package app_test

import (
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func TestWineCommand(t *testing.T) {
	setupDeployConsentEnv(t)
	for _, tc := range []struct {
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{[]string{"--json", "status"}, 0, `"state": "none"`, ""},
		{[]string{"status"}, 0, "kaiki wine setup", ""},
		{[]string{"reset", "--dry-run"}, 0, "there is no", ""},
		{[]string{"driver"}, 2, "", "Usage:"},
		{[]string{"driver", "mac"}, 1, "", "wayland or x11"},
		{[]string{"driver", "x11"}, 1, "", "kaiki wine setup"},
		{[]string{"setup", "now"}, 2, "", "Usage:"},
		{[]string{"install"}, 2, "", "unknown subcommand"},
	} {
		var stdout, stderr bytes.Buffer
		code := app.RunCLI(t.Context(), append([]string{"wine"}, tc.args...), &stdout, &stderr)
		if code != tc.code || !strings.Contains(stdout.String(), tc.stdout) || !strings.Contains(stderr.String(), tc.stderr) {
			t.Errorf("wine %q = %d, %q, %q; want %d, %q, %q", tc.args, code, stdout.String(), stderr.String(), tc.code, tc.stdout, tc.stderr)
		}
	}
}

// winePrefix makes the ~/.wine of a finished setup, and a wine that notes its calls.
func winePrefix(t *testing.T, home, mark string) (calls string) {
	t.Helper()
	prefix, bin := filepath.Join(home, ".wine"), filepath.Join(home, "bin")
	calls = filepath.Join(home, "calls")
	for _, dir := range []string{prefix, bin} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(prefix, "kaiki.json"): mark,
		filepath.Join(prefix, "user.reg"):   "[Control Panel\\\\Desktop] 1\n\"LogPixels\"=dword:00000060\n",
	}
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, script := range map[string]string{
		"wine":       "#!/bin/sh\necho \"$*\" >>'" + calls + "'\n",
		"wineboot":   "#!/bin/sh\n",
		"wineserver": "#!/bin/sh\n[ \"$1\" != -k0 ]\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil { //nolint:gosec // a stub program has to be executable
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return calls
}

func TestWineSetupInASessionMatchesTheMonitor(t *testing.T) {
	home := setupDeployConsentEnv(t)
	calls := winePrefix(t, home, `{"state":"ready"}`)
	run := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", run)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "sig")
	dir := filepath.Join(run, "hypr", "sig")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "unix", filepath.Join(dir, ".socket.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = io.ReadAll(conn)
		_, _ = io.WriteString(conn, `[{"name":"A","scale":1,"focused":false},{"name":"B","scale":1.5,"focused":true}]`)
	}()

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(t.Context(), []string{"wine", "status"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "at the next login") {
		t.Errorf("status = %d, %q, want the DPI to be pending", code, stdout.String())
	}
	if code := app.RunCLI(t.Context(), []string{"wine", "setup"}, &stdout, &stderr); code != 0 {
		t.Fatalf("setup = %d, %q", code, stderr.String())
	}
	raw, err := os.ReadFile(filepath.Clean(calls))
	if err != nil || !strings.Contains(string(raw), "LogPixels /t REG_DWORD /d 144 /f") {
		t.Errorf("wine calls = %q, %v, want DPI 144 of the focused monitor", raw, err)
	}
}

func TestHealthNamesAnUnfinishedWine(t *testing.T) {
	home := setupDeployConsentEnv(t)
	health := func() string {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(t.Context(), []string{"diag", "health"}, &stdout, &stderr); code != 0 {
			t.Fatalf("health = %d, %q", code, stderr.String())
		}
		return stdout.String()
	}
	if out := health(); strings.Contains(out, "wine setup") {
		t.Errorf("health without Wine complains:\n%s", out)
	}
	winePrefix(t, home, `{"state":"pending"}`)
	if out := health(); !strings.Contains(out, "[WARN] Wine is not set up to the end; run: kaiki wine setup") {
		t.Errorf("health does not name the unfinished setup:\n%s", out)
	}
}
