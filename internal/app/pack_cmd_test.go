package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestRunCLIPackExportAndApplyEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	srcHome := filepath.Join(tmp, "src")
	dstHome := filepath.Join(tmp, "dst")
	for _, d := range []string{srcHome, dstHome} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	// Populate source HOME with portable config files and a machine-local local.yaml.
	mustWriteAppFile(t, filepath.Join(srcHome, ".config", "kaiki", "themes", "yomi.json"), `{"id":"yomi"}`+"\n")
	mustWriteAppFile(t, filepath.Join(srcHome, ".config", "kaiki", "targets.yaml"), "targets: []\n")
	mustWriteAppFile(t, filepath.Join(srcHome, ".config", "hypr", "user.lua"), "-- custom\n")
	mustWriteAppFile(t, filepath.Join(srcHome, ".config", "kaiki", "pkg_user.lst"), "ripgrep\n")
	mustWriteAppFile(t, filepath.Join(srcHome, ".config", "kaiki", "local.yaml"), "monitors: [SRC]\n")

	t.Setenv("HOME", srcHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(srcHome, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(srcHome, ".local", "share"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(srcHome, ".cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(srcHome, ".local", "state"))

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"pack", "--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Usage: kaiki pack") {
		t.Fatalf("pack --help = (%d, %q, %q)", code, stdout.String(), stderr.String())
	}

	outArchive := filepath.Join(tmp, "cli-test.kaiki-pack.tar.gz")
	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"pack", "--json", "export", "--name=cli-test", outArchive}, &stdout, &stderr); code != 0 {
		t.Fatalf("pack export failed (%d): %q", code, stderr.String())
	}
	var expRep deploy.PackExportReport
	if err := json.Unmarshal(stdout.Bytes(), &expRep); err != nil {
		t.Fatalf("decode export report: %v", err)
	}
	if !expRep.Archive || expRep.Name != "cli-test" || slices.Contains(expRep.Paths, "local.yaml") {
		t.Errorf("unexpected export report: %+v", expRep)
	}

	// Switch env to destination HOME with its own local.yaml.
	t.Setenv("HOME", dstHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dstHome, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dstHome, ".local", "share"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dstHome, ".cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dstHome, ".local", "state"))
	origDstLocal := "monitors: [DST-KEEP]\n"
	mustWriteAppFile(t, filepath.Join(dstHome, ".config", "kaiki", "local.yaml"), origDstLocal)

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"pack", "--json", "apply", "--dry-run", "--only=themes,apps", outArchive}, &stdout, &stderr); code != 0 {
		t.Fatalf("pack apply --dry-run failed (%d): %q", code, stderr.String())
	}
	var dryRep deploy.PackReport
	if err := json.Unmarshal(stdout.Bytes(), &dryRep); err != nil || !dryRep.DryRun || !slices.Equal(dryRep.Modules, []string{"themes", "apps"}) {
		t.Fatalf("unexpected dry-run apply report: (%+v, %v)", dryRep, err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"pack", "--json", "apply", "--yes", outArchive}, &stdout, &stderr); code != 0 {
		t.Fatalf("pack apply failed (%d): %q", code, stderr.String())
	}
	rawLocal, err := os.ReadFile(filepath.Clean(filepath.Join(dstHome, ".config", "kaiki", "local.yaml")))
	if err != nil || string(rawLocal) != origDstLocal {
		t.Errorf("dst local.yaml after apply = (%q, %v), want %q", string(rawLocal), err, origDstLocal)
	}

	for _, args := range [][]string{
		{"pack", "apply", "--only=bogus", outArchive},
		{"pack", "apply", filepath.Join(tmp, "missing.tar.gz")},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("%v exit code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

func mustWriteAppFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil { // #nosec G703 -- a path of the test's own
		t.Fatal(err)
	}
}
