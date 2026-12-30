// Package diag implements native KaikiDE diagnostics: Hyprland IPC, WCAG sampling, asset checks, screenshots, health, reload, logs, and MIME.
package diag

import (
	"context"
	"errors"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

const defaultFocusWait = 250 * time.Millisecond

// Sentinel errors for the diag module.
var (
	ErrInvalidArgument = errors.New("invalid diagnostic argument")
	ErrNotFound        = errors.New("diagnostic target not found")
	ErrUnavailable     = errors.New("diagnostic dependency unavailable")
	ErrImageFormat     = errors.New("unsupported or corrupt image")
	ErrCommandFailed   = errors.New("external diagnostic command failed")
)

// HyprClient is a narrow consumer port to Hyprland 0.57 IPC.
type HyprClient interface {
	Version(ctx context.Context) (hypripc.VersionInfo, error)
	Monitors(ctx context.Context) ([]hypripc.Monitor, error)
	Clients(ctx context.Context) ([]hypripc.ClientInfo, error)
	Layers(ctx context.Context) ([]hypripc.LayerSurface, error)
	Binds(ctx context.Context) ([]hypripc.Bind, error)
	ActiveWorkspace(ctx context.Context) (hypripc.Workspace, error)
	ConfigErrors(ctx context.Context) ([]string, error)
	Reload(ctx context.Context) error
	FocusWorkspace(ctx context.Context, id int) error
}

// CommandRunner abstracts external OS tools (grim, xdg-mime, awww, journalctl, swaync-client, git).
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

// SignalSender abstracts POSIX process signal delivery (for example SIGUSR2 to waybar).
type SignalSender interface {
	SignalPID(pid int, sig syscall.Signal) error
}

// ThemeCheck describes validation results for one theme across the diag boundary.
type ThemeCheck struct {
	ID     string
	Valid  bool
	Errors []string
}

// ThemeValidator abstracts theme checking so diag stays decoupled from internal/theme.
type ThemeValidator interface {
	ValidateAll() ([]ThemeCheck, error)
}

// Deps supplies environment paths and adapters for Service.
type Deps struct {
	Hypr          HyprClient
	Runner        CommandRunner
	Signaler      SignalSender
	Themes        ThemeValidator
	ProcDir       string
	ConfigDir     string
	RuntimeDir    string
	HyprSignature string
	// ClipboardOff says that nothing is meant to record the clipboard.
	ClipboardOff   bool
	WaitAfterFocus func(ctx context.Context) error
}

// Service encapsulates all KaikiDE diagnostic operations.
type Service struct {
	hypr           HyprClient
	runner         CommandRunner
	signaler       SignalSender
	themes         ThemeValidator
	procDir        string
	clipboardOff   bool
	configDir      string
	runtimeDir     string
	hyprSignature  string
	waitAfterFocus func(ctx context.Context) error
}

// New creates a Service with safe defaults for unset paths.
func New(deps Deps) *Service {
	procDir := deps.ProcDir
	if procDir == "" {
		procDir = "/proc"
	}
	waitFn := deps.WaitAfterFocus
	if waitFn == nil {
		waitFn = defaultWaitAfterFocus
	}
	return &Service{
		hypr:           deps.Hypr,
		runner:         deps.Runner,
		signaler:       deps.Signaler,
		themes:         deps.Themes,
		procDir:        procDir,
		clipboardOff:   deps.ClipboardOff,
		configDir:      deps.ConfigDir,
		runtimeDir:     deps.RuntimeDir,
		hyprSignature:  deps.HyprSignature,
		waitAfterFocus: waitFn,
	}
}

func defaultWaitAfterFocus(ctx context.Context) error {
	timer := time.NewTimer(defaultFocusWait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
