package stack

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// dropIn lies in the runtime directory, so a reboot always brings the
// installed kaikid back.
func (s *Stack) dropIn() string {
	return filepath.Join(s.Runtime, "systemd", "user", s.LiveUnit+".d", "zz-kaiki-monitor.conf")
}

// StartKaikid builds and starts a monitored kaikid, unless one runs. An empty
// traces address sends no traces.
func (s *Stack) StartKaikid(ctx context.Context, mode, traces string) error {
	if s.Mode(ctx) != Off {
		return nil
	}
	if err := s.checkKaikid(ctx, mode); err != nil {
		return err
	}
	if err := s.Build(ctx); err != nil {
		return err
	}
	env := []string{"KAIKI_METRICS_SOCKET=" + s.MetricsSocket()}
	if traces != "" {
		env = append(env, "KAIKI_TRACE_ENDPOINT="+traces)
	}
	start, unit := s.startSandbox, sandboxUnit
	if mode == Live {
		start, unit = s.switchLive, s.LiveUnit
	}
	err := start(ctx, env)
	if err == nil {
		err = s.wait(ctx, unit, s.Answers)
	}
	if err != nil {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
		defer cancel()
		return errors.Join(err, s.StopKaikid(stopCtx))
	}
	return nil
}

func (s *Stack) checkKaikid(ctx context.Context, mode string) error {
	if mode != Live {
		return nil
	}
	running := s.Systemd.Executable(ctx, s.LiveUnit)
	if running == "" {
		return fmt.Errorf("%w: %s does not run", errRefused, s.LiveUnit)
	}
	return s.CheckLive(ctx, running)
}

func (s *Stack) switchLive(ctx context.Context, env []string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "[Service]\nExecStart=\nExecStart=%s\n", quoteUnit(s.binary()))
	for _, e := range env {
		fmt.Fprintf(&b, "Environment=%s\n", quoteUnit(e))
	}
	if err := os.MkdirAll(filepath.Dir(s.dropIn()), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(s.dropIn(), []byte(b.String()), 0o600); err != nil {
		return err
	}
	return s.Systemd.Restart(ctx, s.LiveUnit)
}

// quoteUnit writes a value so that systemd reads it back unchanged.
func quoteUnit(v string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(v) + `"`
}

// StopKaikid ends the monitoring of kaikid, whichever one it is.
func (s *Stack) StopKaikid(ctx context.Context) error {
	var errs []error
	if s.Mode(ctx) == Live {
		if err := os.Remove(s.dropIn()); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
		_ = os.Remove(filepath.Dir(s.dropIn())) // stays when it holds something else
		errs = append(errs, s.Systemd.Restart(ctx, s.LiveUnit))
	}
	if s.Systemd.Active(ctx, sandboxUnit) {
		errs = append(errs, s.Systemd.Stop(ctx, sandboxUnit))
	}
	return errors.Join(errs...)
}

// SandboxSocket is kaikid's own socket in the sandbox.
func (s *Stack) SandboxSocket() string { return filepath.Join(s.Cache, "sandbox", "run", "kaiki.sock") }

// startSandbox runs a kaikid with its own home and session bus, and with
// stand-ins for the programs a theme switch calls.
func (s *Stack) startSandbox(ctx context.Context, env []string) error {
	home := filepath.Join(s.Cache, "sandbox")
	if err := os.RemoveAll(home); err != nil {
		return err
	}
	for _, dir := range []string{"bin", "run"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
			return err
		}
	}
	for _, app := range []string{
		"kitty", "rofi", "waybar", "tmux", "nvim", "hyprctl", "hyprlock", "Hyprland", "gsettings", "fc-cache", "qt6ct", "systemctl",
	} {
		if err := os.Symlink("/usr/bin/true", filepath.Join(home, "bin", app)); err != nil {
			return err
		}
	}
	// `env -i` drops the display and the bus address the user manager passes on.
	argv := []string{
		"/usr/bin/env", "-i", "LANG=C.UTF-8", "HOME=" + home, "PATH=" + home + "/bin", "XDG_RUNTIME_DIR=" + home + "/run",
		"XDG_CONFIG_HOME=" + home + "/.config", "XDG_DATA_HOME=" + home + "/.local/share",
		"XDG_STATE_HOME=" + home + "/.local/state", "XDG_CACHE_HOME=" + home + "/.cache",
	}
	argv = append(argv, env...)
	argv = append(argv, "/usr/bin/dbus-run-session", "--dbus-daemon=/usr/bin/dbus-daemon", "--", s.binary())
	return s.Systemd.Start(ctx, Service{Name: sandboxUnit, MemoryMB: 300, Dir: home, Command: argv})
}
