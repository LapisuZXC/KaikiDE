// Package stack turns the monitoring of kaikid on and off: a kaikid built with
// metrics, and the programs that store and show them.
package stack

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"
)

var (
	errRefused = errors.New("not started")
	errDied    = errors.New("stopped by itself")
	errTimeout = errors.New("did not come up")
)

const (
	unitPrefix  = "kaiki-monitor-"
	sandboxUnit = unitPrefix + "kaikid"
	// stopTimeout bounds the way back, which no signal interrupts.
	stopTimeout = 60 * time.Second
)

// Modes of a monitored kaikid.
const (
	Off     = ""
	Live    = "live"
	Sandbox = "sandbox"
)

// Program is one of the programs next to kaikid.
type Program struct {
	Name    string
	Address string
	// Prepare downloads and configures it, and returns the unit to start.
	Prepare func(ctx context.Context) (Service, error)
	Ready   func(ctx context.Context) bool
}

// Deps is what the stack works on.
type Deps struct {
	Systemd  Systemd
	Repo     string // the checkout to build kaikid from
	Cache    string
	Runtime  string // $XDG_RUNTIME_DIR
	LiveUnit string // the desktop's kaikid
	Programs []Program
	Log      io.Writer

	// Build makes the monitored kaikid; CheckLive says why it may not replace
	// the running one; Answers is whether kaikid serves metrics; PortTaken and
	// FreeMemoryMB look at the machine.
	Build        func(ctx context.Context) error
	CheckLive    func(ctx context.Context, running string) error
	Answers      func(ctx context.Context) bool
	PortTaken    func(ctx context.Context, address string) bool
	FreeMemoryMB func() int
	Poll         time.Duration
	Patience     time.Duration
}

// Stack turns monitoring on and off.
type Stack struct{ Deps }

// New returns a stack.
func New(d Deps) *Stack { return &Stack{Deps: d} }

// MetricsSocket is where the monitored kaikid serves its metrics.
func (s *Stack) MetricsSocket() string {
	return filepath.Join(s.Runtime, "kaiki-monitor", "metrics.sock")
}

func (s *Stack) binary() string { return filepath.Join(s.Cache, "kaikid") }

// Mode says which kaikid is monitored.
func (s *Stack) Mode(ctx context.Context) string {
	// Either sign is enough, so a switch that was cut off halfway still counts.
	if _, err := os.Lstat(s.dropIn()); err == nil || s.Systemd.Executable(ctx, s.LiveUnit) == s.binary() {
		return Live
	}
	if s.Systemd.Active(ctx, sandboxUnit) {
		return Sandbox
	}
	return Off
}

// Running lists the programs that run, kaikid not included.
func (s *Stack) Running(ctx context.Context) []string {
	var out []string
	for _, p := range s.Programs {
		if s.Systemd.Active(ctx, unitPrefix+p.Name) {
			out = append(out, p.Name)
		}
	}
	return out
}

// Stopped names the programs that ended while others of them still run.
func (s *Stack) Stopped(ctx context.Context) []string {
	running := s.Running(ctx)
	if len(running) == 0 {
		return nil
	}
	var out []string
	for _, p := range s.Programs {
		if !slices.Contains(running, p.Name) {
			out = append(out, p.Name)
		}
	}
	return out
}

// Up starts whatever is missing, or nothing at all when a part fails.
func (s *Stack) Up(ctx context.Context, mode string) error {
	current := s.Mode(ctx)
	if current != Off && current != mode {
		return fmt.Errorf("%w: the %s kaikid is monitored already; turn that off first", errRefused, current)
	}
	if current == Off {
		// Known before the downloads, and asked again when it is time to switch.
		if err := s.checkKaikid(ctx, mode); err != nil {
			return err
		}
	}
	running := s.Running(ctx)
	missing := slices.DeleteFunc(slices.Clone(s.Programs), func(p Program) bool { return slices.Contains(running, p.Name) })
	if err := s.checkMachine(ctx, missing); err != nil {
		return err
	}
	return s.orUndo(ctx, func() error {
		// The desktop's kaikid is restarted last, once all else works.
		if err := s.startPrograms(ctx, missing); err != nil {
			return err
		}
		return s.StartKaikid(ctx, mode, "http://"+TracesAddress)
	})
}

func (s *Stack) checkMachine(ctx context.Context, missing []Program) error {
	const need = 1500
	if len(missing) == 0 {
		return nil
	}
	if free := s.FreeMemoryMB(); free < need {
		return fmt.Errorf("%w: %d MB of memory is free and the monitoring needs %d; `measure` works without it", errRefused, free, need)
	}
	for _, p := range missing {
		if s.PortTaken(ctx, p.Address) {
			return fmt.Errorf("%w: another program listens on %s; %s names another address", errRefused, p.Address, addressEnv(p.Name))
		}
	}
	return nil
}

func (s *Stack) startPrograms(ctx context.Context, programs []Program) error {
	services := make([]Service, len(programs))
	for i, p := range programs {
		var err error
		if services[i], err = p.Prepare(ctx); err != nil {
			return fmt.Errorf("prepare %s: %w", p.Name, err)
		}
	}
	for _, service := range services {
		if err := s.Systemd.Start(ctx, service); err != nil {
			return err
		}
	}
	for _, p := range programs {
		if err := s.wait(ctx, unitPrefix+p.Name, p.Ready); err != nil {
			return err
		}
	}
	return nil
}

// Down brings the installed kaikid back and stops everything else. It goes on
// after a failure, and ctx ending does not stop it.
func (s *Stack) Down(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	errs := []error{s.StopKaikid(ctx)}
	// Grafana first: Tempo waits for its readers to hang up.
	for _, name := range slices.Backward(s.Running(ctx)) {
		errs = append(errs, s.Systemd.Stop(ctx, unitPrefix+name))
	}
	return errors.Join(errs...)
}

// orUndo runs start and turns everything off when it fails.
func (s *Stack) orUndo(ctx context.Context, start func() error) error {
	err := start()
	if err == nil {
		return nil
	}
	_, _ = fmt.Fprintln(s.Log, "monitor: that failed; turning everything off again")
	return errors.Join(err, s.Down(ctx))
}

// wait returns once ready says so while unit runs. The unit is asked too, since
// another program on the same port would answer as well.
func (s *Stack) wait(ctx context.Context, unit string, ready func(context.Context) bool) error {
	ctx, cancel := context.WithTimeoutCause(ctx, s.Patience, errTimeout)
	defer cancel()
	tick := time.NewTicker(s.Poll)
	defer tick.Stop()
	for {
		if !s.Systemd.Active(ctx, unit) && ctx.Err() == nil {
			return fmt.Errorf("%s %w; see `journalctl --user -u %s`", unit, errDied, unit)
		}
		if ready(ctx) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: %w", unit, context.Cause(ctx))
		case <-tick.C:
		}
	}
}
