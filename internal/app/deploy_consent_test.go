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

func setupDeployConsentEnv(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, ".cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, ".local", "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, ".local", "share"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "run"))
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	return tmp
}

func runDeployWithInput(t *testing.T, input string, terminal bool, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	in := app.Input{Reader: strings.NewReader(input), Terminal: terminal}
	code := app.RunCLIWithInput(context.Background(), append([]string{"deploy", "apply", "--skip-systemd"}, args...), in, &stdout, &stderr)
	return code, stderr.String()
}

func TestDeployApplyRefusesWithoutConsentWhenNotInteractive(t *testing.T) {
	home := setupDeployConsentEnv(t)

	code, stderr := runDeployWithInput(t, "", false)
	if code != 2 || !strings.Contains(stderr, "--yes") {
		t.Errorf("non-interactive apply without --yes = (%d, %q), want exit 2 with a --yes hint", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "hypr", "hyprland.lua")); !os.IsNotExist(err) {
		t.Errorf("refused apply still wrote hyprland.lua (err=%v)", err)
	}
}

func TestDeployApplyAsksAndAbortsOnNo(t *testing.T) {
	home := setupDeployConsentEnv(t)

	code, stderr := runDeployWithInput(t, "n\n", true)
	if code != 1 || !strings.Contains(stderr, "Apply these changes?") || !strings.Contains(stderr, "hyprland.lua") {
		t.Errorf("declined apply = (%d, %q), want exit 1 after showing the plan and the question", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "hypr", "hyprland.lua")); !os.IsNotExist(err) {
		t.Errorf("declined apply still wrote hyprland.lua (err=%v)", err)
	}
}

func TestDeployApplyAppliesOnYesWithoutTouchingShell(t *testing.T) {
	home := setupDeployConsentEnv(t)

	code, stderr := runDeployWithInput(t, "y\n", true)
	if code != 0 {
		t.Fatalf("confirmed apply = (%d, %q), want 0", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "hypr", "hyprland.lua")); err != nil {
		t.Errorf("confirmed apply did not write hyprland.lua: %v", err)
	}
	for _, rc := range []string{".bashrc", ".bash_profile"} {
		if _, err := os.Stat(filepath.Join(home, rc)); !os.IsNotExist(err) {
			t.Errorf("default apply created %s (err=%v)", rc, err)
		}
	}
}

func TestDeployApplyWithAutostartFlag(t *testing.T) {
	home := setupDeployConsentEnv(t)

	code, stderr := runDeployWithInput(t, "", false, "--yes", "--with-autostart")
	if code != 0 {
		t.Fatalf("apply --yes --with-autostart = (%d, %q), want 0", code, stderr)
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(home, ".bash_profile")))
	if err != nil || !strings.Contains(string(raw), "# >>> kaiki uwsm >>>") {
		t.Errorf(".bash_profile = (%q, %v), want the autostart block", raw, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".bashrc")); !os.IsNotExist(err) {
		t.Errorf("--with-autostart alone created .bashrc (err=%v)", err)
	}
}

func TestDeployApplyPlanSaysBashProfileIsCreated(t *testing.T) {
	setupDeployConsentEnv(t)

	_, stderr := runDeployWithInput(t, "n\n", true, "--with-autostart")
	if !strings.Contains(stderr, ".bash_profile (new file") {
		t.Errorf("plan does not say .bash_profile is a new file:\n%s", stderr)
	}
}
