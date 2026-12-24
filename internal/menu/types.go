// Package menu implements domain logic for KaikiDE system menus (power, wifi, keybinds, clip)
// behind CommandRunner, HyprClient, and Picker ports without binding to a specific launcher.
package menu

import (
	"context"
	"errors"
	"fmt"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// Sentinel errors for the menu domain.
var (
	ErrUnavailable          = errors.New("menu backend unavailable")
	ErrCanceled             = errors.New("menu selection canceled")
	ErrConfirmationRequired = errors.New("destructive action requires confirmation")
	ErrInvalidAction        = errors.New("invalid menu action")
	ErrInvalidCategory      = errors.New("invalid keybind category")
	ErrInvalidEntry         = errors.New("invalid menu entry")
	// ErrPasswordRefused is a CommandRunner's word that nmcli asked for a
	// secret again after it got one.
	ErrPasswordRefused = errors.New("the password was not accepted")
)

// CommandRunner abstracts external system binaries (nmcli, cliphist, wl-copy, systemctl, dmenu).
type CommandRunner interface {
	Run(ctx context.Context, stdin []byte, name string, args ...string) (stdout, stderr []byte, err error)
	LookPath(file string) (string, error)
}

// HyprClient abstracts required Hyprland 0.57 IPC operations.
type HyprClient interface {
	Binds(ctx context.Context) ([]hypripc.Bind, error)
	Exec(ctx context.Context, cmd string) error
	Exit(ctx context.Context) error
}

// PickItem describes one selectable menu item for any renderer (dmenu, TUI, GUI).
type PickItem struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Category    string `json:"category,omitempty"`
	Dangerous   bool   `json:"dangerous,omitempty"`
}

// Picker abstracts interactive item selection, confirmation, and secret input.
type Picker interface {
	Pick(ctx context.Context, prompt string, items []PickItem) (PickItem, error)
	Confirm(ctx context.Context, prompt string) (bool, error)
	PromptSecret(ctx context.Context, prompt string) (string, error)
}

// Deps holds external dependencies injected into the menu Service.
type Deps struct {
	Runner CommandRunner
	Hypr   HyprClient
	Picker Picker
	// BindPlaces reads the config for one keybind list and answers where a bind
	// is written; nil leaves the places out.
	BindPlaces func() BindPlaceFunc
}

// BindPlaceFunc names the config file (an id of v1/config.files) and the line of
// a bind, by its combo and its raw description. file is empty when the config
// does not say it for certain, line is 0 when only the file is certain.
type BindPlaceFunc func(combo, description string) (file string, line int)

// Service coordinates power, wifi, keybinds, and clip flows.
type Service struct {
	runner CommandRunner
	hypr   HyprClient
	picker Picker
	places func() BindPlaceFunc
}

// NewService constructs a menu Service with injected ports.
func NewService(deps Deps) *Service {
	return &Service{
		runner: deps.Runner,
		hypr:   deps.Hypr,
		picker: deps.Picker,
		places: deps.BindPlaces,
	}
}

func (s *Service) requireRunner() (CommandRunner, error) {
	if s.runner == nil {
		return nil, fmt.Errorf("%w: command runner not configured", ErrUnavailable)
	}
	return s.runner, nil
}

func (s *Service) requireTool(name string) (CommandRunner, error) {
	runner, err := s.requireRunner()
	if err != nil {
		return nil, err
	}
	if _, err := runner.LookPath(name); err != nil {
		return nil, fmt.Errorf("%w: %s not found in PATH", ErrUnavailable, name)
	}
	return runner, nil
}

func (s *Service) requirePicker() (Picker, error) {
	if s.picker == nil {
		return nil, fmt.Errorf("%w: interactive picker not configured", ErrUnavailable)
	}
	return s.picker, nil
}
