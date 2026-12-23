package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestRunCLIDeployStatusDryRunAndInvalidProfile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp+"/config")
	t.Setenv("XDG_CACHE_HOME", tmp+"/cache")
	t.Setenv("XDG_STATE_HOME", tmp+"/state")
	t.Setenv("XDG_DATA_HOME", tmp+"/data")
	t.Setenv("XDG_RUNTIME_DIR", tmp+"/run")

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"deploy", "--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Usage: kaiki deploy") {
		t.Fatalf("deploy --help = (%d, %q, %q)", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"deploy", "--json", "status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("deploy status failed (%d): %q", code, stderr.String())
	}
	var st deploy.StatusReport
	if err := json.Unmarshal(stdout.Bytes(), &st); err != nil || st.Configured {
		t.Errorf("unexpected status = (%+v, %v)", st, err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"deploy", "--json", "apply", "--dry-run", "--yes"}, &stdout, &stderr); code != 0 {
		t.Fatalf("deploy apply --dry-run failed (%d): %q", code, stderr.String())
	}
	var rep deploy.ApplyReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || !rep.DryRun || len(rep.Profiles) != 1 || rep.Profiles[0] != "base" {
		t.Errorf("unexpected apply dry-run = (%+v, %v)", rep, err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"deploy", "apply", "--profile=reading"}, &stdout, &stderr); code != 2 {
		t.Errorf("invalid profile code = %d, want 2", code)
	}

	// kaiki deploy pack applied a pack without showing a plan or asking, so it
	// is gone, with any arguments, and names the command that asks first.
	packDir := filepath.Join(tmp, "pack")
	if err := os.MkdirAll(filepath.Join(packDir, "hypr"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "hypr", "user.lua"), []byte("-- user override\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"deploy", "pack", packDir},
		{"deploy", "--json", "pack", "--dry-run", packDir},
		{"deploy", "pack", "--only=wm", packDir},
		{"deploy", "pack"},
		{"deploy", "pack", "--help"},
	} {
		stdout.Reset()
		stderr.Reset()
		code := app.RunCLI(context.Background(), args, &stdout, &stderr)
		want := "`kaiki deploy pack` was removed; use `kaiki pack apply <path>`"
		if code != 2 || !strings.Contains(stderr.String(), want) || stdout.Len() != 0 {
			t.Errorf("%v = (%d, %q, %q), want exit 2 and %q on stderr", args, code, stdout.String(), stderr.String(), want)
		}
	}
	if _, err := os.Stat(filepath.Join(tmp, "config", "hypr")); !os.IsNotExist(err) {
		t.Errorf("deploy pack wrote the pack (err=%v)", err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"deploy", "bogus"}, &stdout, &stderr); code != 2 || strings.Contains(stderr.String(), "|pack|") {
		t.Errorf("usage still offers pack: (%d, %q)", code, stderr.String())
	}
}
