// Package calendar implements a non-destructive Obsidian Daily Notes store, Pomodoro state machine, and reminders.
package calendar

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"
)

// Sentinel errors for the calendar and Pomodoro domain.
var (
	ErrInvalidDate   = errors.New("invalid calendar date")
	ErrInvalidTime   = errors.New("invalid time range")
	ErrInvalidLine   = errors.New("invalid task line index")
	ErrNoteChanged   = errors.New("the note changed since it was shown")
	ErrInvalidVault  = errors.New("invalid vault")
	ErrInvalidPreset = errors.New("invalid pomodoro preset")
	ErrInvalidState  = errors.New("invalid state file")
	ErrUnsafePath    = errors.New("unsafe vault path")
)

// Vault describes the local notes directory or a discovered Obsidian vault.
type Vault struct {
	Name string `json:"name"`
	// Source is SourceLocal or SourceObsidian. Clients need it to label a vault
	// and to open a note the right way; the name alone does not say.
	Source      string `json:"source"`
	Path        string `json:"path"`
	DailyFolder string `json:"daily_folder"`
	// DailyFormat is the Moment.js format that names the notes, as set in
	// Obsidian; empty means YYYY-MM-DD.
	DailyFormat string `json:"daily_format,omitempty"`
	IsOpen      bool   `json:"is_open"`
}

// DayItem represents a single checkbox line from a daily note (timed event or task).
type DayItem struct {
	LineIdx  int    `json:"line_idx"`
	Done     bool   `json:"done"`
	Kind     string `json:"kind"`
	StartMin *int   `json:"start_min,omitempty"`
	EndMin   *int   `json:"end_min,omitempty"`
	TimeStr  string `json:"time_str,omitempty"`
	Title    string `json:"title"`
	// Line is the whole line as it stood in the note. A client sends it back
	// with LineIdx to change the item (see ToggleItem).
	Line string `json:"line"`
}

// DayMarker aggregates entry counts for one calendar day.
type DayMarker struct {
	Events  int `json:"events"`
	Tasks   int `json:"tasks"`
	Pending int `json:"pending"`
}

// PomodoroState stores the persisted Pomodoro timer state ($XDG_STATE_HOME/kaiki/pomodoro.json).
type PomodoroState struct {
	Status        string `json:"status"`
	Phase         string `json:"phase"`
	FocusMin      int    `json:"focus_min"`
	BreakMin      int    `json:"break_min"`
	RemainingSec  int    `json:"remaining_sec"`
	EndUnix       int64  `json:"end_unix"`
	SessionsToday int    `json:"sessions_today"`
	Day           string `json:"day"`
}

// PomodoroTransition describes a timer phase transition on expiry.
type PomodoroTransition struct {
	FromPhase     string `json:"from_phase"`
	ToPhase       string `json:"to_phase"`
	SessionsToday int    `json:"sessions_today"`
	Summary       string `json:"summary"`
	Body          string `json:"body"`
}

// WaybarView describes a streaming Waybar custom-module JSON frame.
type WaybarView struct {
	Text       string `json:"text"`
	Alt        string `json:"alt,omitempty"`
	Tooltip    string `json:"tooltip,omitempty"`
	Class      string `json:"class,omitempty"`
	Percentage int    `json:"percentage,omitempty"`
}

// ReminderEvent describes a triggered alert for an upcoming daily event.
type ReminderEvent struct {
	Day     string `json:"day"`
	Stage   string `json:"stage"`
	TimeStr string `json:"time_str"`
	Title   string `json:"title"`
	Urgency string `json:"urgency"`
}

// Notifier is a narrow consumer port for desktop notifications (SwayNC D-Bus in prod, fake in tests).
type Notifier interface {
	Notify(ctx context.Context, summary, body, urgency string) error
}

// Deps specifies filesystem paths and adapters for Service.
type Deps struct {
	HomeDir string
	// ConfigDir is $XDG_CONFIG_HOME: the calendar.json setting lives under
	// kaiki/ there, and Obsidian's vault list under obsidian/.
	ConfigDir      string
	StateDir       string // $XDG_STATE_HOME/kaiki: calendar.json and pomodoro.json
	DataDir        string
	DefaultHeading string
	Notifier       Notifier
	Now            func() time.Time
	// DryRun makes every change stop short of the disk: it is checked and
	// answered as usual, and nothing is written.
	DryRun bool
}

// Service manages Daily Notes vaults, tasks/events, Pomodoro, and reminders.
type Service struct {
	deps Deps

	noteMu sync.Mutex
	// settingsMu guards the settings file's read-change-write (saveSetting).
	settingsMu sync.Mutex
	pomoMu     sync.Mutex
	remMu      sync.Mutex
	remDay     string
	remSent    map[string]bool
}

// New creates a Service with safe defaults for unset paths and clocks.
func New(deps Deps) *Service {
	if deps.HomeDir != "" {
		if deps.ConfigDir == "" {
			deps.ConfigDir = filepath.Join(deps.HomeDir, ".config")
		}
		if deps.StateDir == "" {
			deps.StateDir = filepath.Join(deps.HomeDir, ".local", "state", "kaiki")
		}
		if deps.DataDir == "" {
			deps.DataDir = filepath.Join(deps.HomeDir, ".local", "share", "kaiki")
		}
	}
	if deps.DefaultHeading == "" {
		deps.DefaultHeading = "## Schedule"
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return &Service{
		deps:    deps,
		remSent: make(map[string]bool),
	}
}

func (s *Service) calendarStatePath() string {
	if s.deps.StateDir == "" {
		return ""
	}
	return filepath.Join(s.deps.StateDir, "calendar.json")
}

func (s *Service) settingsPath() string {
	if s.deps.ConfigDir == "" {
		return ""
	}
	return filepath.Join(s.deps.ConfigDir, "kaiki", "calendar.json")
}

func (s *Service) pomodoroStatePath() string {
	if s.deps.StateDir == "" {
		return ""
	}
	return filepath.Join(s.deps.StateDir, "pomodoro.json")
}
