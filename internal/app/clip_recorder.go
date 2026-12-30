package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

// The clipboard history is recorded by programs Hyprland starts at login
// (wl-paste --watch cliphist store), not by kaikid, so that it is kept without
// kaikid too. kaikid only ends them when the clipboard goes off and has
// Hyprland start them when it is back; the generated Hyprland file skips them
// at a login in between.

// recorderPatience is how long a recorder has to end when asked to.
const recorderPatience = time.Second

var (
	errNoRecorder   = errors.New("the clipboard is not recorded before the next login")
	errStillRecords = errors.New("the clipboard is still recorded")
)

func clipAutostart() feature.Autostart {
	part, _ := feature.ByID(feature.Clipboard)
	return part.Autostart
}

// clipboardOff is partOff for a report, which has its own way to show a broken file.
func clipboardOff() bool {
	off, _ := featureStore().InForce()
	return slices.Contains(off, feature.Clipboard)
}

// clipRecorders are the running recorders of this user's history. One with
// another cache directory writes another history, as that of a kaiki run with
// a HOME of its own does, and is left alone.
func clipRecorders() []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var pids []int
	for _, entry := range entries {
		if pid, err := strconv.Atoi(entry.Name()); err == nil && recordsClips(pid) {
			pids = append(pids, pid)
		}
	}
	return pids
}

func recordsClips(pid int) bool {
	return clipAutostart().Is(procStrings(pid, "cmdline")) && sharesCache(pid)
}

// sharesCache reports whether a process has our cache directory, where
// cliphist keeps the history.
func sharesCache(pid int) bool {
	// The environment of another user's process cannot be read.
	env := procStrings(pid, "environ")
	return len(env) > 0 && cacheHome(func(key string) string { return lastEnv(env, key) }) == cacheHome(os.Getenv)
}

func procStrings(pid int, name string) []string {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), name)) // #nosec G304 -- a number and a fixed name below /proc
	if err != nil || len(raw) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
}

func lastEnv(env []string, key string) string {
	for _, line := range slices.Backward(env) {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return value
		}
	}
	return ""
}

func cacheHome(getenv func(string) string) string {
	if dir := getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Clean(dir)
	}
	return filepath.Join(getenv("HOME"), ".cache")
}

// stopClipRecorders ends the recorders and returns once they are gone.
func stopClipRecorders() error {
	signalRecorders(syscall.SIGTERM)
	for deadline := time.Now().Add(recorderPatience); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if len(clipRecorders()) == 0 {
			return nil
		}
	}
	signalRecorders(syscall.SIGKILL)
	time.Sleep(50 * time.Millisecond)
	if left := clipRecorders(); len(left) > 0 {
		return fmt.Errorf("%w by process %v", errStillRecords, left)
	}
	return nil
}

func signalRecorders(sig syscall.Signal) {
	for _, pid := range clipRecorders() {
		proc, err := os.FindProcess(pid)
		if err != nil {
			continue
		}
		// Asked again with the process held: its number may have gone to another.
		if recordsClips(pid) {
			_ = proc.Signal(sig)
		}
		_ = proc.Release()
	}
}

// startClipRecorders has Hyprland start the recorders, as at login, so they
// outlive kaikid. Running ones, by whatever command, are enough.
func startClipRecorders(ctx context.Context) error {
	if len(clipRecorders()) > 0 {
		return nil
	}
	start := clipAutostart()
	for _, bin := range []string{start.Program, start.Words[0]} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("the clipboard is not recorded: %w", err)
		}
	}
	hypr, runtimeDir, signature := connectHyprFromEnv()
	if hypr == nil || !recordsForUs(runtimeDir, signature) {
		return errNoRecorder
	}
	for _, command := range start.Commands {
		if err := hypr.Exec(ctx, command); err != nil {
			return fmt.Errorf("%w: %w", errNoRecorder, err)
		}
	}
	return nil
}

// recordsForUs reports whether what this Hyprland starts writes to our
// history. A kaiki with a HOME of its own may still have the session's
// Hyprland in its environment.
func recordsForUs(runtimeDir, signature string) bool {
	lock, err := os.ReadFile(filepath.Join(runtimeDir, "hypr", signature, "hyprland.lock")) // #nosec G304 -- Hyprland's own file
	if err != nil {
		return false
	}
	line, _, _ := strings.Cut(string(lock), "\n")
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	return err == nil && sharesCache(pid)
}

func (d *daemonRuntime) stopClips() error {
	select {
	case d.clipsStopped <- struct{}{}:
	default:
	}
	return stopClipRecorders()
}

func (d *daemonRuntime) startClips() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return startClipRecorders(ctx)
}

// clipGuardWaits are the pauses between the looks of runClipGuard.
func clipGuardWaits() []time.Duration {
	return []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 40 * time.Second}
}

// runClipGuard looks again for about a minute after the clipboard went off,
// which it also does when kaikid starts with it off. It ends recorders that
// come later: from a script at login, say, which the generated Hyprland file
// does not see through, or from something that starts them again.
func (d *daemonRuntime) runClipGuard(ctx context.Context) {
	var waits []time.Duration
	for {
		var next <-chan time.Time
		if len(waits) > 0 {
			next = time.After(waits[0])
		}
		select {
		case <-ctx.Done():
			return
		case <-d.clipsStopped:
			waits = clipGuardWaits()
		case <-next:
			waits = waits[1:]
			d.endLateRecorders()
		}
	}
}

func (d *daemonRuntime) endLateRecorders() {
	d.parts.mu.Lock()
	defer d.parts.mu.Unlock()
	if d.parts.parts[feature.Clipboard].on {
		return
	}
	if err := stopClipRecorders(); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: features: %v\n", err)
	}
}
