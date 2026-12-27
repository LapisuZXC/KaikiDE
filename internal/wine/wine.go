// Package wine prepares the Wine prefix ~/.wine, so that Windows programs open
// on a fresh install without setup dialogs. It owns only a prefix it created: one
// that was there before is never changed, because it holds the user's programs.
package wine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
)

// The states of the prefix.
const (
	StateNone    = "none"
	StateForeign = "foreign"
	StatePending = "pending"
	StateReady   = "ready"
)

// markerName is the file that says KaikiDE created the prefix. It lives inside
// the prefix, so it cannot outlive it or speak for another one.
const markerName = "kaiki.json"

var (
	// ErrNotInstalled reports missing packages.
	ErrNotInstalled = errors.New("not installed")
	// ErrForeign reports a prefix KaikiDE did not create.
	ErrForeign = errors.New("KaikiDE did not create this prefix and leaves it alone")
	// ErrNotSetUp reports that there is no finished prefix to change.
	ErrNotSetUp = errors.New("not set up; run: kaiki wine setup")
	// ErrRunning reports that Windows programs are using the prefix.
	ErrRunning = errors.New("a Windows program is running; close it first")
	// ErrDriver reports an unknown display driver.
	ErrDriver = errors.New("unknown display driver, want wayland or x11")
	// ErrStep reports a step that failed; the steps after it did not run.
	ErrStep = errors.New("step failed")
)

// Runner runs a command and returns its output.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

// Deps are the paths and adapters.
type Deps struct {
	Prefix  string // ~/.wine, the one Wine and a double click use by default
	DataDir string // /usr/share/wine, where the Mono and Gecko packages live
	NTSync  string // /dev/ntsync
	Runner  Runner
	// LookPath finds a program, like exec.LookPath.
	LookPath func(string) (string, error)
	Now      func() time.Time
}

// Service sets up, inspects and resets the prefix.
type Service struct{ deps Deps }

// New returns a Service.
func New(deps Deps) *Service { return &Service{deps: deps} }

// Step is one change. Command is empty for one KaikiDE makes itself.
type Step struct {
	Summary string   `json:"summary"`
	Command []string `json:"command,omitempty"`
	Done    bool     `json:"done"`

	run func(context.Context) error
}

// Report is the plan of a change, and after a run what was done.
type Report struct {
	Action string   `json:"action"`
	DryRun bool     `json:"dry_run"`
	Steps  []Step   `json:"steps"`
	Notes  []string `json:"notes,omitempty"`
}

// Status describes Wine and its prefix.
type Status struct {
	Installed bool     `json:"installed"`
	Missing   []string `json:"missing,omitempty"` // package names
	Prefix    string   `json:"prefix"`
	State     string   `json:"state"`
	Driver    string   `json:"driver,omitempty"` // Wine's order of display drivers
	DPI       int      `json:"dpi,omitempty"`
	// DPIPending says that the DPI has not been matched to a monitor yet.
	DPIPending bool `json:"dpi_pending,omitempty"`
	NTSync     bool `json:"ntsync"`
}

type marker struct {
	State string `json:"state"`
	// DPI is the value KaikiDE set last; another one in the registry is the user's.
	DPI int `json:"dpi,omitempty"`
}

// Status reads the state from the disk; it starts no Wine process.
func (s *Service) Status() Status {
	missing := s.missing()
	st := Status{Installed: len(missing) == 0, Missing: missing, Prefix: s.deps.Prefix, State: s.state()}
	if _, err := os.Stat(s.deps.NTSync); err == nil {
		st.NTSync = true
	}
	st.Driver, st.DPI = s.settings()
	st.DPIPending = st.State == StateReady && s.marker().DPI == 0
	return st
}

func (s *Service) state() string {
	if _, err := os.Stat(filepath.Join(s.deps.Prefix, markerName)); err == nil {
		if s.marker().State == StateReady {
			return StateReady
		}
		return StatePending
	}
	if _, err := os.Lstat(s.deps.Prefix); errors.Is(err, os.ErrNotExist) {
		return StateNone
	}
	// An empty directory holds nothing to protect; a setup that died before its
	// first write leaves one.
	if entries, err := os.ReadDir(s.deps.Prefix); err == nil && len(entries) == 0 {
		return StateNone
	}
	return StateForeign
}

// marker is empty when there is none or it cannot be read.
func (s *Service) marker() marker {
	var m marker
	raw, err := os.ReadFile(filepath.Join(s.deps.Prefix, markerName))
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return marker{}
	}
	return m
}

func (s *Service) missing() []string {
	var pkgs []string
	for _, program := range []string{"wine", "wineboot", "wineserver"} {
		if _, err := s.deps.LookPath(program); err != nil {
			pkgs = append(pkgs, "wine")
			break
		}
	}
	// Without these two Wine asks to download them, in a dialog nobody may see.
	for _, name := range []string{"mono", "gecko"} {
		if _, err := os.Stat(filepath.Join(s.deps.DataDir, name)); err != nil {
			pkgs = append(pkgs, "wine-"+name)
		}
	}
	return pkgs
}

// Setup creates the prefix. It can be repeated after a failure, and does
// nothing when the prefix is ready or belongs to the user.
func (s *Service) Setup(ctx context.Context, dryRun bool) (Report, error) {
	rep := Report{Action: "setup", DryRun: dryRun}
	switch s.state() {
	case StateReady:
		rep.Notes = []string{s.deps.Prefix + " is ready"}
		return rep, nil
	case StateForeign:
		rep.Notes = []string{s.deps.Prefix + " was there before KaikiDE; it is left as it is"}
		return rep, nil
	}
	if missing := s.missing(); len(missing) > 0 {
		names := strings.Join(missing, " ")
		return rep, fmt.Errorf("%s: %w; run: sudo pacman -S --needed %s", names, ErrNotInstalled, names)
	}
	rep.Steps = []Step{
		{Summary: "Create " + s.deps.Prefix, run: func(context.Context) error { return s.begin() }},
		s.wine("Fill it with Wine's files (about 450 MB)", "wineboot", "-u"),
		s.driverStep("wayland,x11"),
		s.fontStep(),
		s.saveStep(),
		{Summary: "Mark it as ready", run: func(context.Context) error { return s.finish() }},
	}
	return s.apply(ctx, rep)
}

// SetDriver chooses the display driver Windows programs try first.
func (s *Service) SetDriver(ctx context.Context, name string, dryRun bool) (Report, error) {
	rep := Report{Action: "driver", DryRun: dryRun}
	order, ok := map[string]string{"wayland": "wayland,x11", "x11": "x11,wayland"}[name]
	if !ok {
		return rep, fmt.Errorf("%q: %w", name, ErrDriver)
	}
	switch s.state() {
	case StateForeign:
		return rep, fmt.Errorf("%s: %w", s.deps.Prefix, ErrForeign)
	case StateNone, StatePending:
		return rep, fmt.Errorf("%s: %w", s.deps.Prefix, ErrNotSetUp)
	}
	rep.Steps = []Step{s.driverStep(order)}
	if s.running(ctx) {
		rep.Notes = []string{"programs that are open keep the driver they started with"}
	} else {
		rep.Steps = append(rep.Steps, s.saveStep())
	}
	return s.apply(ctx, rep)
}

// Reset moves the prefix aside. It never deletes: the prefix holds programs and
// their data.
func (s *Service) Reset(ctx context.Context, dryRun bool) (Report, error) {
	rep := Report{Action: "reset", DryRun: dryRun}
	switch s.state() {
	case StateForeign:
		return rep, fmt.Errorf("%s: %w", s.deps.Prefix, ErrForeign)
	case StateNone:
		rep.Notes = []string{"there is no " + s.deps.Prefix}
		return rep, nil
	}
	if s.running(ctx) {
		return rep, fmt.Errorf("%s: %w", s.deps.Prefix, ErrRunning)
	}
	aside := s.deps.Prefix + ".kaiki-" + s.deps.Now().Format("20060102-150405")
	rep.Steps = []Step{{
		Summary: "Move " + s.deps.Prefix + " to " + aside,
		run:     func(context.Context) error { return os.Rename(s.deps.Prefix, aside) },
	}}
	return s.apply(ctx, rep)
}

func (s *Service) apply(ctx context.Context, rep Report) (Report, error) {
	if rep.DryRun {
		return rep, nil
	}
	for i := range rep.Steps {
		if err := rep.Steps[i].run(ctx); err != nil {
			return rep, fmt.Errorf("%s: %w: %w", rep.Steps[i].Summary, ErrStep, err)
		}
		rep.Steps[i].Done = true
	}
	return rep, nil
}

func (s *Service) begin() error {
	if err := os.MkdirAll(s.deps.Prefix, 0o750); err != nil {
		return err
	}
	return s.mark(marker{State: StatePending})
}

// finish checks for the registry files, because wineboot can report success
// without having made a prefix.
func (s *Service) finish() error {
	for _, name := range []string{"system.reg", "user.reg"} {
		if _, err := os.Stat(filepath.Join(s.deps.Prefix, name)); err != nil {
			return err
		}
	}
	return s.mark(marker{State: StateReady})
}

func (s *Service) mark(m marker) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(s.deps.Prefix, markerName), append(raw, '\n'), 0o600)
}

func (s *Service) driverStep(order string) Step {
	return s.wine("Display drivers, in this order: "+order,
		"wine", "reg", "add", driversKey, "/v", "Graphics", "/t", "REG_SZ", "/d", order, "/f")
}

// saveStep waits for the end of Wine's server: Wine keeps the registry in memory
// and writes it then.
func (s *Service) saveStep() Step {
	return s.wine("Wait until Wine has saved it", "wineserver", "-w")
}

// wine is a step that runs one of Wine's programs on this prefix, whatever
// WINEPREFIX the caller's environment has.
func (s *Service) wine(summary string, args ...string) Step {
	command := s.command(args...)
	return Step{Summary: summary, Command: command, run: func(ctx context.Context) error {
		_, stderr, err := s.deps.Runner.Run(ctx, command[0], command[1:]...)
		if msg := strings.TrimSpace(stderr); err != nil && msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}}
}

func (s *Service) command(args ...string) []string {
	return append([]string{"env", "WINEPREFIX=" + s.deps.Prefix, "WINEDEBUG=-all"}, args...)
}

// running asks for the prefix's server; signal 0 only tests that it is there.
func (s *Service) running(ctx context.Context) bool {
	command := s.command("wineserver", "-k0")
	_, _, err := s.deps.Runner.Run(ctx, command[0], command[1:]...)
	return err == nil
}
