// Package apps serves the apps hub: open windows grouped by workspace, and
// focusing or closing one of them. The background apps (the tray) are drawn
// by the shell straight from D-Bus; this package only knows Hyprland.
package apps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

var (
	// ErrNoWindow is a window that is not open, or not one the hub lists.
	ErrNoWindow = errors.New("no such window")
	// ErrNoWorkspace is a workspace the hub does not list.
	ErrNoWorkspace = errors.New("no such workspace")
)

// fixedWorkspaces are always listed, empty or not, so the hub's grid keeps
// each workspace in its place.
const fixedWorkspaces = 10

// shellClass is the shell's own windows (the panels): not apps.
const shellClass = "org.quickshell"

// Hypr is the part of Hyprland's IPC the hub needs.
type Hypr interface {
	Clients(ctx context.Context) ([]hypripc.ClientInfo, error)
	ActiveWorkspace(ctx context.Context) (hypripc.Workspace, error)
	FocusWindow(ctx context.Context, address string) error
	FocusWorkspace(ctx context.Context, id int) error
	CloseWindow(ctx context.Context, address string) error
}

// Window is one open window.
type Window struct {
	Address string `json:"address"`
	Class   string `json:"class"`
	Title   string `json:"title"`
}

// Workspace is a workspace and its windows, in Hyprland's order.
type Workspace struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Windows []Window `json:"windows"`
}

// Snapshot is what the hub shows.
type Snapshot struct {
	Active     int         `json:"active"`
	Count      int         `json:"count"`
	Workspaces []Workspace `json:"workspaces"`
}

// Service answers the hub.
type Service struct {
	hypr Hypr
}

// New builds a Service over Hyprland's IPC.
func New(hypr Hypr) *Service {
	return &Service{hypr: hypr}
}

// Windows lists the open windows by workspace: 1-10 always, then any other
// numbered workspace, then the special ones.
func (s *Service) Windows(ctx context.Context) (Snapshot, error) {
	clients, err := s.listed(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{Workspaces: []Workspace{}}
	// The active workspace only lights a gate: without it the list is still
	// right, so a failed query leaves Active at 0 instead of failing the hub.
	if ws, err := s.hypr.ActiveWorkspace(ctx); err == nil {
		snap.Active = ws.ID
	}
	byID := map[int]*Workspace{}
	for id := 1; id <= fixedWorkspaces; id++ {
		byID[id] = &Workspace{ID: id, Name: fmt.Sprint(id), Windows: []Window{}}
	}
	for _, c := range clients {
		g, ok := byID[c.Workspace.ID]
		if !ok {
			g = &Workspace{ID: c.Workspace.ID, Name: strings.TrimPrefix(c.Workspace.Name, "special:"), Windows: []Window{}}
			byID[c.Workspace.ID] = g
		}
		g.Windows = append(g.Windows, Window{Address: c.Address, Class: c.Class, Title: c.Title})
		snap.Count++
	}
	for _, g := range byID {
		snap.Workspaces = append(snap.Workspaces, *g)
	}
	slices.SortFunc(snap.Workspaces, func(a, b Workspace) int { return workspaceOrder(a.ID) - workspaceOrder(b.ID) })
	return snap, nil
}

// workspaceOrder puts numbered workspaces first and special ones (negative
// ids) after them.
func workspaceOrder(id int) int {
	if id < 0 {
		return 1<<20 - id
	}
	return id
}

// Focus focuses a listed window.
func (s *Service) Focus(ctx context.Context, address string) error {
	if err := s.check(ctx, address); err != nil {
		return err
	}
	return s.hypr.FocusWindow(ctx, address)
}

// Close asks a listed window to close.
func (s *Service) Close(ctx context.Context, address string) error {
	if err := s.check(ctx, address); err != nil {
		return err
	}
	return s.hypr.CloseWindow(ctx, address)
}

// Workspace switches to a listed workspace (1-10, or one with windows).
// Special workspaces are toggled, not switched to, so they are left out.
func (s *Service) Workspace(ctx context.Context, id int) error {
	if id < 1 {
		return fmt.Errorf("%w: %d", ErrNoWorkspace, id)
	}
	if id > fixedWorkspaces {
		clients, err := s.listed(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(clients, func(c hypripc.ClientInfo) bool { return c.Workspace.ID == id }) {
			return fmt.Errorf("%w: %d", ErrNoWorkspace, id)
		}
	}
	return s.hypr.FocusWorkspace(ctx, id)
}

// check refuses an address the hub would not list: the socket must not be a
// way to close the shell's own panels or a window that is gone.
func (s *Service) check(ctx context.Context, address string) error {
	clients, err := s.listed(ctx)
	if err != nil {
		return err
	}
	for _, c := range clients {
		if c.Address == address {
			return nil
		}
	}
	return fmt.Errorf("%w: %s", ErrNoWindow, address)
}

func (s *Service) listed(ctx context.Context) ([]hypripc.ClientInfo, error) {
	clients, err := s.hypr.Clients(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(clients, func(c hypripc.ClientInfo) bool {
		return c.Class == shellClass || (c.Class == "" && c.Title == "")
	}), nil
}
