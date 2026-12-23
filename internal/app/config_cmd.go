package app

import (
	"context"
	"fmt"
	"io"
)

const configUsage = "Usage: kaiki config explain [--json] [domain[.field]]"

func printConfigHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, configUsage)
	_, _ = fmt.Fprintln(w, "\n`explain` prints every effective setting with the layer that set it and the")
	_, _ = fmt.Fprintln(w, "file to edit: field, value, layer, file. The layers, lowest first: default")
	_, _ = fmt.Fprintln(w, "(built in), theme (the active theme's file), user (a global key in a")
	_, _ = fmt.Fprintln(w, "~/.config/kaiki file), user-theme (a themes.<id> entry there) and local")
	_, _ = fmt.Fprintln(w, "(~/.config/kaiki/local.json, this machine only).")
	_, _ = fmt.Fprintf(w, "\nDomains: %s. Name one, or one field of it (anim.speed), to narrow the\nlist. Every key is described in docs/config.md.\n", explainDomainNames())
}

func runConfig(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		printConfigHelp(stdout)
		return 0
	}
	switch args[0] {
	case "explain":
		return runConfigExplain(ctx, args[1:], stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki config: unknown subcommand %q\n%s\n", args[0], configUsage)
		return 2
	}
}
