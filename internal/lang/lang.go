// Package lang lists and switches input languages for the Waybar language menu.
// Two sources merge into one list: the xkb layouts Hyprland switches, and the
// input methods of fcitx5's current group when fcitx5 runs. fcitx5 is optional:
// without it the menu shows the xkb layouts alone.
package lang

import (
	"context"
	"errors"
	"fmt"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// Sentinel errors of the language service.
var (
	ErrUnavailable  = errors.New("no input source: neither Hyprland nor fcitx5 answered")
	ErrUnknownEntry = errors.New("unknown language entry")
)

// Sources reported in State.Source.
const (
	SourceFcitx = "fcitx5"
	SourceXKB   = "xkb"
)

// XKB is the Hyprland keyboard seam.
type XKB interface {
	Keyboards(ctx context.Context) ([]hypripc.Keyboard, error)
	SwitchXKBLayout(ctx context.Context, index int) error
}

// InputMethods is the fcitx5 controller seam; any error means fcitx5 is absent.
type InputMethods interface {
	FcitxGroup(ctx context.Context) (dbus.FcitxGroup, error)
	FcitxSetInputMethod(ctx context.Context, name string) error
}

// Entry is one row of the language menu.
type Entry struct {
	// ID is "xkb:<layout>[(<variant>)]" or "im:<fcitx input method>".
	ID     string `json:"id"`
	Label  string `json:"label"`
	Name   string `json:"name"`
	Active bool   `json:"active"`

	// xkb is the layout index to switch to, or -1; im is the fcitx method, or "".
	xkb int
	im  string
}

// State is the menu: every entry, with exactly one active when a source answered.
type State struct {
	Source  string  `json:"source"`
	Entries []Entry `json:"entries"`
}

// Current returns the active entry.
func (s State) Current() (Entry, bool) {
	for _, e := range s.Entries {
		if e.Active {
			return e, true
		}
	}
	return Entry{}, false
}

// Deps are the service's seams. LayoutNames maps "us" or "ru(phonetic)" to a
// human name, from ParseLayoutNames; it may be nil.
type Deps struct {
	XKB         XKB
	IM          InputMethods
	LayoutNames map[string]string
	// Order returns the user's order; nil means none. It is asked on every read,
	// so a change needs no restart.
	Order func() Order
}

// Service reads and switches the input language.
type Service struct {
	deps Deps
}

// NewService builds a Service.
func NewService(deps Deps) *Service {
	return &Service{deps: deps}
}

// State reads both sources and merges them into the menu.
func (s *Service) State(ctx context.Context) (State, error) {
	snap, err := s.read(ctx)
	if err != nil {
		return State{}, err
	}
	return snap.state, nil
}

// Plan says what Set would do, without doing it: the dry run of a switch.
type Plan struct {
	ID string `json:"id"`
	// InputMethod is the fcitx5 method to activate; empty when fcitx5 stays as is.
	InputMethod string `json:"input_method,omitempty"`
	// Layout is the xkb layout index to switch to, or -1 to leave it.
	Layout int `json:"xkb_layout"`
}

// Plan returns what Set(id) would change.
func (s *Service) Plan(ctx context.Context, id string) (Plan, error) {
	snap, err := s.read(ctx)
	if err != nil {
		return Plan{}, err
	}
	p, _, err := planFor(snap, id)
	return p, err
}

// PlanStep returns what Step(delta) would change.
func (s *Service) PlanStep(ctx context.Context, delta int) (Plan, error) {
	snap, err := s.read(ctx)
	if err != nil {
		return Plan{}, err
	}
	p, _, err := planFor(snap, stepID(snap.state, delta))
	return p, err
}

// Set activates the entry with the given ID and returns the menu as it is now.
func (s *Service) Set(ctx context.Context, id string) (State, error) {
	snap, err := s.read(ctx)
	if err != nil {
		return State{}, err
	}
	return s.activate(ctx, snap, id)
}

// Step activates the entry delta rows away from the active one, wrapping around.
func (s *Service) Step(ctx context.Context, delta int) (State, error) {
	snap, err := s.read(ctx)
	if err != nil {
		return State{}, err
	}
	return s.activate(ctx, snap, stepID(snap.state, delta))
}

func stepID(st State, delta int) string {
	n := len(st.Entries)
	if n == 0 {
		return ""
	}
	cur := 0
	for i, e := range st.Entries {
		if e.Active {
			cur = i
		}
	}
	return st.Entries[((cur+delta)%n+n)%n].ID
}

func planFor(snap snapshot, id string) (Plan, int, error) {
	for i, e := range snap.state.Entries {
		if e.ID != id {
			continue
		}
		p := Plan{ID: id, Layout: -1}
		if e.im != "" && e.im != snap.currentIM {
			p.InputMethod = e.im
		}
		if e.xkb >= 0 && e.xkb != snap.activeLayout {
			p.Layout = e.xkb
		}
		return p, i, nil
	}
	return Plan{}, -1, fmt.Errorf("%w: %q", ErrUnknownEntry, id)
}

func (s *Service) activate(ctx context.Context, snap snapshot, id string) (State, error) {
	p, idx, err := planFor(snap, id)
	if err != nil {
		return State{}, err
	}
	// The method goes first: an engine such as mozc expects its layout, and
	// leaving it for a keyboard method must happen before the layout changes.
	if p.InputMethod != "" {
		if err := s.deps.IM.FcitxSetInputMethod(ctx, p.InputMethod); err != nil {
			return State{}, err
		}
	}
	if p.Layout >= 0 {
		if err := s.deps.XKB.SwitchXKBLayout(ctx, p.Layout); err != nil {
			return State{}, err
		}
	}
	// Report the switch as done rather than re-reading: fcitx5 and Hyprland apply
	// it asynchronously, and a re-read could still show the old entry.
	out := State{Source: snap.state.Source, Entries: make([]Entry, len(snap.state.Entries))}
	for i, en := range snap.state.Entries {
		en.Active = i == idx
		out.Entries[i] = en
	}
	return out, nil
}
