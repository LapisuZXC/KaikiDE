package diag

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// HyprStateReport aggregates a snapshot of Hyprland runtime state.
type HyprStateReport struct {
	Monitors []hypripc.Monitor      `json:"monitors"`
	Layers   []hypripc.LayerSurface `json:"layers"`
	Clients  []hypripc.ClientInfo   `json:"clients"`
}

func (s *Service) requireHypr() (HyprClient, error) {
	if s.hypr == nil {
		return nil, fmt.Errorf("%w: hyprland client not configured", ErrUnavailable)
	}
	return s.hypr, nil
}

// HyprState fetches monitors, layers, and clients sorted by workspace.
func (s *Service) HyprState(ctx context.Context) (HyprStateReport, error) {
	h, err := s.requireHypr()
	if err != nil {
		return HyprStateReport{}, err
	}
	mons, err := h.Monitors(ctx)
	if err != nil {
		return HyprStateReport{}, err
	}
	layers, err := h.Layers(ctx)
	if err != nil {
		return HyprStateReport{}, err
	}
	clients, err := s.HyprClients(ctx)
	if err != nil {
		return HyprStateReport{}, err
	}
	return HyprStateReport{Monitors: mons, Layers: layers, Clients: clients}, nil
}

// HyprMonitors returns connected monitors.
func (s *Service) HyprMonitors(ctx context.Context) ([]hypripc.Monitor, error) {
	h, err := s.requireHypr()
	if err != nil {
		return nil, err
	}
	return h.Monitors(ctx)
}

// HyprClients returns windows sorted by workspace ID.
func (s *Service) HyprClients(ctx context.Context) ([]hypripc.ClientInfo, error) {
	h, err := s.requireHypr()
	if err != nil {
		return nil, err
	}
	clients, err := h.Clients(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(clients, func(a, b hypripc.ClientInfo) int {
		if n := cmp.Compare(a.Workspace.ID, b.Workspace.ID); n != 0 {
			return n
		}
		return cmp.Compare(a.PID, b.PID)
	})
	return clients, nil
}

// HyprLayers returns wlr-layer-shell surfaces.
func (s *Service) HyprLayers(ctx context.Context) ([]hypripc.LayerSurface, error) {
	h, err := s.requireHypr()
	if err != nil {
		return nil, err
	}
	return h.Layers(ctx)
}

// HyprBinds returns active Hyprland keybindings.
func (s *Service) HyprBinds(ctx context.Context) ([]hypripc.Bind, error) {
	h, err := s.requireHypr()
	if err != nil {
		return nil, err
	}
	return h.Binds(ctx)
}

// HyprErrors returns current Hyprland config errors.
func (s *Service) HyprErrors(ctx context.Context) ([]string, error) {
	h, err := s.requireHypr()
	if err != nil {
		return nil, err
	}
	return h.ConfigErrors(ctx)
}

// HyprVersion returns Hyprland version metadata.
func (s *Service) HyprVersion(ctx context.Context) (hypripc.VersionInfo, error) {
	h, err := s.requireHypr()
	if err != nil {
		return hypripc.VersionInfo{}, err
	}
	return h.Version(ctx)
}
