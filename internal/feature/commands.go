package feature

import (
	"path"
	"slices"
	"strings"
)

// CommandLines are the kaiki command lines that only lead into the part, as
// the arguments they start with: {"ui", "calendar"} is kaiki ui calendar with
// whatever follows. The gates let none of them through while the part is off.
func (p Part) CommandLines() [][]string {
	var lines [][]string
	for _, name := range p.Commands {
		lines = append(lines, strings.Fields(name))
	}
	for _, name := range slices.Concat(p.PanelNames(), p.Overlays) {
		lines = append(lines, []string{"ui", name})
	}
	for _, name := range p.SectionIDs() {
		lines = append(lines, []string{"ui", "settings", name})
	}
	for _, name := range p.TUI {
		lines = append(lines, []string{"tui", name})
	}
	return lines
}

// shellSyntax in a command means it may do more than call kaiki.
const shellSyntax = ";|&<>()`\n"

// Runs reports whether a command line from a config file does nothing but
// call the part: kaiki by any path, also behind uwsm app, flags aside. The
// Lua in internal/deploy that skips binds follows the same rules.
func (p Part) Runs(command string) bool {
	args, ok := kaikiArgs(command)
	return ok && slices.ContainsFunc(p.CommandLines(), func(line []string) bool {
		return len(args) >= len(line) && slices.Equal(args[:len(line)], line)
	})
}

// kaikiArgs returns the arguments, without flags, of a command line that is
// one plain call of kaiki.
func kaikiArgs(command string) ([]string, bool) {
	if strings.ContainsAny(command, shellSyntax) {
		return nil, false
	}
	words := dropUWSM(strings.Fields(command))
	if len(words) == 0 || path.Base(words[0]) != "kaiki" {
		return nil, false
	}
	return slices.DeleteFunc(slices.Clone(words[1:]), func(w string) bool { return strings.HasPrefix(w, "-") }), true
}

// dropUWSM takes off the "uwsm app --" a session under uwsm starts programs with.
func dropUWSM(words []string) []string {
	switch {
	case len(words) > 1 && path.Base(words[0]) == "uwsm" && words[1] == "app":
		words = words[2:]
	case len(words) > 0 && path.Base(words[0]) == "uwsm-app":
		words = words[1:]
	}
	if len(words) > 0 && words[0] == "--" {
		words = words[1:]
	}
	return words
}
