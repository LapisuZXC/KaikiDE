package lang

import (
	"context"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

const keyboardAddon = "keyboard"

// layout is one xkb layout with its optional variant.
type layout struct {
	code, variant string
}

func (l layout) key() string {
	if l.variant == "" {
		return l.code
	}
	return l.code + "(" + l.variant + ")"
}

// snapshot is what both sources said, plus the merged menu.
type snapshot struct {
	state        State
	currentIM    string
	activeLayout int
}

func (s *Service) read(ctx context.Context) (snapshot, error) {
	kb, haveKB := s.mainKeyboard(ctx)
	var group *dbus.FcitxGroup
	if s.deps.IM != nil {
		if g, err := s.deps.IM.FcitxGroup(ctx); err == nil {
			group = &g
		}
	}
	if !haveKB && group == nil {
		return snapshot{}, ErrUnavailable
	}
	snap := snapshot{activeLayout: -1}
	var layouts []layout
	if haveKB {
		layouts = parseLayouts(kb.Layout, kb.Variant)
		snap.activeLayout = kb.ActiveLayoutIndex
	}
	snap.state.Source = SourceXKB
	entries := s.layoutEntries(layouts, group, kb)
	if group != nil {
		snap.state.Source = SourceFcitx
		snap.currentIM = group.Current
		entries = append(entries, methodEntries(layouts, *group)...)
	}
	markActive(entries, snap)
	if s.deps.Order != nil {
		s.deps.Order().sort(entries)
	}
	snap.state.Entries = entries
	return snap, nil
}

// mainKeyboard picks the keyboard whose layout Hyprland reports as current.
func (s *Service) mainKeyboard(ctx context.Context) (hypripc.Keyboard, bool) {
	if s.deps.XKB == nil {
		return hypripc.Keyboard{}, false
	}
	kbs, err := s.deps.XKB.Keyboards(ctx)
	if err != nil || len(kbs) == 0 {
		return hypripc.Keyboard{}, false
	}
	for _, kb := range kbs {
		if kb.Main {
			return kb, true
		}
	}
	return kbs[len(kbs)-1], true
}

func parseLayouts(codes, variants string) []layout {
	vs := strings.Split(variants, ",")
	var out []layout
	for i, code := range strings.Split(codes, ",") {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		l := layout{code: code}
		if i < len(vs) {
			l.variant = strings.TrimSpace(vs[i])
		}
		out = append(out, l)
	}
	return out
}

func (s *Service) layoutEntries(layouts []layout, group *dbus.FcitxGroup, kb hypripc.Keyboard) []Entry {
	entries := make([]Entry, 0, len(layouts))
	for i, l := range layouts {
		e := Entry{ID: "xkb:" + l.key(), Label: layoutLabel(l.code), Name: s.layoutName(l, i == kb.ActiveLayoutIndex, kb.ActiveKeymap), xkb: i}
		if group != nil {
			e.im = keyboardMethodFor(*group, l)
		}
		entries = append(entries, e)
	}
	return entries
}

// methodEntries lists fcitx methods that are not already an xkb row: engines such
// as mozc, and keyboard methods for layouts Hyprland does not have.
func methodEntries(layouts []layout, group dbus.FcitxGroup) []Entry {
	var entries []Entry
	for _, m := range group.Methods {
		if m.Addon == keyboardAddon && layoutIndex(layouts, keyboardLayout(m)) >= 0 {
			continue
		}
		own := m.Layout
		if own == "" {
			own = group.DefaultLayout
		}
		entries = append(entries, Entry{
			ID:    "im:" + m.Name,
			Label: methodLabel(m),
			Name:  m.Title,
			xkb:   layoutIndex(layouts, splitFcitxLayout(own)),
			im:    m.Name,
		})
	}
	return entries
}

// keyboardMethodFor is the fcitx method an xkb row selects: the matching keyboard
// method, or any keyboard method, so that picking a layout leaves an engine.
func keyboardMethodFor(group dbus.FcitxGroup, l layout) string {
	first := ""
	for _, m := range group.Methods {
		if m.Addon != keyboardAddon {
			continue
		}
		if keyboardLayout(m) == l {
			return m.Name
		}
		if first == "" {
			first = m.Name
		}
	}
	return first
}

func markActive(entries []Entry, snap snapshot) {
	for i := range entries {
		if snap.currentIM != "" && strings.HasPrefix(entries[i].ID, "im:") && entries[i].im == snap.currentIM {
			entries[i].Active = true
			return
		}
	}
	for i := range entries {
		if strings.HasPrefix(entries[i].ID, "xkb:") && entries[i].xkb == snap.activeLayout {
			entries[i].Active = true
			return
		}
	}
}

// keyboardLayout reads "keyboard-ru-phonetic" as ru(phonetic).
func keyboardLayout(m dbus.FcitxInputMethod) layout {
	return splitFcitxLayout(strings.TrimPrefix(m.Name, "keyboard-"))
}

func splitFcitxLayout(s string) layout {
	code, variant, _ := strings.Cut(s, "-")
	return layout{code: code, variant: variant}
}

func layoutIndex(layouts []layout, l layout) int {
	for i, x := range layouts {
		if x == l {
			return i
		}
	}
	return -1
}
