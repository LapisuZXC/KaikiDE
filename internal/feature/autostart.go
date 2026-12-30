package feature

import (
	"path"
	"slices"
	"strings"
)

// Autostart is what the session starts for a part besides kaikid. The lines
// stand in the user's own hyprland.lua, so while the part is off they are
// skipped there and not taken out.
type Autostart struct {
	// Program is the first word that marks such a command, and Words are the
	// ones that follow it in this order, whatever flags stand between.
	Program string
	Words   []string
	// Commands start it, as the defaults have them.
	Commands []string
}

// Starts reports whether a command line from a config file starts it. The Lua
// in internal/deploy that skips it follows the same rules.
func (a Autostart) Starts(command string) bool {
	return !strings.ContainsAny(command, shellSyntax) && a.Is(dropUWSM(strings.Fields(command)))
}

// Is reports whether the arguments are those of the running program.
func (a Autostart) Is(args []string) bool {
	if a.Program == "" || len(args) == 0 || path.Base(args[0]) != a.Program {
		return false
	}
	// A shell between them has the rest in one argument: sh -c 'cliphist store'.
	rest := strings.Fields(strings.Join(args[1:], " "))
	for _, word := range a.Words {
		i := slices.IndexFunc(rest, func(arg string) bool { return path.Base(strings.Trim(arg, `'"`)) == word })
		if i < 0 {
			return false
		}
		rest = rest[i+1:]
	}
	return true
}
