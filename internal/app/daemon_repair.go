package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

const (
	// repairAction is the key of the Repair button on kaikid's notification.
	repairAction = "kaiki-repair"
	// repairUnit runs the repair outside kaikid's cgroup: it goes on when
	// kaikid restarts, its output is in the journal under this name, and
	// systemd refuses to start a second one.
	repairUnit = "kaiki-repair"
	// repairTimeout covers a build on a slow machine and a password window
	// that waits for the user to come back.
	repairTimeout = 6 * time.Hour
	// pacmanLock exists while pacman works: Qt may be new already and
	// Quickshell not yet, which is no fault.
	pacmanLock = "/var/lib/pacman/db.lck"
	// authAgents matches the programs that show polkit's password window.
	authAgents = "polkit.*agent|policykit.*agent|lxpolkit|mate-polkit"
)

var errNothingToRepair = errors.New("nothing that can be repaired here")

// repairScript finds repair.sh in lib/kaiki beside the bin directory kaikid is
// in, for the package and for make install; empty when it is not installed.
func repairScript() string {
	if path := os.Getenv("KAIKI_REPAIR_SCRIPT"); path != "" {
		return path
	}
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	path := filepath.Join(filepath.Dir(self), "..", "lib", "kaiki", "repair.sh")
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return ""
	}
	return path
}

// findBroken asks the repair script when an update may have broken something:
// at start, after pacman, and while something is broken, to see it repaired by
// hand. Otherwise, and when the script fails, it is the previous answer.
func (d *daemonRuntime) findBroken(ctx context.Context, prev []syshealth.Broken, due bool) []syshealth.Broken {
	w := &d.system
	w.brokenDue = w.brokenDue || due || len(prev) > 0
	script := repairScript()
	if script == "" || !w.brokenDue {
		return prev
	}
	if _, err := os.Stat(pacmanLock); err == nil {
		return prev
	}
	found, err := syshealth.FindBroken(ctx, runSystemCmd, script, kaikiBinary())
	w.brokenLog.once(d.stderr, err)
	if err != nil {
		return prev
	}
	w.brokenDue = false
	return found
}

// announceBroken also speaks of what was broken before kaikid started: most
// updates end with a restart, and there is something to do about it.
func (d *daemonRuntime) announceBroken(broken []syshealth.Broken) {
	if len(broken) == 0 {
		return
	}
	lines := make([]string, 0, len(broken))
	var actions []notify.Action
	for _, b := range broken {
		line := b.Problem
		if b.Manual {
			line += ": " + b.Plan
		} else {
			actions = []notify.Action{{ID: repairAction, Label: "Repair"}}
		}
		lines = append(lines, line)
	}
	d.notifySystem("dialog-warning", "An update broke a part of KaikiDE", strings.Join(lines, "\n"), sound.EventError, actions...)
}

// requestRepair starts the repair of everything the script can repair. It does
// not wait: the Repair button calls it with the notification service locked.
func (d *daemonRuntime) requestRepair() error {
	w := &d.system
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.report.Repairing {
		return nil
	}
	names := w.report.Repairable()
	if len(names) == 0 {
		return errNothingToRepair
	}
	select {
	case w.repairs <- names:
		w.report.Repairing = true
	default: // one is waiting already
	}
	return nil
}

func (d *daemonRuntime) runRepairs(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case names := <-d.system.repairs:
			d.publishEvent(protocol.TopicNotify, "system", d.systemReport())
			d.repair(ctx, names)
		}
	}
}

func (d *daemonRuntime) repair(ctx context.Context, names []string) {
	script := repairScript()
	if _, err := runSystemCmd(ctx, "pgrep", "-u", strconv.Itoa(os.Getuid()), "-f", authAgents); err != nil {
		// Nothing would show the password window: a terminal can ask.
		d.endRepair()
		argv := append([]string{"kitty", "--class", "kaiki-terminal", "--hold", "env", "KAIKI_BIN=" + kaikiBinary(), script}, names...)
		if err := startDetached(d.stderr, argv); err != nil {
			d.notifySystem("dialog-error", "KaikiDE was not repaired", "No terminal could be opened. Run: "+script, sound.EventError)
		}
		d.checkSystem(ctx, false)
		return
	}

	err := runRepairUnit(ctx, script, names)
	d.endRepair()
	if ctx.Err() != nil {
		return // kaikid stops; the unit goes on without it
	}
	d.checkSystem(ctx, false)
	if err != nil {
		d.notifySystem("dialog-error", "KaikiDE was not repaired", "Why: journalctl --user -u "+repairUnit, sound.EventError,
			notify.Action{ID: repairAction, Label: "Try again"})
		return
	}
	d.notifySystem("emblem-default", "KaikiDE is repaired", "If window animations are still plain, log out and in.", "")
}

func (d *daemonRuntime) endRepair() {
	d.system.mu.Lock()
	d.system.report.Repairing = false
	rep := d.system.report
	d.system.mu.Unlock()
	// checkSystem publishes only what changes in its own look.
	d.publishEvent(protocol.TopicNotify, "system", rep)
}

func runRepairUnit(ctx context.Context, script string, names []string) error {
	ctx, cancel := context.WithTimeout(ctx, repairTimeout)
	defer cancel()
	ctx, op := trace.Start(ctx, "exec", "repair")
	args := []string{"--user", "--unit=" + repairUnit, "--collect", "--wait", "--quiet", "--setenv=KAIKI_BIN=" + kaikiBinary()}
	// The user manager may have an older idea of the session than kaikid.
	for _, name := range []string{"PATH", "HYPRLAND_INSTANCE_SIGNATURE", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		if value, ok := os.LookupEnv(name); ok {
			args = append(args, "--setenv="+name+"="+value)
		}
	}
	args = append(append(args, script, "--yes"), names...)
	err := exec.CommandContext(ctx, "systemd-run", args...).Run() //nolint:gosec // our own script, and names FindBroken checked
	op.End(err)
	return err
}
