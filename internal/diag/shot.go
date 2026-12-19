package diag

import (
	"context"
	"fmt"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// ShotResult describes a captured screenshot.
type ShotResult struct {
	Mode      string `json:"mode"`
	Target    string `json:"target,omitempty"`
	Geometry  string `json:"geometry,omitempty"`
	Workspace int    `json:"workspace,omitempty"`
	Output    string `json:"output"`
}

// ShotScreen captures the full display output via grim.
func (s *Service) ShotScreen(ctx context.Context, outPath string) (ShotResult, error) {
	if outPath == "" {
		return ShotResult{}, fmt.Errorf("%w: empty output path", ErrInvalidArgument)
	}
	if err := s.runGrim(ctx, outPath); err != nil {
		return ShotResult{}, err
	}
	return ShotResult{Mode: "screen", Output: outPath}, nil
}

// ShotWindow locates a window by class/title, switches to its workspace if needed,
// captures the region, and restores focus to the original workspace.
func (s *Service) ShotWindow(ctx context.Context, target, outPath string) (ShotResult, error) {
	if target == "" || outPath == "" {
		return ShotResult{}, fmt.Errorf("%w: target and output path are required", ErrInvalidArgument)
	}
	if s.hypr == nil {
		return ShotResult{}, fmt.Errorf("%w: hyprland client not configured", ErrUnavailable)
	}

	clients, err := s.hypr.Clients(ctx)
	if err != nil {
		return ShotResult{}, err
	}
	win, ok := findMatchingClient(clients, target)
	if !ok {
		return ShotResult{}, fmt.Errorf("%w: no open window matching %q", ErrNotFound, target)
	}

	restore, err := s.focusWorkspaceForShot(ctx, win.Workspace.ID)
	if err != nil {
		return ShotResult{}, err
	}
	defer restore()

	geom := fmt.Sprintf("%d,%d %dx%d", win.At[0], win.At[1], win.Size[0], win.Size[1])
	if err := s.runGrim(ctx, "-g", geom, outPath); err != nil {
		return ShotResult{}, err
	}
	return ShotResult{
		Mode:      "window",
		Target:    win.Class,
		Geometry:  geom,
		Workspace: win.Workspace.ID,
		Output:    outPath,
	}, nil
}

// focusWorkspaceForShot switches workspaces if needed and returns a cleanup helper that restores the original workspace.
func (s *Service) focusWorkspaceForShot(ctx context.Context, targetWS int) (func(), error) {
	origWS, err := s.hypr.ActiveWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	if targetWS == origWS.ID {
		return func() {}, nil
	}
	if err := s.hypr.FocusWorkspace(ctx, targetWS); err != nil {
		return nil, err
	}
	restore := func() {
		_ = s.hypr.FocusWorkspace(context.WithoutCancel(ctx), origWS.ID)
	}
	if err := s.waitAfterFocus(ctx); err != nil {
		restore()
		return nil, err
	}
	return restore, nil
}

// ShotLayer finds a wlr-layer-shell surface by namespace and captures its geometry via grim.
func (s *Service) ShotLayer(ctx context.Context, target, outPath string) (ShotResult, error) {
	if target == "" || outPath == "" {
		return ShotResult{}, fmt.Errorf("%w: target and output path are required", ErrInvalidArgument)
	}
	if s.hypr == nil {
		return ShotResult{}, fmt.Errorf("%w: hyprland client not configured", ErrUnavailable)
	}

	layers, err := s.hypr.Layers(ctx)
	if err != nil {
		return ShotResult{}, err
	}
	needle := strings.ToLower(target)
	for _, l := range layers {
		if !strings.Contains(strings.ToLower(l.Namespace), needle) {
			continue
		}
		geom := fmt.Sprintf("%d,%d %dx%d", l.X, l.Y, l.W, l.H)
		if err := s.runGrim(ctx, "-g", geom, outPath); err != nil {
			return ShotResult{}, err
		}
		return ShotResult{
			Mode:     "layer",
			Target:   l.Namespace,
			Geometry: geom,
			Output:   outPath,
		}, nil
	}
	return ShotResult{}, fmt.Errorf("%w: no layer-shell surface matching %q", ErrNotFound, target)
}

func findMatchingClient(clients []hypripc.ClientInfo, target string) (hypripc.ClientInfo, bool) {
	needle := strings.ToLower(target)
	for _, c := range clients {
		if strings.Contains(strings.ToLower(c.Class), needle) || strings.Contains(strings.ToLower(c.Title), needle) {
			return c, true
		}
	}
	return hypripc.ClientInfo{}, false
}

func (s *Service) runGrim(ctx context.Context, args ...string) error {
	if s.runner == nil {
		return fmt.Errorf("%w: command runner not configured", ErrUnavailable)
	}
	_, stderr, err := s.runner.Run(ctx, "grim", args...)
	if err != nil {
		return fmt.Errorf("%w: grim: %s (%w)", ErrCommandFailed, strings.TrimSpace(stderr), err)
	}
	return nil
}
