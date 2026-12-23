// Package login turns the SDDM login screen on and off. It is the only part of
// KaikiDE that changes the system outside the home directory after the package
// is installed, so it is a plan first: every step is one command the user can
// read, and Disable undoes what Enable did and nothing else.
package login

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/google/renameio/v2"
)

const (
	// DataDir holds what the greeter shows. The greeter runs as the user sddm
	// and cannot read a home directory.
	DataDir = "/var/lib/kaiki/login"

	themeName   = "kaiki"
	recordName  = "enabled.json"
	sddmUnit    = "sddm.service"
	sessionFile = "hyprland-uwsm.desktop"
)

var (
	// ErrRoot reports a run as root: the theme data would then belong to root,
	// and the theme could not be updated without sudo.
	ErrRoot = errors.New("run this as your own user, not as root; it calls sudo where it needs to")
	// ErrNotInstalled reports that a package the login screen needs is missing.
	ErrNotInstalled = errors.New("not installed")
	// ErrOtherDisplayManager reports that something else owns the login screen.
	ErrOtherDisplayManager = errors.New("another display manager is enabled")
	// ErrStep reports a step that failed; the steps after it did not run.
	ErrStep = errors.New("step failed")
)

// Runner runs a command and returns its output.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

// Deps are the system paths and adapters. Root is "/" outside tests.
type Deps struct {
	Root string
	// ConfigDir marks whose theme the screen shows: the same user with another
	// config directory (a test run, say) must not write to it.
	ConfigDir string
	UID       int
	Runner    Runner
	LookPath  func(string) (string, error)
}

// Service plans and runs the changes.
type Service struct{ deps Deps }

// New returns a Service.
func New(deps Deps) *Service {
	if deps.Root == "" {
		deps.Root = "/"
	}
	return &Service{deps: deps}
}

// Step is one privileged command.
type Step struct {
	Summary string   `json:"summary"`
	Command []string `json:"command"`
	Done    bool     `json:"done"`
}

// Report is the plan of a change, and after a run what was done.
type Report struct {
	Action string   `json:"action"`
	DryRun bool     `json:"dry_run"`
	Steps  []Step   `json:"steps"`
	Notes  []string `json:"notes,omitempty"`
}

// Status describes the login screen as the next boot will find it.
type Status struct {
	Enabled        bool     `json:"enabled"`
	DisplayManager string   `json:"display_manager"`
	Theme          string   `json:"theme"`
	DataDir        string   `json:"data_dir"`
	Notes          []string `json:"notes,omitempty"`
}

// record is what Enable leaves for Disable and for the theme target.
type record struct {
	ConfigDir   string `json:"config_dir"`
	EnabledSDDM bool   `json:"enabled_sddm"`
}

func (s *Service) path(abs string) string { return filepath.Join(s.deps.Root, abs) }

func (s *Service) confFile() string { return s.path("/etc/sddm.conf.d/kaiki.conf") }

func (s *Service) readRecord() (record, bool) {
	raw, err := os.ReadFile(filepath.Join(s.path(DataDir), recordName))
	if err != nil {
		return record{}, false
	}
	var r record
	if json.Unmarshal(raw, &r) != nil {
		return record{}, false
	}
	return r, true
}

// ActiveDataDir is where the theme goes, or "" when the login screen is off or
// shows the theme of another config directory.
func (s *Service) ActiveDataDir() string {
	r, ok := s.readRecord()
	if !ok || r.ConfigDir != s.deps.ConfigDir {
		return ""
	}
	return s.path(DataDir)
}

// displayManager is the enabled display manager's unit, or "".
func (s *Service) displayManager() string {
	dst, err := os.Readlink(s.path("/etc/systemd/system/display-manager.service"))
	if err != nil {
		return ""
	}
	return filepath.Base(dst)
}

func (s *Service) checkEnable() error {
	if s.deps.UID == 0 {
		return ErrRoot
	}
	if _, err := s.deps.LookPath("sddm"); err != nil {
		return fmt.Errorf("sddm is %w; install it with: sudo pacman -S --needed sddm", ErrNotInstalled)
	}
	for _, need := range []string{
		"/usr/share/sddm/themes/" + themeName + "/Main.qml",
		"/usr/share/kaiki/sddm.conf",
		"/usr/share/wayland-sessions/" + sessionFile,
	} {
		if _, err := os.Stat(s.path(need)); err != nil {
			return fmt.Errorf("%s is %w; install the kaiki-de package (./scripts/install.sh) and hyprland", need, ErrNotInstalled)
		}
	}
	if dm := s.displayManager(); dm != "" && dm != sddmUnit {
		return fmt.Errorf("%w: %s; turn it off first with: sudo systemctl disable %s", ErrOtherDisplayManager, dm, dm)
	}
	return nil
}

// Enable plans the login screen and, without dryRun, sets it up. SDDM is not
// started: it would take the screen from the running session.
func (s *Service) Enable(ctx context.Context, dryRun bool) (Report, error) {
	rep := Report{Action: "enable", DryRun: dryRun}
	if err := s.checkEnable(); err != nil {
		return rep, err
	}
	rec, _ := s.readRecord()
	rep.Steps = []Step{
		{Summary: "Create the directory for the theme's colors and wallpaper, owned by you", Command: []string{
			"sudo", "install", "-d", "-m", "0755", "-o", strconv.Itoa(s.deps.UID), s.path(DataDir),
		}},
		{Summary: "Select the kaiki theme in SDDM", Command: []string{
			"sudo", "install", "-D", "-m", "0644", s.path("/usr/share/kaiki/sddm.conf"), s.confFile(),
		}},
	}
	enables := s.displayManager() == ""
	if enables {
		rep.Steps = append(rep.Steps, Step{Summary: "Start SDDM at the next boot", Command: []string{"sudo", "systemctl", "enable", sddmUnit}})
	}
	rep.Notes = s.notes()
	if dryRun {
		return rep, nil
	}
	rec.ConfigDir = s.deps.ConfigDir
	for i := range rep.Steps {
		if err := s.run(ctx, &rep.Steps[i]); err != nil {
			return rep, err
		}
		// Written once the directory exists and before SDDM is enabled, so
		// Disable can undo a run that stopped halfway.
		if i == 0 {
			rec.EnabledSDDM = rec.EnabledSDDM || enables
			if err := s.writeRecord(rec); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

func (s *Service) writeRecord(rec record) error {
	raw, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("encode login record: %w", err)
	}
	// Readable by all, so another user's Disable knows whether to turn SDDM off.
	path := filepath.Join(s.path(DataDir), recordName)
	if err := renameio.WriteFile(path, append(raw, '\n'), 0o644, renameio.WithStaticPermissions(0o644)); err != nil {
		return fmt.Errorf("write login record: %w", err)
	}
	return nil
}

// Disable plans the way back and, without dryRun, takes it. An SDDM that was
// enabled before KaikiDE stays enabled.
func (s *Service) Disable(ctx context.Context, dryRun bool) (Report, error) {
	rep := Report{Action: "disable", DryRun: dryRun, Steps: []Step{}}
	if s.deps.UID == 0 {
		return rep, ErrRoot
	}
	rec, _ := s.readRecord()
	if rec.EnabledSDDM && s.displayManager() == sddmUnit {
		rep.Steps = append(rep.Steps, Step{Summary: "Stop starting SDDM at boot", Command: []string{"sudo", "systemctl", "disable", sddmUnit}})
	}
	if exists(s.confFile()) {
		rep.Steps = append(rep.Steps, Step{Summary: "Remove the theme choice from SDDM", Command: []string{"sudo", "rm", "-f", s.confFile()}})
	}
	if exists(s.path(DataDir)) {
		rep.Steps = append(rep.Steps, Step{Summary: "Remove the theme's colors and wallpaper", Command: []string{"sudo", "rm", "-rf", s.path(DataDir)}})
	}
	if dryRun {
		return rep, nil
	}
	for i := range rep.Steps {
		if err := s.run(ctx, &rep.Steps[i]); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

func (s *Service) run(ctx context.Context, step *Step) error {
	_, stderr, err := s.deps.Runner.Run(ctx, step.Command[0], step.Command[1:]...)
	if err != nil {
		return fmt.Errorf("%w: %s: %s (%w)", ErrStep, strings.Join(step.Command, " "), strings.TrimSpace(stderr), err)
	}
	step.Done = true
	return nil
}

// Status reads the system; it needs no privileges.
func (s *Service) Status() Status {
	st := Status{DisplayManager: s.displayManager(), DataDir: s.ActiveDataDir(), Theme: s.sddmConfig()["Theme/Current"]}
	st.Enabled = st.DisplayManager == sddmUnit && st.Theme == themeName
	st.Notes = s.notes()
	if exists(s.confFile()) && st.Theme != themeName {
		st.Notes = append(st.Notes, fmt.Sprintf("another SDDM config selects the theme %q over kaiki", st.Theme))
	}
	return st
}

// notes names what the user set up that KaikiDE will not change but that alters
// how the login screen behaves.
func (s *Service) notes() []string {
	var notes []string
	if user := s.sddmConfig()["Autologin/User"]; user != "" {
		notes = append(notes, "your SDDM config logs "+user+" in without a password ([Autologin])")
	}
	if dst, err := os.Readlink(s.path("/etc/systemd/system/default.target")); err == nil && filepath.Base(dst) != "graphical.target" {
		notes = append(notes, "the system boots to "+filepath.Base(dst)+", which starts no login screen; sudo systemctl set-default graphical.target changes that")
	}
	return notes
}

// sddmConfig merges SDDM's config the way SDDM does: the packaged directory,
// then /etc/sddm.conf.d, then /etc/sddm.conf, later values winning.
func (s *Service) sddmConfig() map[string]string {
	var files []string
	for _, dir := range []string{"/usr/lib/sddm/sddm.conf.d", "/etc/sddm.conf.d"} {
		found, _ := filepath.Glob(filepath.Join(s.path(dir), "*"))
		slices.Sort(found)
		files = append(files, found...)
	}
	files = append(files, s.path("/etc/sddm.conf"))
	conf := map[string]string{}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Clean(f))
		if err != nil {
			continue
		}
		section := ""
		for line := range strings.Lines(string(raw)) {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
				section = strings.Trim(line, "[]")
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if ok && !strings.HasPrefix(line, "#") {
				conf[section+"/"+strings.TrimSpace(key)] = strings.TrimSpace(value)
			}
		}
	}
	return conf
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
