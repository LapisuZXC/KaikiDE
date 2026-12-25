// Package feature is the registry of KaikiDE's parts: what each one puts into
// the slots of the core (panels, settings sections, bar cells, commands, RPC
// methods), and which parts the user has switched off. It only describes and
// remembers; starting and stopping a part is internal/app's work.
package feature

import (
	"slices"
	"strings"
)

// ID names a part, in features.json, on the command line and in RPC.
type ID string

// Calendar is the calendar with its notes, reminders and the Pomodoro timer.
const Calendar ID = "calendar"

// Part describes one built-in part by the slots it fills. A name listed here
// is what the core asks for before it lets a call through, so a part that
// fills a new slot needs a line here and no check of its own.
type Part struct {
	ID      ID     `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	// Off says what goes when the part is switched off, Stays what does not.
	Off   string `json:"off"`
	Stays string `json:"stays"`

	// Commands are the kaiki commands that belong to the part.
	Commands []string `json:"commands"`
	// Panels are the names kaiki ui opens; TUI the tabs of kaiki tui.
	Panels []string `json:"panels"`
	TUI    []string `json:"tui"`
	// Sections are the sectionId names of the settings hub.
	Sections []string `json:"sections"`
	// BarCells are the modules of kaiki waybar.
	BarCells []string `json:"bar_cells"`
	// Methods are prefixes of RPC methods, up to and with the dot.
	Methods []string `json:"-"`
}

// All lists the parts that can be switched, in the order people see them.
func All() []Part {
	return []Part{{
		ID:       Calendar,
		Title:    "Calendar & Pomodoro",
		Summary:  "Daily notes, tasks, reminders and the focus timer",
		Off:      "the panel, its keybinds, the bar timer, reminders and the notes folder watcher; a running timer is paused",
		Stays:    "your notes and the calendar settings",
		Commands: []string{"calendar", "pomodoro"},
		Panels:   []string{"calendar"},
		TUI:      []string{"calendar", "pomodoro"},
		Sections: []string{"calendar"},
		BarCells: []string{"pomodoro"},
		Methods:  []string{"v1/calendar.", "v1/pomodoro."},
	}}
}

// ByID finds a part by its name.
func ByID(id ID) (Part, bool) {
	return find(func(p Part) bool { return p.ID == id })
}

// ByCommand finds the part a kaiki command belongs to.
func ByCommand(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.Commands, name) })
}

// ByPanel finds the part a panel of kaiki ui belongs to.
func ByPanel(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.Panels, name) })
}

// ByTUI finds the part a tab of kaiki tui belongs to.
func ByTUI(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.TUI, name) })
}

// BySection finds the part a section of the settings hub belongs to.
func BySection(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.Sections, name) })
}

// ByBarCell finds the part a module of kaiki waybar belongs to.
func ByBarCell(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.BarCells, name) })
}

// ByMethod finds the part an RPC method belongs to.
func ByMethod(method string) (Part, bool) {
	return find(func(p Part) bool {
		return slices.ContainsFunc(p.Methods, func(prefix string) bool { return strings.HasPrefix(method, prefix) })
	})
}

func find(match func(Part) bool) (Part, bool) {
	for _, p := range All() {
		if match(p) {
			return p, true
		}
	}
	return Part{}, false
}
