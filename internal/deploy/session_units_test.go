package deploy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// An install from a TTY must not start kaikid: it would have no compositor in its
// environment, and the first session would then find it already running.
func TestApplyStartsUnitsOnlyInsideAGraphicalSession(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, wayland string
		target        bool
		want          string
	}{
		{"tty", "", false, "try-restart"},
		{"tty beside a uwsm session", "", true, "restart"},
		{"session without uwsm", "wayland-1", false, "restart"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			home, runtimeDir := t.TempDir(), t.TempDir()
			cfg := filepath.Join(home, ".config")
			mustWriteFile(t, filepath.Join(cfg, "systemd", "user", "kaikid.service"), "[Unit]\n")
			mustWriteFile(t, filepath.Join(runtimeDir, "bus"), "")
			runner := &fakeRunner{onRun: func(args []string) (string, string, error) {
				if slices.Contains(args, "is-active") && !tc.target {
					return "", "", errors.New("inactive")
				}
				return "", "", nil
			}}
			svc := deploy.New(deploy.Deps{
				HomeDir: home, ConfigDir: cfg, DataDir: filepath.Join(home, ".local", "share", "kaiki"),
				RuntimeDir: runtimeDir, WaylandDisplay: tc.wayland, Runner: runner,
				LookPath: func(bin string) (string, error) {
					if bin == "systemctl" {
						return "/usr/bin/systemctl", nil
					}
					return "", os.ErrNotExist
				},
			})
			if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true}); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			var verbs []string
			for _, c := range runner.calls {
				if slices.Contains(c, "kaikid.service") && strings.Contains(c[2], "restart") {
					verbs = append(verbs, c[2])
				}
			}
			if !slices.Equal(verbs, []string{tc.want}) {
				t.Errorf("restart verbs = %v, want [%s]; calls: %v", verbs, tc.want, runner.calls)
			}
		})
	}
}

// A kaikid that outlived the previous session still talks to that compositor.
func TestSessionStartRestartsALeftoverKaikid(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	cfg := filepath.Join(home, ".config")
	svc := deploy.New(deploy.Deps{HomeDir: home, ConfigDir: cfg, DataDir: filepath.Join(home, ".local", "share", "kaiki")})
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	lua := readStr(t, filepath.Join(cfg, "kaiki", "generated", "hypr-kaiki.lua"))
	imported := strings.Index(lua, "import-environment WAYLAND_DISPLAY HYPRLAND_INSTANCE_SIGNATURE")
	restarted := strings.Index(lua, "systemctl --user restart kaikid.service")
	if imported < 0 || restarted < imported {
		t.Errorf("session start must import the environment, then restart kaikid:\n%s", lua)
	}
}
