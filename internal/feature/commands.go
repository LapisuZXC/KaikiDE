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
		lines = append(lines, []string{name})
	}
	for _, name := range p.Panels {
		lines = append(lines, []string{"ui", name})
	}
	for _, name := range p.Sections {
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
	if strings.ContainsAny(command, shellSyntax) {
		return false
	}
	words := strings.Fields(command)
	if len(words) > 2 && path.Base(words[0]) == "uwsm" && words[1] == "app" {
		words = words[2:]
	} else if len(words) > 1 && path.Base(words[0]) == "uwsm-app" {
		words = words[1:]
	}
	if len(words) > 0 && words[0] == "--" {
		words = words[1:]
	}
	if len(words) == 0 || path.Base(words[0]) != "kaiki" {
		return false
	}
	args := slices.DeleteFunc(slices.Clone(words[1:]), func(w string) bool { return strings.HasPrefix(w, "-") })
	return slices.ContainsFunc(p.CommandLines(), func(line []string) bool {
		return len(args) >= len(line) && slices.Equal(args[:len(line)], line)
	})
}
