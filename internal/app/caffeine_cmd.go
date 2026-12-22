package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/LapisuZXC/KaikiDE/internal/power"
)

const caffeineUsage = "Usage: kaiki caffeine <status|toggle|on|off>"

func runCaffeine(_ context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, caffeineUsage)
		_, _ = fmt.Fprintln(stdout, "\nCaffeine mode keeps the screen awake: no idle lock, blanking or suspend.")
		_, _ = fmt.Fprintln(stdout, "Waybar's coffee cup (the battery module) toggles it on click.")
		return 0
	}
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, caffeineUsage)
		return 2
	}
	c, err := newCaffeine()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki caffeine: %v\n", err)
		return 1
	}
	switch args[0] {
	case "status":
	case "toggle":
		_, err = c.Toggle()
	case "on":
		err = c.Set(true)
	case "off":
		err = c.Set(false)
	default:
		_, _ = fmt.Fprintln(stderr, caffeineUsage)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki caffeine: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, onOff(c.Active()))
	return 0
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func newCaffeine() (*power.Caffeine, error) {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return nil, power.ErrNoRuntimeDir
	}
	return &power.Caffeine{
		StateFile: filepath.Join(runtime, "kaiki-caffeine.pid"),
		ProcDir:   "/proc",
		Start:     startInhibitHolder,
		// The holder leads its own process group (Setsid): signal the group, or its
		// child `sleep` would outlive it.
		Kill:    func(pid int) error { return syscall.Kill(-pid, syscall.SIGTERM) },
		Refresh: refreshWaybarBattery,
	}, nil
}

// sigRTMIN is glibc's SIGRTMIN, the base of Waybar's module "signal" numbers.
const sigRTMIN = 34

// refreshWaybarBattery makes every Waybar rerun the battery module now.
func refreshWaybarBattery() {
	signalWaybar(power.WaybarSignal)
}

// signalWaybar makes every Waybar rerun the modules on signal n.
func signalWaybar(n int) {
	for _, pid := range power.PIDsByComm("/proc", "waybar") {
		_ = syscall.Kill(pid, syscall.Signal(sigRTMIN+n))
	}
}

// startInhibitHolder starts the systemd-inhibit holder in its own session, so it
// outlives the short-lived `kaiki caffeine` call that Waybar runs on click.
func startInhibitHolder() (int, error) {
	argv := power.HolderArgs()
	// Background: the holder must outlive this call, so no deadline may kill it.
	cmd := exec.CommandContext(context.Background(), argv[0], argv[1:]...) //nolint:gosec // fixed argv
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	// Reap the holder when it exits during this process's lifetime; otherwise it
	// is re-parented and reaped by init.
	go func() { _ = cmd.Wait() }()
	return pid, nil
}

// runWaybarBattery prints one module line; Waybar runs it on an interval and again
// right after a click (exec-on-event), so a toggle shows at once.
func runWaybarBattery(stdout, stderr io.Writer) int {
	b, err := power.ReadBattery(power.DefaultSupplyDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki waybar battery: %v\n", err)
	}
	active := false
	if c, err := newCaffeine(); err == nil {
		active = c.Active()
	}
	if err := writeJSONLine(stdout, power.WaybarModule(b, active)); err != nil {
		return 1
	}
	return 0
}
