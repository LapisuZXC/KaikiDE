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

const packRemoveUsage = "Usage: kaiki pack [--json] remove [--dry-run] [--yes] <name>\n<name> is the one kaiki pack list shows."

func runPackRemove(ctx context.Context, svc *deploy.Service, args []string, in Input, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "plan the removal without modifying files")
	yes := fs.Bool("yes", false, "remove without asking (required when not run from a terminal)")
	fs.Usage = func() { _, _ = fmt.Fprintln(stderr, packRemoveUsage) }
	name, ok := parsePackName(fs, args)
	if !ok {
		return 2
	}
	opts := deploy.RemoveOptions{Name: name, DryRun: *dryRun}
	if !opts.DryRun && !*yes {
		if code, ok := confirmPackRemoval(ctx, svc, &opts, in, stderr); !ok {
			return code
		}
	}
	return removePack(ctx, svc, opts, asJSON, stdout, stderr)
}

func removePack(ctx context.Context, svc *deploy.Service, opts deploy.RemoveOptions, asJSON bool, stdout, stderr io.Writer) int {
	theme := activeThemeID() // its file may be gone afterwards
	return reloadBarIfChanged(func() int {
		rep, err := svc.RemovePack(ctx, opts)
		if !opts.DryRun {
			// Also after a failure: the binds whose file is gone should go.
			refreshAfterPack(ctx, rep.Actions, stderr)
		}
		if err != nil {
			return packRemoveError(stderr, err)
		}
		noteActiveTheme(rep.Actions, &rep.Notes, theme)
		return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatPackRemove(w, rep) })
	})
}

func packRemoveError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki pack remove: %v\n", err)
	if errors.Is(err, deploy.ErrPackNotInstalled) {
		return 2
	}
	return 1
}

func confirmPackRemoval(ctx context.Context, svc *deploy.Service, opts *deploy.RemoveOptions, in Input, stderr io.Writer) (int, bool) {
	plan, err := svc.RemovePack(ctx, deploy.RemoveOptions{Name: opts.Name, DryRun: true})
	if err != nil {
		return packRemoveError(stderr, err), false
	}
	if !in.Terminal {
		_, _ = fmt.Fprintln(stderr, "kaiki pack remove: not running in a terminal; pass --yes to remove non-interactively (or --dry-run to preview)")
		return 2, false
	}
	opts.Shown = new(deploy.RemoveReport)
	*opts.Shown = plan // without the note, which the service does not make
	noteActiveTheme(plan.Actions, &plan.Notes, activeThemeID())
	formatPackRemove(stderr, plan)
	if !in.confirm(stderr, "Remove this pack? A snapshot is taken first; undo with kaiki deploy rollback. [y/N] ") {
		_, _ = fmt.Fprintln(stderr, "kaiki pack remove: aborted, nothing changed")
		return 1, false
	}
	return 0, true
}

func activeThemeID() string {
	id, err := buildThemeService().CurrentID()
	if err != nil {
		return ""
	}
	return id
}

// noteActiveTheme warns when the theme in use goes with the pack: the desktop
// keeps its colors until the next switch and cannot load it again.
func noteActiveTheme(actions []deploy.ActionResult, notes *[]string, id string) {
	if id == "" {
		return
	}
	file := filepath.Join(kaikiConfigRoot(), "kaiki", "themes", id+".json")
	for _, a := range actions {
		if a.Path == file && (a.Status == "removed" || a.Status == "would-remove") {
			*notes = append(*notes, fmt.Sprintf("the active theme %s came with this pack and goes; its colors stay until the next kaiki theme switch", id))
		}
	}
}

// formatPackRemove says what stays as plainly as what goes.
func formatPackRemove(w io.Writer, rep deploy.RemoveReport) {
	verb, leaves := "Removed", "What stays:"
	if rep.DryRun {
		verb, leaves = "Dry-run: remove", "What would stay:"
	}
	_, _ = fmt.Fprintf(w, "%s pack %s (removed=%d restored=%d snapshot=%s)\n", verb, strings.TrimSpace(rep.Name+" "+rep.PackVersion), rep.Removed, rep.Restored, rep.SnapshotID)
	if rep.Resumed {
		_, _ = fmt.Fprintln(w, "  An earlier removal did not finish; this one goes on from there.")
	}
	for _, a := range rep.Actions {
		target := a.Path
		if a.Detail != "" {
			target += " (" + a.Detail + ")"
		}
		_, _ = fmt.Fprintf(w, "  [%-13s] %-12s %s\n", a.Status, a.Name, target)
	}
	formatPackMoved(w, rep)
	for _, note := range rep.Notes {
		_, _ = fmt.Fprintf(w, "Note: %s\n", note)
	}
	stays := packRemoveLeftovers(rep, "packages that came with the pack")
	if len(stays) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, leaves)
	for _, line := range stays {
		_, _ = fmt.Fprintf(w, "  %s\n", line)
	}
}

func formatPackMoved(w io.Writer, rep deploy.RemoveReport) {
	moved := "Moved"
	if rep.DryRun {
		moved = "Would move"
	}
	for _, r := range rep.Returned {
		_, _ = fmt.Fprintf(w, "%s belongs to pack %s again\n", r.Path, r.Pack)
	}
	for _, s := range rep.Saved {
		_, _ = fmt.Fprintf(w, "%s your edited %s to %s\n", moved, s.Path, s.SavedAs)
	}
}

func packRemoveLeftovers(rep deploy.RemoveReport, packages string) []string {
	var lines []string
	for _, dir := range rep.KeptDirs {
		lines = append(lines, fmt.Sprintf("%s, the whole directory: %s", dir.Path, dir.Reason))
	}
	for _, f := range rep.Kept {
		line := f.Path + ": " + f.Reason
		if f.Prior != "" {
			line += "; the version from before the pack is " + f.Prior
		}
		lines = append(lines, line)
	}
	if names := append(append([]string{}, rep.Packages...), rep.AURPackages...); len(names) > 0 {
		joined := strings.Join(names, " ")
		lines = append(lines,
			packages+" (kaiki uninstalls none): "+joined,
			"  see what removing them would take along: pacman -Rs --print "+joined)
	}
	if rep.Session {
		lines = append(lines, "programs its Hyprland files started and environment variables they set, until your next login")
	}
	return lines
}
