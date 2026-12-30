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
	if !clipAutostart().Is(procStrings(pid, "cmdline")) {
		return false
	}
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
	hypr, _, _ := connectHyprFromEnv()
	if hypr == nil {
		return errNoRecorder
	}
	for _, command := range start.Commands {
		if err := hypr.Exec(ctx, command); err != nil {
			return fmt.Errorf("%w: %w", errNoRecorder, err)
		}
	}
	return nil
}

func (d *daemonRuntime) stopClips() {
	if err := stopClipRecorders(); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: features: %v\n", err)
	}
}

func (d *daemonRuntime) startClips() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := startClipRecorders(ctx); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: features: %v\n", err)
	}
}

// runClipGuard ends recorders that start after kaikid at a login with the
// clipboard off: from a script, say, which the generated Hyprland file does
// not see through.
func (d *daemonRuntime) runClipGuard(ctx context.Context) {
	for _, wait := range []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 40 * time.Second} {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		d.parts.mu.Lock()
		if !d.parts.parts[feature.Clipboard].on && len(clipRecorders()) > 0 {
			d.stopClips()
		}
		d.parts.mu.Unlock()
	}
}
