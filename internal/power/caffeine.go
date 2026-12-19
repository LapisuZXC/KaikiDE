package power

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Sentinel errors for caffeine mode.
var (
	// ErrHolderExited means the inhibitor holder died right after it started.
	ErrHolderExited = errors.New("power: the idle inhibitor exited right after it started")
	// ErrNoRuntimeDir means $XDG_RUNTIME_DIR is unset, so there is nowhere to keep the holder's pid.
	ErrNoRuntimeDir = errors.New("power: XDG_RUNTIME_DIR is not set")
)

const (
	holderBinary = "systemd-inhibit"
	holderWho    = "--who=KaikiDE"
)

// HolderArgs is the argv of the process that holds a systemd idle inhibitor for
// as long as it runs; hypridle honors such locks (ignore_systemd_inhibit defaults
// to false). Unlike Waybar's idle_inhibitor module it needs no visible surface, so
// any button can toggle it.
func HolderArgs() []string {
	return []string{holderBinary, "--what=idle", holderWho, "--why=Caffeine mode", "--mode=block", "sleep", "infinity"}
}

// Caffeine toggles caffeine mode by starting and stopping one holder process,
// whose pid lives in StateFile.
type Caffeine struct {
	// StateFile records the holder's pid, under $XDG_RUNTIME_DIR so it dies with the session.
	StateFile string
	// ProcDir is /proc; the holder is recognized by its command line.
	ProcDir string
	// Start launches a detached holder and returns its pid.
	Start func() (int, error)
	// Kill stops the holder.
	Kill func(pid int) error
	// Refresh, when set, runs after caffeine mode actually changes, so the bar's cup
	// updates at once even when the toggle came from a keybind or a terminal.
	Refresh func()
	// PollStep is how often Set(true) checks that the holder came up (default 20ms).
	PollStep time.Duration
}

// Active reports whether the recorded holder is still running.
func (c *Caffeine) Active() bool {
	_, ok := c.holder()
	return ok
}

// Toggle flips caffeine mode and returns the new state.
func (c *Caffeine) Toggle() (bool, error) {
	on := !c.Active()
	return on, c.Set(on)
}

// Set turns caffeine mode on or off; it is a no-op when already in that state.
func (c *Caffeine) Set(on bool) error {
	pid, running := c.holder()
	if on == running {
		if !on {
			return c.clearState() // drop a stale pid file
		}
		return nil
	}
	var err error
	if on {
		err = c.start()
	} else {
		err = c.Kill(pid)
		if err == nil {
			err = c.clearState()
		} else {
			err = fmt.Errorf("power: stop the idle inhibitor: %w", err)
		}
	}
	if err == nil && c.Refresh != nil {
		c.Refresh()
	}
	return err
}

func (c *Caffeine) clearState() error {
	if err := os.Remove(c.StateFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("power: %w", err)
	}
	return nil
}

// WaybarSignal is the module's "signal" in the default config: Waybar reruns the
// battery module on SIGRTMIN+WaybarSignal.
const WaybarSignal = 10

// PIDsByComm lists the processes under procDir whose comm is name.
func PIDsByComm(procDir, name string) []int {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 || !e.IsDir() {
			continue
		}
		if comm, err := readUnder(procDir, filepath.Join(e.Name(), "comm")); err == nil && strings.TrimSpace(string(comm)) == name {
			pids = append(pids, pid)
		}
	}
	return pids
}

func (c *Caffeine) start() error {
	pid, err := c.Start()
	if err != nil {
		return fmt.Errorf("power: start the idle inhibitor: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(c.StateFile), 0o700); err != nil {
		return fmt.Errorf("power: %w", err)
	}
	if err := os.WriteFile(c.StateFile, []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		return fmt.Errorf("power: %w", err)
	}
	return c.waitForHolder()
}

// waitForHolder gives a fresh holder a moment to show up under /proc: right after
// the start its command line can still be the parent's, and the next status read
// (Waybar's refresh after the click) must already see it.
func (c *Caffeine) waitForHolder() error {
	step := c.PollStep
	if step <= 0 {
		step = 20 * time.Millisecond
	}
	for range 50 {
		if c.Active() {
			return nil
		}
		time.Sleep(step)
	}
	return ErrHolderExited
}

// holder returns the recorded pid when it still belongs to our inhibitor. A pid
// the kernel has reused for another process is never reported, so it is never killed.
func (c *Caffeine) holder() (int, bool) {
	b, err := os.ReadFile(c.StateFile)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	cmdline, err := readUnder(c.ProcDir, filepath.Join(strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return 0, false
	}
	args := strings.Split(strings.TrimRight(string(cmdline), "\x00"), "\x00")
	if len(args) == 0 || filepath.Base(args[0]) != holderBinary {
		return 0, false
	}
	for _, a := range args {
		if a == holderWho {
			return pid, true
		}
	}
	return 0, false
}
