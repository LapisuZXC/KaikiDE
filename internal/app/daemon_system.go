package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
)

const (
	// systemCheckInterval is how often kaikid asks systemd for failed units.
	systemCheckInterval = time.Minute
	systemCmdTimeout    = 10 * time.Second
	// pacmanLog changes with every update: a new mtime means .pacnew files
	// may have appeared, so /etc is walked again. No pacman hook is needed.
	pacmanLog = "/var/log/pacman.log"
	etcDir    = "/etc"
	// systemApp is the app key of kaikid's own notifications about problems.
	systemApp = "kaiki-system"
)

// unitName is what systemd accepts as a unit name, so a name from the
// socket or the command line can never become an option or a command.
var unitName = regexp.MustCompile(`^[A-Za-z0-9:_.@\\-]+\.[a-z]+$`)

// systemWatch holds the last report and the pacman log's mtime.
type systemWatch struct {
	mu      sync.Mutex
	report  syshealth.Report
	logTime time.Time
	started bool
}

func runSystemCmd(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, systemCmdTimeout)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output() //nolint:gosec // fixed tools; arguments validated by callers
}

// checkSystem looks again and announces what is new since the last look.
// The first look only records: problems there at start are on the tab.
func (d *daemonRuntime) checkSystem(ctx context.Context) syshealth.Report {
	failed, answered, _ := syshealth.FailedUnits(ctx, runSystemCmd)
	prev, next, first := d.system.update(failed, answered)
	units, pacnew := syshealth.NewProblems(prev, next)
	if !first {
		d.announceProblems(units, pacnew)
	}
	changed := len(units) > 0 || len(pacnew) > 0 || len(prev.Failed) != len(next.Failed) || len(prev.Pacnew) != len(next.Pacnew)
	if first || changed {
		d.publishEvent(protocol.TopicNotify, "system", next)
	}
	return next
}

// update records a new look and returns the previous report, the new one
// and whether this was the first look.
func (w *systemWatch) update(failed []syshealth.Unit, answered []string) (prev, next syshealth.Report, first bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	// A scope that did not answer this time keeps what it had, so a hiccup
	// does not announce its units again.
	for _, u := range w.report.Failed {
		if !slices.Contains(answered, u.Scope) {
			failed = append(failed, u)
		}
	}
	next = syshealth.Report{Failed: failed, Pacnew: w.report.Pacnew}
	if w.pacmanRan() {
		next.Pacnew = syshealth.FindPacnew(etcDir)
	}
	if next.Failed == nil {
		next.Failed = []syshealth.Unit{}
	}
	if next.Pacnew == nil {
		next.Pacnew = []syshealth.Pacnew{}
	}
	prev, first = w.report, !w.started
	w.report, w.started = next, true
	return prev, next, first
}

// pacmanRan reports whether pacman's log changed since the last look (or
// this is the first); the caller holds the lock.
func (w *systemWatch) pacmanRan() bool {
	info, err := os.Stat(pacmanLog)
	if err != nil {
		return !w.started
	}
	ran := !w.started || !info.ModTime().Equal(w.logTime)
	w.logTime = info.ModTime()
	return ran
}

func (d *daemonRuntime) announceProblems(units []syshealth.Unit, pacnew []syshealth.Pacnew) {
	for _, u := range units {
		body := u.Description
		if u.Scope == syshealth.ScopeUser {
			body += " (user unit)"
		}
		d.notifySvc.Notify(notify.Incoming{AppName: "System", DesktopEntry: systemApp, AppIcon: "dialog-warning", Summary: u.Name + " failed", Body: body, Urgency: notify.UrgencyNormal, ExpireMS: -1})
	}
	if len(pacnew) > 0 {
		paths := make([]string, 0, len(pacnew))
		for _, p := range pacnew {
			paths = append(paths, p.Path)
		}
		summary := "New .pacnew file"
		if len(pacnew) > 1 {
			summary = strconv.Itoa(len(pacnew)) + " new .pacnew files"
		}
		d.notifySvc.Notify(notify.Incoming{AppName: "System", DesktopEntry: systemApp, AppIcon: "system-software-update", Summary: summary, Body: strings.Join(paths, "\n"), Urgency: notify.UrgencyNormal, ExpireMS: -1})
	}
}

func (d *daemonRuntime) systemReport() syshealth.Report {
	d.system.mu.Lock()
	defer d.system.mu.Unlock()
	rep := syshealth.Report{Failed: append([]syshealth.Unit{}, d.system.report.Failed...), Pacnew: append([]syshealth.Pacnew{}, d.system.report.Pacnew...)}
	return rep
}

// runSystemWatch looks at start and then every minute.
func (d *daemonRuntime) runSystemWatch(ctx context.Context) {
	d.checkSystem(ctx)
	t := time.NewTicker(systemCheckInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.checkSystem(ctx)
		}
	}
}

// openTerminal runs `kaiki notify <args> --pager` in kitty, the terminal
// KaikiDE ships.
func openTerminal(stderr io.Writer, args ...string) error {
	kitty, err := exec.LookPath("kitty")
	if err != nil {
		return err
	}
	kaiki := kaikiBinary()
	argv := append([]string{"--class", "kaiki-terminal", kaiki, "notify"}, args...)
	cmd := exec.CommandContext(context.Background(), kitty, argv...) //nolint:gosec // fixed binaries; args validated by the handler
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			_, _ = fmt.Fprintf(stderr, "kaikid: terminal: %v\n", err)
		}
	}()
	return nil
}

// kaikiBinary finds kaiki beside kaikid, else on PATH.
func kaikiBinary() string {
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), "kaiki")
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			return beside
		}
	}
	if p, err := exec.LookPath("kaiki"); err == nil {
		return p
	}
	return "kaiki"
}

var errNotListed = errors.New("not in the System report")

type notifyTerminalParams struct {
	Show   *uint32 `json:"show"`
	Unit   string  `json:"unit"`
	Scope  string  `json:"scope"`
	Pacnew string  `json:"pacnew"`
}

// terminalArgs checks a request against what kaikid knows and returns the
// kaiki notify arguments for it.
func (d *daemonRuntime) terminalArgs(p notifyTerminalParams) ([]string, error) {
	rep := d.systemReport()
	switch {
	case p.Show != nil:
		for _, n := range d.notifySvc.State().History {
			if n.ID == *p.Show {
				return []string{"show", "--pager", strconv.FormatUint(uint64(n.ID), 10)}, nil
			}
		}
		return nil, fmt.Errorf("%w: notification %d", notify.ErrNotFound, *p.Show)
	case p.Unit != "":
		if !rep.Has(syshealth.Unit{Name: p.Unit, Scope: p.Scope}) {
			return nil, fmt.Errorf("%w: %s (%s)", errNotListed, p.Unit, p.Scope)
		}
		if p.Scope == syshealth.ScopeUser {
			return []string{"unit", "--user", "--pager", p.Unit}, nil
		}
		return []string{"unit", "--pager", p.Unit}, nil
	case p.Pacnew != "":
		if !rep.HasPacnew(p.Pacnew) {
			return nil, fmt.Errorf("%w: %s", errNotListed, p.Pacnew)
		}
		return []string{"pacnew", "--pager", p.Pacnew}, nil
	default:
		return nil, fmt.Errorf("%w: want show, unit or pacnew", errNotListed)
	}
}
