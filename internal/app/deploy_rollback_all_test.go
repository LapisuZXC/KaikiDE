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

func runRollback(t *testing.T, input string, terminal bool, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	in := app.Input{Reader: strings.NewReader(input), Terminal: terminal}
	code := app.RunCLIWithInput(context.Background(), append([]string{"deploy", "rollback"}, args...), in, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestDeployRollbackAllAsksFirst(t *testing.T) {
	home := setupDeployConsentEnv(t)
	hyprland := filepath.Join(home, ".config", "hypr", "hyprland.lua")
	kitty := filepath.Join(home, ".config", "kitty", "kitty.conf")
	for range 2 {
		if code, stderr := runDeployWithInput(t, "", false, "--yes"); code != 0 {
			t.Fatalf("apply = (%d, %q)", code, stderr)
		}
	}
	if err := os.WriteFile(kitty, []byte("edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if code, _, stderr := runRollback(t, "", false, "--all"); code != 2 || !strings.Contains(stderr, "--yes") {
		t.Errorf("--all outside a terminal = (%d, %q), want exit 2 with a --yes hint", code, stderr)
	}
	if code, _, stderr := runRollback(t, "", false, "--all", "--snapshot=x"); code != 2 {
		t.Errorf("--all --snapshot = (%d, %q), want exit 2", code, stderr)
	}
	code, stdout, _ := runRollback(t, "", false, "--all", "--dry-run")
	if code != 0 || !strings.Contains(stdout, hyprland) || !strings.Contains(stdout, "would-remove") {
		t.Errorf("--all --dry-run = (%d, %q), want the plan", code, stdout)
	}
	code, _, stderr := runRollback(t, "n\n", true, "--all")
	if code != 1 || !strings.Contains(stderr, hyprland) || !strings.Contains(stderr, "nothing changed") {
		t.Errorf("declined --all = (%d, %q), want exit 1 after the plan", code, stderr)
	}
	if _, err := os.Stat(hyprland); err != nil {
		t.Fatalf("hyprland.lua is gone before the user agreed: %v", err)
	}

	code, stdout, stderr = runRollback(t, "y\n", true, "--all")
	if code != 0 || !strings.Contains(stdout, "[kept") || !strings.Contains(stdout, kitty) {
		t.Errorf("--all = (%d, %q, %q), want exit 0 and kitty.conf named as kept", code, stdout, stderr)
	}
	if _, err := os.Stat(hyprland); !os.IsNotExist(err) {
		t.Errorf("--all left hyprland.lua (err=%v)", err)
	}
	if _, err := os.Stat(kitty); err != nil {
		t.Errorf("--all removed the edited kitty.conf: %v", err)
	}
}

// The settings a pack puts in ~/.config/kaiki are in no write ledger, so the
// CLI records them in the snapshot.
func TestDeployRollbackAllRemovesPackSettings(t *testing.T) {
	home := setupDeployConsentEnv(t)
	pack := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pack, "wm"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"pack.json": `{"version": 1, "name": "p"}`, "wm/anim.json": "{}\n"} {
		if err := os.WriteFile(filepath.Join(pack, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if code := app.RunCLIWithInput(context.Background(), []string{"pack", "apply", "--yes", pack}, app.Input{Reader: strings.NewReader("")}, &out, &out); code != 0 {
		t.Fatalf("pack apply = %d: %s", code, out.String())
	}
	if code, stdout, stderr := runRollback(t, "", false, "--all", "--yes"); code != 0 {
		t.Fatalf("rollback --all = (%d, %q, %q)", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "kaiki", "anim.json")); !os.IsNotExist(err) {
		t.Errorf("--all left the pack's anim.json (err=%v)", err)
	}
}
