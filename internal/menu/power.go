package menu

import (
	"context"
	"fmt"
	"strings"
)

// Power menu action identifiers.
const (
	PowerCancel   = "cancel"
	PowerLock     = "lock"
	PowerLogout   = "logout"
	PowerSuspend  = "suspend"
	PowerReboot   = "reboot"
	PowerPoweroff = "poweroff"
)

// PowerAction describes one entry in the power menu.
type PowerAction struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	Description     string `json:"description"`
	RequiresConfirm bool   `json:"requires_confirm"`
}

// PowerActions returns the ordered list of power menu actions.
func PowerActions() []PowerAction {
	return []PowerAction{
		{ID: PowerCancel, Label: "Cancel", Description: "Close menu without action", RequiresConfirm: false},
		{ID: PowerLock, Label: "Lock", Description: "Lock active session", RequiresConfirm: false},
		{ID: PowerLogout, Label: "Logout", Description: "Exit Hyprland session", RequiresConfirm: true},
		{ID: PowerSuspend, Label: "Suspend", Description: "Suspend system to RAM", RequiresConfirm: false},
		{ID: PowerReboot, Label: "Reboot", Description: "Restart machine", RequiresConfirm: true},
		{ID: PowerPoweroff, Label: "Poweroff", Description: "Shut down machine", RequiresConfirm: true},
	}
}

func findPowerAction(id string) (PowerAction, bool) {
	norm := strings.ToLower(strings.TrimSpace(id))
	for _, act := range PowerActions() {
		if act.ID == norm {
			return act, true
		}
	}
	return PowerAction{}, false
}

// ExecutePower runs the selected power action, enforcing confirmation for destructive operations.
func (s *Service) ExecutePower(ctx context.Context, id string, confirmed bool) error {
	act, ok := findPowerAction(id)
	if !ok {
		return fmt.Errorf("%w: unknown power action %q", ErrInvalidAction, id)
	}
	if act.ID == PowerCancel {
		return ErrCanceled
	}
	if act.RequiresConfirm && !confirmed {
		return fmt.Errorf("%w: %s", ErrConfirmationRequired, act.ID)
	}
	switch act.ID {
	case PowerLock:
		return s.executeLock(ctx)
	case PowerLogout:
		return s.executeLogout(ctx)
	case PowerSuspend:
		return s.runSystemctl(ctx, "suspend")
	case PowerReboot:
		return s.runSystemctl(ctx, "reboot")
	case PowerPoweroff:
		return s.runSystemctl(ctx, "poweroff")
	default:
		return fmt.Errorf("%w: %s", ErrInvalidAction, act.ID)
	}
}

// RunPowerMenu opens the interactive power menu, prompts confirmation for destructive actions, and executes the choice.
func (s *Service) RunPowerMenu(ctx context.Context) (PowerAction, error) {
	picker, err := s.requirePicker()
	if err != nil {
		return PowerAction{}, err
	}
	actions := PowerActions()
	items := make([]PickItem, 0, len(actions))
	for _, act := range actions {
		items = append(items, PickItem{
			ID:          act.ID,
			Label:       act.Label,
			Description: act.Description,
			Dangerous:   act.RequiresConfirm,
		})
	}
	picked, err := picker.Pick(ctx, "Power", items)
	if err != nil {
		return PowerAction{}, err
	}
	act, ok := findPowerAction(picked.ID)
	if !ok {
		return PowerAction{}, fmt.Errorf("%w: %q", ErrInvalidAction, picked.ID)
	}
	if act.ID == PowerCancel {
		return act, ErrCanceled
	}
	if act.RequiresConfirm {
		okConfirm, confirmErr := picker.Confirm(ctx, fmt.Sprintf("Confirm %s?", act.Label))
		if confirmErr != nil {
			return act, confirmErr
		}
		if !okConfirm {
			return act, ErrCanceled
		}
	}
	if err := s.ExecutePower(ctx, act.ID, true); err != nil {
		return act, err
	}
	return act, nil
}

func (s *Service) executeLock(ctx context.Context) error {
	runner, err := s.requireRunner()
	if err != nil {
		return err
	}
	// When hypridle owns lock_cmd, loginctl lock-session triggers its single-instance lock path cleanly.
	if isHypridleRunning(ctx, runner) {
		if ok, lockErr := runLockCandidate(ctx, runner, "loginctl", "lock-session"); ok {
			return lockErr
		}
	}
	candidates := []struct {
		bin  string
		args []string
	}{
		{bin: "hyprlock"},
		{bin: "swaylock"},
		{bin: "loginctl", args: []string{"lock-session"}},
	}
	for _, c := range candidates {
		if ok, runErr := runLockCandidate(ctx, runner, c.bin, c.args...); ok {
			return runErr
		}
	}
	return fmt.Errorf("%w: no lock command found (hyprlock, swaylock, loginctl)", ErrUnavailable)
}

func isHypridleRunning(ctx context.Context, runner CommandRunner) bool {
	if _, err := runner.LookPath("pidof"); err != nil {
		return false
	}
	_, _, err := runner.Run(ctx, nil, "pidof", "hypridle")
	return err == nil
}

func runLockCandidate(ctx context.Context, runner CommandRunner, bin string, args ...string) (bool, error) {
	if _, err := runner.LookPath(bin); err != nil {
		return false, nil
	}
	_, stderr, runErr := runner.Run(ctx, nil, bin, args...)
	if runErr != nil {
		return true, formatCommandErr(bin, stderr, runErr)
	}
	return true, nil
}

func (s *Service) executeLogout(ctx context.Context) error {
	if s.hypr == nil {
		return fmt.Errorf("%w: hyprland ipc not configured", ErrUnavailable)
	}
	if err := s.hypr.Exit(ctx); err != nil {
		return fmt.Errorf("logout hyprland: %w", err)
	}
	return nil
}

func (s *Service) runSystemctl(ctx context.Context, action string) error {
	runner, err := s.requireTool("systemctl")
	if err != nil {
		return err
	}
	_, stderr, runErr := runner.Run(ctx, nil, "systemctl", action)
	if runErr != nil {
		return formatCommandErr("systemctl "+action, stderr, runErr)
	}
	return nil
}

func formatCommandErr(op string, stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if msg != "" {
		return fmt.Errorf("%s: %s: %w", op, msg, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}
