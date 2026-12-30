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

// Clipboard is the clipboard history and the programs that record it.
const Clipboard ID = "clipboard"

// AppsHub is the list of background apps and open windows, in place of a tray.
const AppsHub ID = "apps-hub"

// Notifications is the notification daemon with its hub, popups and bell.
const Notifications ID = "notifications"

// Part describes one built-in part by the slots it fills. A name listed here
// is what the core asks for before it lets a call through, so a part that
// fills a new slot needs a line here and no check of its own.
type Part struct {
	ID ID `json:"id"`
	// Fixed parts belong to the core: they fill slots like any other and
	// cannot be switched off.
	Fixed   bool   `json:"-"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	// Off says what goes when the part is switched off, Stays what does not.
	Off   string `json:"off"`
	Stays string `json:"stays"`

	// Commands are the kaiki commands that belong to the part, with a
	// subcommand when only that one does.
	Commands []string `json:"commands"`
	// Panels are the windows kaiki ui opens; TUI the tabs of kaiki tui.
	Panels []Panel  `json:"-"`
	TUI    []string `json:"tui"`
	// Overlays are the other surfaces kaiki ui opens, which the shell draws
	// beside its window.
	Overlays []string `json:"-"`
	// Sections are the part's places in the settings hub.
	Sections []Section `json:"-"`
	// BarCells are the modules of kaiki waybar.
	BarCells []string `json:"bar_cells"`
	// Methods are prefixes of RPC methods, up to and with the dot.
	Methods []string `json:"-"`
	// Autostart is what the session starts for the part.
	Autostart Autostart `json:"-"`
}

// Panel is a window of the shell.
type Panel struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Mark is the Japanese word beside the title in the Kaiki style.
	Mark   string `json:"mark,omitempty"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Source is the panel's file in shell/.
	Source string `json:"source"`
}

// Section is a section of the settings hub.
type Section struct {
	// ID is the sectionId of its file in shell/, which is Source.
	ID string `json:"id"`
	// Title is the section's name in the hub's column, which shows it before
	// the file is loaded.
	Title  string `json:"title"`
	Source string `json:"source"`
	// Terminal lists the commands that change what the section shows, for
	// where the hub cannot open.
	Terminal []string `json:"-"`
}

// All lists the parts that can be switched, in the order people see them.
func All() []Part {
	return slices.DeleteFunc(Registry(), func(p Part) bool { return p.Fixed })
}

// PanelNames are the names kaiki ui opens the part's windows by.
func (p Part) PanelNames() []string {
	names := make([]string, 0, len(p.Panels))
	for _, panel := range p.Panels {
		names = append(names, panel.Name)
	}
	return names
}

// Opens reports whether kaiki ui opens a window or an overlay of the part by
// this name.
func (p Part) Opens(name string) bool {
	return slices.Contains(p.PanelNames(), name) || slices.Contains(p.Overlays, name)
}

// SectionIDs are the names of the part's sections of the settings hub.
func (p Part) SectionIDs() []string {
	ids := make([]string, 0, len(p.Sections))
	for _, section := range p.Sections {
		ids = append(ids, section.ID)
	}
	return ids
}

// ByID finds a part by its name.
func ByID(id ID) (Part, bool) {
	return find(func(p Part) bool { return p.ID == id })
}

// ByCommand finds the part a kaiki command belongs to.
func ByCommand(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.Commands, name) })
}

// ByPanel finds the switchable part a panel or overlay of kaiki ui belongs to.
func ByPanel(name string) (Part, bool) {
	return find(func(p Part) bool { return p.Opens(name) })
}

// ByTUI finds the part a tab of kaiki tui belongs to.
func ByTUI(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.TUI, name) })
}

// BySection finds the switchable part a section of the settings hub belongs to.
func BySection(name string) (Part, bool) {
	return find(func(p Part) bool { return slices.Contains(p.SectionIDs(), name) })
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
