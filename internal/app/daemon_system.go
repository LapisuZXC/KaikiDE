package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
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

// unitFold is how many failed units get a notification each; more are
// folded into one, as after a resume when every network mount fails.
const unitFold = 3

// systemWatch holds the last report. check serialises whole looks, so a
// refresh and a tick cannot apply their results out of order; mu guards
// only the report, so readers never wait for a walk of /etc.
type systemWatch struct {
	check     sync.Mutex
	logTime   time.Time
	started   bool
	unitsLog  errLog
	brokenLog errLog
	announcer *syshealth.Announcer
	// brokenDue stays set until the repair script could be asked.
	brokenDue bool
	repairs   chan []string

	mu     sync.Mutex
	report syshealth.Report
}

func runSystemCmd(ctx context.Context, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, systemCmdTimeout)
	defer cancel()
	ctx, op := trace.Start(ctx, "exec", name)
	out, err := exec.CommandContext(ctx, name, args...).Output() //nolint:gosec // fixed tools; arguments validated by callers
	op.End(err)
	return out, err
}

// checkSystem looks again and announces what is new since the last look.
// force walks /etc even if pacman has not run (the tab's "check now").
func (d *daemonRuntime) checkSystem(ctx context.Context, force bool) syshealth.Report {
	w := &d.system
	w.check.Lock()
	defer w.check.Unlock()
	ctx, op := trace.Start(ctx, "job", "system-check")
	defer op.End(nil)

	failed, answered, err := syshealth.FailedUnits(ctx, runSystemCmd)
	w.unitsLog.once(d.stderr, err)
	prev := d.systemReport()
	var pacnew []syshealth.Pacnew
	_, walk := trace.Start(ctx, "system", "pacnew-files")
	look := w.pacmanRan() || force || !w.started
	if look {
		pacnew = syshealth.FindPacnew(etcDir)
	} else {
		pacnew = syshealth.StillThere(prev.Pacnew)
	}
	walk.End(nil)
	next := syshealth.Merge(prev, failed, answered, pacnew)
	next.Broken = d.findBroken(ctx, prev.Broken, look)
	w.mu.Lock()
	next.Repairing = w.report.Repairing // it can have started meanwhile
	w.report = next
	w.mu.Unlock()

	units, newPacnew := syshealth.NewProblems(prev, next)
	units = w.announcer.Units(freshOnly(units, failed), answered, time.Now())
	if !w.started {
		newPacnew = nil // there before kaikid: listed, not announced
	}
	w.started = true
	d.announceProblems(units, newPacnew)
	if !next.Repairing {
		d.announceBroken(syshealth.NewlyBroken(prev, next))
	}
	if !reportsEqual(prev, next) {
		d.publishEvent(protocol.TopicNotify, "system", next)
	}
	return next
}

// freshOnly keeps the new units systemd reported this time, not those
// carried over from a scope that did not answer.
func freshOnly(units, failed []syshealth.Unit) []syshealth.Unit {
	return slices.DeleteFunc(units, func(u syshealth.Unit) bool { return !slices.Contains(failed, u) })
}

func reportsEqual(a, b syshealth.Report) bool {
	samePath := func(x, y syshealth.Pacnew) bool { return x.Path == y.Path }
	return slices.Equal(a.Failed, b.Failed) && slices.EqualFunc(a.Pacnew, b.Pacnew, samePath) && slices.Equal(a.Unanswered, b.Unanswered) &&
		slices.Equal(a.Broken, b.Broken) && a.Repairing == b.Repairing
}

// errLog reports an error once, not every minute.
type errLog struct{ last string }

func (l *errLog) once(stderr io.Writer, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if msg != "" && msg != l.last {
		_, _ = fmt.Fprintf(stderr, "kaikid: system check: %v\n", err)
	}
	l.last = msg
}

// pacmanRan reports whether pacman's log changed since the last look.
func (w *systemWatch) pacmanRan() bool {
	info, err := os.Stat(pacmanLog)
	if err != nil {
		return false
	}
	ran := !info.ModTime().Equal(w.logTime)
	w.logTime = info.ModTime()
	return ran
}

// notifySystem sends kaikid's own notification. event is the sound it makes;
// empty means its urgency's.
func (d *daemonRuntime) notifySystem(icon, summary, body, event string, actions ...notify.Action) {
	d.notifySvc.Notify(notify.Incoming{AppName: "System", DesktopEntry: systemApp, AppIcon: icon, Summary: summary, Body: body, Urgency: notify.UrgencyNormal, ExpireMS: -1, SoundEvent: event, Actions: actions})
}

func (d *daemonRuntime) announceProblems(units []syshealth.Unit, pacnew []syshealth.Pacnew) {
	system := func(icon, summary, body, event string) { d.notifySystem(icon, summary, body, event) }
	if len(units) > unitFold {
		names := make([]string, 0, len(units))
		for _, u := range units {
			names = append(names, u.Name)
		}
		system("dialog-warning", strconv.Itoa(len(units))+" units failed", strings.Join(names, "\n"), sound.EventError)
	} else {
		for _, u := range units {
			body := u.Description
			if u.Scope == syshealth.ScopeUser {
				body += " (user unit)"
			}
			system("dialog-warning", u.Name+" failed", body, sound.EventError)
		}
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
		system("system-software-update", summary, strings.Join(paths, "\n"), "")
	}
}

func (d *daemonRuntime) systemReport() syshealth.Report {
	d.system.mu.Lock()
	defer d.system.mu.Unlock()
	return d.system.report
}

// runSystemWatch looks at start and then every minute.
func (d *daemonRuntime) runSystemWatch(ctx context.Context) {
	d.checkSystem(ctx, false)
	t := time.NewTicker(systemCheckInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.checkSystem(ctx, false)
		}
	}
}

// openTerminal runs `kaiki notify <args>` in kitty, the terminal KaikiDE
// ships, in a scope of its own when systemd-run is there: otherwise the
// window would live in kaikid's cgroup and close with every kaikid restart.
func openTerminal(stderr io.Writer, args ...string) error {
	if _, err := exec.LookPath("kitty"); err != nil {
		return err
	}
	return startDetached(stderr, append([]string{"kitty", "--class", "kaiki-terminal", kaikiBinary(), "notify"}, args...))
}

// kaikiBinary finds kaiki beside kaikid, else leaves it to PATH.
func kaikiBinary() string {
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), "kaiki")
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			return beside
		}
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
				return []string{"show", "--pager", "--", strconv.FormatUint(uint64(n.ID), 10)}, nil
			}
		}
		return nil, fmt.Errorf("%w: notification %d", notify.ErrNotFound, *p.Show)
	case p.Unit != "":
		if !rep.Has(syshealth.Unit{Name: p.Unit, Scope: p.Scope}) {
			return nil, fmt.Errorf("%w: %s (%s)", errNotListed, p.Unit, p.Scope)
		}
		if p.Scope == syshealth.ScopeUser {
			return []string{"unit", "--user", "--pager", "--", p.Unit}, nil
		}
		// "--": units such as -.mount start with a dash.
		return []string{"unit", "--pager", "--", p.Unit}, nil
	case p.Pacnew != "":
		if !rep.HasPacnew(p.Pacnew) {
			return nil, fmt.Errorf("%w: %s", errNotListed, p.Pacnew)
		}
		return []string{"pacnew", "--pager", "--", p.Pacnew}, nil
	default:
		return nil, fmt.Errorf("%w: want show, unit or pacnew", errNotListed)
	}
}
