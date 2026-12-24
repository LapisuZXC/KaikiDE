package stack

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Service is a transient user unit.
type Service struct {
	Name     string
	MemoryMB int
	Dir      string
	Env      []string
	Command  []string
}

// Systemd is the user's service manager; tests replace it.
type Systemd interface {
	Active(ctx context.Context, unit string) bool
	Start(ctx context.Context, s Service) error
	Stop(ctx context.Context, unit string) error
	// Restart also reads changed unit files.
	Restart(ctx context.Context, unit string) error
	// Executable is the program a running unit runs, or "".
	Executable(ctx context.Context, unit string) string
}

// UserSystemd is the real one.
type UserSystemd struct{}

// Active implements Systemd.
func (UserSystemd) Active(ctx context.Context, unit string) bool {
	return command(ctx, "systemctl", "--user", "is-active", "--quiet", unit).Run() == nil
}

// Start implements Systemd.
func (UserSystemd) Start(ctx context.Context, s Service) error {
	args := []string{
		"--user", "--quiet", "--collect", "--unit=" + s.Name,
		"-p", fmt.Sprintf("MemoryMax=%dM", s.MemoryMB), "-p", "MemorySwapMax=0", "-p", "TimeoutStopSec=10",
	}
	if s.Dir != "" {
		args = append(args, "--working-directory="+s.Dir)
	}
	for _, e := range s.Env {
		args = append(args, "--setenv="+e)
	}
	return run(command(ctx, "systemd-run", append(append(args, "--"), s.Command...)...))
}

// Stop implements Systemd.
func (UserSystemd) Stop(ctx context.Context, unit string) error {
	return run(command(ctx, "systemctl", "--user", "stop", unit))
}

// Restart implements Systemd.
func (UserSystemd) Restart(ctx context.Context, unit string) error {
	if err := run(command(ctx, "systemctl", "--user", "daemon-reload")); err != nil {
		return err
	}
	// A unit that failed too often may not start again without this.
	_ = command(ctx, "systemctl", "--user", "reset-failed", unit).Run()
	return run(command(ctx, "systemctl", "--user", "restart", unit))
}

// Executable implements Systemd.
func (UserSystemd) Executable(ctx context.Context, unit string) string {
	out, err := command(ctx, "systemctl", "--user", "show", unit, "-p", "MainPID", "--value").Output()
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || convErr != nil || pid == 0 {
		return ""
	}
	path, _ := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	// The kernel adds this when the file was replaced by a newer build.
	return strings.TrimSuffix(path, " (deleted)")
}

// command keeps the terminal's Ctrl-C from the child: it goes to the whole
// process group, and would stop the systemctl that is cleaning up.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: a development tool that runs fixed programs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// run adds what the program printed to its error.
func run(cmd *exec.Cmd) error {
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", cmd.Args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
