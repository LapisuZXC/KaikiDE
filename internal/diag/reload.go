package diag

import (
	"context"
	"fmt"
	"strings"
	"syscall"
)

// ReloadStep describes the outcome of reloading one component.
type ReloadStep struct {
	Target string `json:"target"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// ReloadReport aggregates component reload steps.
type ReloadReport struct {
	Steps []ReloadStep `json:"steps"`
}

// Reload safely reloads the requested component (hypr, waybar, swaync, all).
// "all" leaves SwayNC out: KaikiDE's shell shows notifications now, and a
// fresh install has no swaync-client. "swaync" still works for those who kept it.
func (s *Service) Reload(ctx context.Context, target string) (ReloadReport, error) {
	if target == "" {
		target = "all"
	}
	switch target {
	case "hypr", "waybar", "swaync", "all":
	default:
		return ReloadReport{}, fmt.Errorf("%w: unknown reload target %q", ErrInvalidArgument, target)
	}

	var rep ReloadReport
	if target == "hypr" || target == "all" {
		rep.Steps = append(rep.Steps, s.reloadHypr(ctx))
	}
	if target == "waybar" || target == "all" {
		rep.Steps = append(rep.Steps, s.reloadWaybar())
	}
	if target == "swaync" {
		rep.Steps = append(rep.Steps, s.reloadSwayNC(ctx))
	}
	return rep, nil
}

func (s *Service) reloadHypr(ctx context.Context) ReloadStep {
	if s.hypr == nil {
		return ReloadStep{Target: "hypr", OK: false, Detail: "hyprland client unavailable"}
	}
	if err := s.hypr.Reload(ctx); err != nil {
		return ReloadStep{Target: "hypr", OK: false, Detail: err.Error()}
	}
	errs, err := s.hypr.ConfigErrors(ctx)
	if err != nil {
		return ReloadStep{Target: "hypr", OK: false, Detail: err.Error()}
	}
	if len(errs) > 0 {
		return ReloadStep{Target: "hypr", OK: false, Detail: strings.Join(errs, "; ")}
	}
	return ReloadStep{Target: "hypr", OK: true, Detail: "reloaded (0 config errors)"}
}

func (s *Service) reloadWaybar() ReloadStep {
	if s.signaler == nil {
		return ReloadStep{Target: "waybar", OK: false, Detail: "signal sender unavailable"}
	}
	pids := matchingPIDs(scanProcProcesses(s.procDir), "waybar", true)
	if len(pids) == 0 {
		return ReloadStep{Target: "waybar", OK: false, Detail: "waybar not running"}
	}
	for _, pid := range pids {
		if err := s.signaler.SignalPID(pid, syscall.SIGUSR2); err != nil {
			return ReloadStep{Target: "waybar", OK: false, Detail: err.Error()}
		}
	}
	return ReloadStep{Target: "waybar", OK: true, Detail: fmt.Sprintf("SIGUSR2 sent to %d process(es)", len(pids))}
}

func (s *Service) reloadSwayNC(ctx context.Context) ReloadStep {
	if s.runner == nil {
		return ReloadStep{Target: "swaync", OK: false, Detail: "command runner unavailable"}
	}
	if _, stderr, err := s.runner.Run(ctx, "swaync-client", "-rs"); err != nil {
		detail := strings.TrimSpace(stderr)
		if detail == "" {
			detail = err.Error()
		}
		return ReloadStep{Target: "swaync", OK: false, Detail: detail}
	}
	return ReloadStep{Target: "swaync", OK: true, Detail: "CSS reloaded"}
}
