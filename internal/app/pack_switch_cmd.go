package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// parsePackName reads the arguments of a command that takes one installed pack.
// The flags may follow the name too: that is how it is typed.
func parsePackName(fs *flag.FlagSet, args []string) (string, bool) {
	if err := fs.Parse(args); err != nil {
		return "", false
	}
	name := fs.Arg(0)
	if fs.NArg() > 0 {
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return "", false
		}
	}
	if name == "" || fs.NArg() != 0 {
		fs.Usage()
		return "", false
	}
	return name, true
}

func runPackSwitch(ctx context.Context, svc *deploy.Service, verb string, args []string, in Input, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(verb, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "Usage: kaiki pack [--json] %s [--dry-run] [--yes] <name>\n<name> is the one kaiki pack list shows.\n", verb)
	}
	dryRun := fs.Bool("dry-run", false, "show what would change without changing it")
	yes := fs.Bool("yes", false, "do not ask (required when not run from a terminal)")
	name, ok := parsePackName(fs, args)
	if !ok {
		return 2
	}
	opts := deploy.SwitchOptions{Name: name, On: verb == "enable", DryRun: *dryRun}
	if !opts.DryRun && !*yes {
		if code, ok := confirmPackSwitch(ctx, svc, verb, &opts, in, stderr); !ok {
			return code
		}
	}
	return reloadBarIfChanged(func() int {
		rep, err := svc.SwitchPack(ctx, opts)
		if !opts.DryRun {
			// Also after a failure: some files may have been switched before it.
			refreshAfterPack(ctx, rep.Actions, stderr)
		}
		if err != nil {
			return packSwitchError(stderr, verb, err)
		}
		return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatPackSwitch(w, rep) })
	})
}

func packSwitchError(stderr io.Writer, verb string, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki pack %s: %v\n", verb, err)
	if errors.Is(err, deploy.ErrPackNotInstalled) {
		return 2
	}
	return 1
}

func confirmPackSwitch(ctx context.Context, svc *deploy.Service, verb string, opts *deploy.SwitchOptions, in Input, stderr io.Writer) (int, bool) {
	plan, err := svc.SwitchPack(ctx, deploy.SwitchOptions{Name: opts.Name, On: opts.On, DryRun: true})
	if err != nil {
		return packSwitchError(stderr, verb, err), false
	}
	opts.Shown = &plan
	if plan.Unchanged {
		return 0, true // nothing to agree to
	}
	if !in.Terminal {
		_, _ = fmt.Fprintf(stderr, "kaiki pack %s: not running in a terminal; pass --yes to go on non-interactively (or --dry-run to preview)\n", verb)
		return 2, false
	}
	formatPackSwitch(stderr, plan)
	if !in.confirm(stderr, strings.ToUpper(verb[:1])+verb[1:]+" this pack? Undo with kaiki deploy rollback. [y/N] ") {
		_, _ = fmt.Fprintf(stderr, "kaiki pack %s: aborted, nothing changed\n", verb)
		return 1, false
	}
	return 0, true
}

func formatPackSwitch(w io.Writer, rep deploy.SwitchReport) {
	name, state := strings.TrimSpace(rep.Name+" "+rep.PackVersion), "disabled"
	if rep.Enabled {
		state = "enabled"
	}
	switch {
	case rep.Unchanged:
		_, _ = fmt.Fprintf(w, "Pack %s is %s already, nothing changed\n", name, state)
	case rep.DryRun:
		_, _ = fmt.Fprintf(w, "Dry-run: pack %s would be %s\n", name, state)
	default:
		_, _ = fmt.Fprintf(w, "Pack %s is %s (snapshot=%s)\n", name, state, rep.SnapshotID)
	}
	if rep.Resumed {
		_, _ = fmt.Fprintln(w, "  An earlier switch did not finish; this one goes on from there.")
	}
	for _, a := range rep.Actions {
		_, _ = fmt.Fprintf(w, "  [%-13s] %-12s %s (%s)\n", a.Status, a.Name, a.Path, a.Detail)
	}
	printBindConflicts(w, rep.BindConflicts, filepath.Join(kaikiConfigRoot(), "hypr"))
	for _, note := range rep.Notes {
		_, _ = fmt.Fprintf(w, "Note: %s\n", note)
	}
	formatInForce(w, rep)
}

func formatInForce(w io.Writer, rep deploy.SwitchReport) {
	if len(rep.InForce) == 0 && !rep.Session {
		return
	}
	_, _ = fmt.Fprintln(w, "What a disabled pack still does:")
	for _, f := range rep.InForce {
		line := f.Does
		if f.Path != "" {
			line = f.Path + ": " + f.Does
		}
		_, _ = fmt.Fprintf(w, "  %s\n", line)
	}
	if rep.Session {
		_, _ = fmt.Fprintln(w, "  programs its Hyprland files started and environment variables they set last until your next login")
	}
}
