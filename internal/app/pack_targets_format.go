package app

import (
	"fmt"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

// formatPackBuiltinTargets names the built-in theme targets the pack switches,
// and for an opt-in one what it writes to: agreeing to the plan is agreeing to
// that. A name comes from a pack's file, so it is quoted.
func formatPackBuiltinTargets(w io.Writer, rep deploy.PackReport) {
	verb := "Switched"
	if rep.DryRun {
		verb = "Would switch"
	}
	for _, t := range rep.BuiltinTargets {
		state := "off"
		if t.On {
			state = "on"
		}
		_, _ = fmt.Fprintf(w, "%s %s the built-in theme target %q\n", verb, state, t.Name)
		if t.Writes != "" {
			_, _ = fmt.Fprintf(w, "  which %s, at every theme switch\n", t.Writes)
		}
	}
}

// formatPackTargets names, for each theme target of the pack, the file and the
// command it brings. Both come from the pack, so they are quoted: neither can
// draw over the plan the user agrees to.
func formatPackTargets(w io.Writer, rep deploy.PackReport) {
	if len(rep.Targets) == 0 {
		return
	}
	verb := "Added"
	if rep.DryRun {
		verb = "Would add"
	}
	for _, t := range rep.Targets {
		_, _ = fmt.Fprintf(w, "%s theme target %q, writing %q\n", verb, t.Name, t.Output)
		if len(t.ReloadCmd) > 0 {
			_, _ = fmt.Fprintf(w, "  and running: %s\n", plugin.CommandLine(t.ReloadCmd))
		}
	}
	_, _ = fmt.Fprintln(w, "A theme target writes its file and runs its command as you, with no sandbox, at every theme switch. They are listed in ~/.config/kaiki/targets.json")
}

// formatPackFontApps names the programs that get the theme's fonts, quoted as
// the names above are.
func formatPackFontApps(w io.Writer, rep deploy.PackReport) {
	verb := "Gave"
	if rep.DryRun {
		verb = "Would give"
	}
	for _, app := range rep.FontApps {
		_, _ = fmt.Fprintf(w, "%s the theme's fonts to the program %q\n", verb, app)
	}
}
