package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func buildDeployService() *deploy.Service {
	home, _ := os.UserHomeDir()
	return deploy.New(deploy.Deps{
		HomeDir:        home,
		ConfigDir:      kaikiConfigRoot(),
		DataDir:        kaikiDataDir(),
		StateDir:       kaikiStateDir(),
		RuntimeDir:     os.Getenv("XDG_RUNTIME_DIR"),
		WaylandDisplay: os.Getenv("WAYLAND_DISPLAY"),
		LoginShell:     os.Getenv("SHELL"),
		ZDotDir:        os.Getenv("ZDOTDIR"),
		OMBRepo:        os.Getenv("KAIKI_OMB_REPO"),
		Version:        Version,
		Runner:         execRunner{},
		LookPath:       exec.LookPath,
		// hypridle.conf follows the desktop settings, so a deploy does not
		// put the shipped idle times back over the user's.
		IdleTimeouts: desktopIdleTimeouts,
		ApplyTheme: func(ctx context.Context, dryRun bool) error {
			_, err := buildThemeService().Apply(ctx, "", theme.ApplyOptions{DryRun: dryRun, NoNotify: true})
			return err
		},
		ApplyAnim: func(ctx context.Context, dryRun bool) error {
			_, err := buildAnimService().Apply(ctx, anim.ApplyOptions{DryRun: dryRun, Quiet: true})
			return err
		},
	})
}

func runDeploy(ctx context.Context, args []string, in Input, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printDeployUsage(stdout)
		return 0
	}
	svc := buildDeployService()
	switch args[0] {
	case "status":
		return runDeployStatus(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "apply":
		return runDeployApply(ctx, svc, args[1:], in, asJSON, stdout, stderr)
	case "pack":
		// Removed in 0.3 and not forwarded: it applied a pack without the plan
		// and the question, and a silent alias would keep scripts doing that.
		_, _ = fmt.Fprintln(stderr, "`kaiki deploy pack` was removed; use `kaiki pack apply <path>`")
		return 2
	case "rollback":
		return runDeployRollback(ctx, svc, args[1:], in, asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki deploy: unknown subcommand %q\n", args[0])
		printDeployUsage(stderr)
		return 2
	}
}

func runDeployStatus(ctx context.Context, svc *deploy.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, leafUsage("deploy status"), stderr) {
		return 2
	}
	rep, err := svc.Status(ctx)
	if err != nil {
		return deployError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatDeployStatus(w, rep) })
}

// shellsFlag is --with-shell: alone it means the login shell, with a value the
// shells it names.
type shellsFlag []deploy.Shell

func (f *shellsFlag) String() string { return "" }

// IsBoolFlag lets the flag stand without a value.
func (f *shellsFlag) IsBoolFlag() bool { return true }

func (f *shellsFlag) Set(value string) error {
	switch value {
	case "true":
		*f = shellsFlag{deploy.LoginShell(os.Getenv("SHELL"))}
		return nil
	case "false":
		*f = nil
		return nil
	}
	shells, err := deploy.ParseShells(value)
	*f = shells
	return err
}

func runDeployApply(ctx context.Context, svc *deploy.Service, args []string, in Input, asJSON bool, stdout, stderr io.Writer) int {
	usage := leafUsage("deploy apply")
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(stderr)
	profile := fs.String("profile", "base", "comma-separated profiles (base; extras is deprecated and does nothing)")
	dryRun := fs.Bool("dry-run", false, "plan deploy without modifying files")
	yes := fs.Bool("yes", false, "apply without asking (required when not run from a terminal)")
	var withShell shellsFlag
	fs.Var(&withShell, "with-shell", "set up your login shell, or a list: --with-shell=bash,zsh,fish")
	withAutostart := fs.Bool("with-autostart", false, "start Hyprland on TTY1 login via ~/.bash_profile")
	skipOMB := fs.Bool("skip-omb", false, "with bash in --with-shell: do not clone oh-my-bash")
	skipSystemd := fs.Bool("skip-systemd", false, "skip systemd user unit enablement")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), usage, stderr) {
		return 2
	}
	opts := deploy.ApplyOptions{
		Profiles:    []string{*profile},
		DryRun:      *dryRun,
		Shells:      withShell,
		Autostart:   *withAutostart,
		SkipOMB:     *skipOMB,
		SkipSystemd: *skipSystemd,
	}
	if !opts.DryRun && !*yes {
		if code, ok := confirmDeployPlan(ctx, svc, &opts, in, stderr); !ok {
			return code
		}
	}
	rep, err := svc.Apply(ctx, opts)
	if err != nil {
		return deployError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatDeployApply(w, rep) })
}

// confirmDeployPlan shows the dry-run plan and asks before anything is written. Without a
// terminal there is nobody to ask, so it refuses rather than change files unasked.
func confirmDeployPlan(ctx context.Context, svc *deploy.Service, opts *deploy.ApplyOptions, in Input, stderr io.Writer) (int, bool) {
	if !in.Terminal {
		_, _ = fmt.Fprintln(stderr, "kaiki deploy apply: not running in a terminal; pass --yes to apply non-interactively (or --dry-run to preview)")
		return 2, false
	}
	planOpts := *opts
	planOpts.DryRun = true
	plan, err := svc.Apply(ctx, planOpts)
	if err != nil {
		return deployError(stderr, err), false
	}
	formatDeployApply(stderr, plan)
	if !in.confirm(stderr, "Apply these changes? A snapshot is taken first; undo with kaiki deploy rollback. [y/N] ") {
		_, _ = fmt.Fprintln(stderr, "kaiki deploy apply: aborted, nothing changed")
		return 1, false
	}
	opts.Shown = &plan
	return 0, true
}

func runDeployRollback(ctx context.Context, svc *deploy.Service, args []string, in Input, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	fs.SetOutput(stderr)
	snapshot := fs.String("snapshot", "", "snapshot ID to restore (default: latest)")
	all := fs.Bool("all", false, "undo every deploy and pack, back to before the first one; files you changed since are kept")
	dryRun := fs.Bool("dry-run", false, "plan rollback without modifying files")
	yes := fs.Bool("yes", false, "with --all: do not ask (required when not run from a terminal)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), leafUsage("deploy rollback"), stderr) {
		return 2
	}
	if *all && *snapshot != "" {
		_, _ = fmt.Fprintln(stderr, "kaiki deploy rollback: --all undoes every snapshot; leave out --snapshot")
		return 2
	}
	opts := deploy.RollbackOptions{SnapshotID: *snapshot, DryRun: *dryRun, All: *all}
	if opts.All && !opts.DryRun && !*yes {
		if code, ok := confirmRollbackAll(ctx, svc, &opts, in, stderr); !ok {
			return code
		}
	}
	// A rollback can take plugins, and with them bar buttons, away.
	return reloadBarIfChanged(func() int {
		rep, err := svc.Rollback(ctx, opts)
		if err != nil {
			return deployError(stderr, err)
		}
		refreshAfterPack(ctx, rep.Actions, stderr, tellKaikid)
		return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatDeployRollback(w, rep) })
	})
}

// confirmRollbackAll shows what a rollback of every run would do and asks.
func confirmRollbackAll(ctx context.Context, svc *deploy.Service, opts *deploy.RollbackOptions, in Input, stderr io.Writer) (int, bool) {
	if !in.Terminal {
		_, _ = fmt.Fprintln(stderr, "kaiki deploy rollback --all: not running in a terminal; pass --yes to undo everything non-interactively (or --dry-run to preview)")
		return 2, false
	}
	plan, err := svc.Rollback(ctx, deploy.RollbackOptions{All: true, DryRun: true})
	if err != nil {
		return deployError(stderr, err), false
	}
	formatDeployRollback(stderr, plan)
	if !in.confirm(stderr, "Undo every deploy and pack? The snapshots are deleted afterwards. [y/N] ") {
		_, _ = fmt.Fprintln(stderr, "kaiki deploy rollback: aborted, nothing changed")
		return 1, false
	}
	opts.Shown = &plan
	return 0, true
}

func deployError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki deploy: %v\n", err)
	if errors.Is(err, deploy.ErrUnknownProfile) || errors.Is(err, deploy.ErrSnapshotNotFound) || errors.Is(err, deploy.ErrInvalidPack) {
		return 2
	}
	return 1
}

func formatDeployStatus(w io.Writer, rep deploy.StatusReport) {
	_, _ = fmt.Fprintf(w, "Configured:     %v (profiles=%s)\n", rep.Configured, strings.Join(rep.Profiles, ","))
	_, _ = fmt.Fprintf(w, "Snapshots:      %d (latest=%s)\n", rep.SnapshotCount, rep.LatestSnapshot)
	_, _ = fmt.Fprintf(w, "Shell:          oh-my-bash=%v bashrc_fenced=%v zshrc_fenced=%v fish=%v\n", rep.OMBInstalled, rep.BashrcFenced, rep.ZshrcFenced, rep.FishConfigured)
	units := make([]string, 0, len(rep.SystemdEnabled))
	for k := range rep.SystemdEnabled {
		units = append(units, k)
	}
	sort.Strings(units)
	for _, u := range units {
		_, _ = fmt.Fprintf(w, "Unit %-19s enabled=%v\n", u+":", rep.SystemdEnabled[u])
	}
	fonts := make([]string, 0, len(rep.Fonts))
	for k := range rep.Fonts {
		fonts = append(fonts, k)
	}
	sort.Strings(fonts)
	for _, f := range fonts {
		_, _ = fmt.Fprintf(w, "Font %-24s %s\n", f+":", rep.Fonts[f])
	}
}

func formatDeployApply(w io.Writer, rep deploy.ApplyReport) {
	verb := "Applied"
	if rep.DryRun {
		verb = "Dry-run"
	}
	_, _ = fmt.Fprintf(w, "%s deploy (profiles=%s snapshot=%s omb_cloned=%v)\n", verb, strings.Join(rep.Profiles, ","), rep.SnapshotID, rep.OMBCloned)
	for _, a := range rep.Actions {
		target := a.Path
		switch {
		case target == "":
			target = a.Detail
		case a.Detail != "":
			target += " (" + a.Detail + ")"
		}
		_, _ = fmt.Fprintf(w, "  [%-9s] %-14s %s\n", a.Status, a.Name, target)
	}
}

func formatDeployPack(w io.Writer, rep deploy.PackReport) {
	verb := "Applied"
	if rep.DryRun {
		verb = "Dry-run"
	}
	source := rep.PackPath
	if rep.Pack != "" {
		source = rep.Pack + " from " + rep.PackPath
	}
	removed := ""
	if rep.Removed > 0 {
		removed = fmt.Sprintf(" removed=%d", rep.Removed)
	}
	_, _ = fmt.Fprintf(w, "%s pack %s (replaced=%d added=%d%s snapshot=%s)\n", verb, source, rep.Replaced, rep.Added, removed, rep.SnapshotID)
	formatPackAbout(w, rep)
	for _, a := range rep.Actions {
		_, _ = fmt.Fprintf(w, "  [%-9s] [%-8s] %-14s %s\n", a.Status, a.Detail, a.Name, a.Path)
	}
	formatPackTakenOver(w, rep)
	formatPackConfigSkipped(w, rep)
	formatPackBackups(w, rep)
	formatPackEdited(w, rep)
	formatPackDropped(w, rep)
	formatPackBuiltinTargets(w, rep)
	formatPackTargets(w, rep)
	formatPackFontApps(w, rep)
	formatPackPlugins(w, rep)
	for _, note := range rep.Notes {
		_, _ = fmt.Fprintf(w, "Note: %s\n", note)
	}
	formatPackBindConflicts(w, rep)
	formatPackPackages(w, rep)
	// Last, so they are what the user reads just before the question and
	// what is left on screen after the apply; the prefix marks them as the
	// pack author's words, not kaiki's.
	for _, note := range rep.PackNotes {
		_, _ = fmt.Fprintf(w, "Note from the pack: %s\n", note)
	}
}

// formatPackTakenOver names each file --take-over moves here and its old owner.
func formatPackTakenOver(w io.Writer, rep deploy.PackReport) {
	verb := "Took over"
	if rep.DryRun {
		verb = "Would take over"
	}
	for _, taken := range rep.TakenOver {
		_, _ = fmt.Fprintf(w, "%s %s from pack %s\n", verb, taken.Path, taken.Pack)
	}
}

// formatPackConfigSkipped names each config directory the pack stayed out
// of, with the files that kept it out and the flag that lets it in.
func formatPackConfigSkipped(w io.Writer, rep deploy.PackReport) {
	verb := "Skipped"
	if rep.DryRun {
		verb = "Would skip"
	}
	for _, skip := range rep.ConfigSkipped {
		line := fmt.Sprintf("%s config/%s: %s", verb, skip.Dir, skip.Reason)
		if len(skip.Existing) > 0 {
			line += fmt.Sprintf(" (%s: %s", skip.Path, strings.Join(skip.Existing, ", "))
			if skip.More {
				line += ", ..."
			}
			line += ")"
		}
		_, _ = fmt.Fprintln(w, line)
		if skip.NewVersion != "" {
			_, _ = fmt.Fprintf(w, "  The pack's new version: %s\n", skip.NewVersion)
		}
		switch {
		case !skip.Replaceable:
		case skip.NewVersion != "":
			_, _ = fmt.Fprintf(w, "  To take it, with your versions of its files kept elsewhere: --replace-config=%s\n", skip.Dir)
		default:
			_, _ = fmt.Fprintf(w, "  To replace them, each kept as <file>.kaiki-backup: --replace-config=%s\n", skip.Dir)
		}
	}
}

// formatPackBackups names the user files kept before the pack replaced them,
// in the words a theme switch uses for its own backups.
func formatPackBackups(w io.Writer, rep deploy.PackReport) {
	verb := "Kept"
	if rep.DryRun {
		verb = "Would keep"
	}
	for _, backup := range rep.Backups {
		_, _ = fmt.Fprintf(w, "%s your previous %s as %s\n", verb, backupBase(backup), backup)
	}
}

// formatPackAbout prints what the pack says about itself in pack.json.
func formatPackAbout(w io.Writer, rep deploy.PackReport) {
	if rep.Description == "" && rep.PackVersion == "" && rep.Homepage == "" {
		return
	}
	about := strings.TrimSpace(rep.PackName + " " + rep.PackVersion)
	if rep.Description != "" {
		about += ": " + rep.Description
	}
	_, _ = fmt.Fprintf(w, "  %s\n", about)
	if rep.Homepage != "" {
		_, _ = fmt.Fprintf(w, "  %s\n", rep.Homepage)
	}
}

// formatPackBindConflicts warns about keys the pack binds on top of binds
// the user already has. It never stops the apply: the check reads Lua as
// text, so it can miss a bind or name one that is not loaded.
func formatPackBindConflicts(w io.Writer, rep deploy.PackReport) {
	hyprDir := "~/.config/hypr"
	for _, a := range rep.Actions {
		if a.Name == "hypr-user-d" {
			hyprDir = filepath.Dir(filepath.Dir(a.Path))
			break
		}
	}
	printBindConflicts(w, rep.BindConflicts, hyprDir+" after the apply")
}

func printBindConflicts(w io.Writer, conflicts []deploy.BindConflict, where string) {
	if len(conflicts) == 0 {
		return
	}
	for _, c := range conflicts {
		line := fmt.Sprintf("Warning: %s is already bound in %s", c.Keys, c.File)
		if c.Description != "" {
			line += ": " + c.Description
		}
		_, _ = fmt.Fprintln(w, line)
	}
	_, _ = fmt.Fprintf(w, "  Hyprland runs every bind of a key: change one of them in %s (a static, best-effort check)\n", where)
}

// formatPackPackages shows the packages a pack needs. KaikiDE never runs
// pacman (no sudo for user configuration), so the user installs them. AUR
// packages get a line of their own: one AUR name on the pacman line makes the
// whole command fail with "target not found". Once the apply has recorded the
// lists, scripts/install.sh can install them too, so it is named last.
func formatPackPackages(w io.Writer, rep deploy.PackReport) {
	pkgs, aur := rep.Packages, rep.AURPackages
	if len(pkgs) == 0 && len(aur) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "Packages this pack needs (kaiki does not install them): %s\n", strings.Join(slices.Concat(pkgs, aur), " "))
	if len(pkgs) > 0 {
		_, _ = fmt.Fprintf(w, "  Install from the official repos: sudo pacman -S --needed %s\n", strings.Join(pkgs, " "))
	}
	if len(aur) > 0 {
		_, _ = fmt.Fprintf(w, "  AUR (with your helper): paru -S --needed %s\n", strings.Join(aur, " "))
	} else {
		_, _ = fmt.Fprintln(w, "  AUR packages need an AUR helper instead, e.g. paru -S --needed <name>")
	}
	if lists := recordedPackageLists(rep); len(lists) > 0 {
		_, _ = fmt.Fprintf(w, "  Or, from a KaikiDE checkout: ./scripts/install.sh --only-packages (installs the packages listed in %s)\n", strings.Join(lists, " and "))
	}
}

// recordedPackageLists are the package lists an apply wrote; a dry run wrote
// none, so it has nothing for install.sh to read yet.
func recordedPackageLists(rep deploy.PackReport) []string {
	var lists []string
	for _, a := range rep.Actions {
		if a.Status == "applied" && (a.Name == "pkg-user-list" || a.Name == "pkg-aur-list") {
			lists = append(lists, a.Path)
		}
	}
	// The plan is sorted by path; name pkg_user.lst first, as the docs do.
	slices.Reverse(lists)
	return lists
}

func formatDeployRollback(w io.Writer, rep deploy.RollbackReport) {
	verb := "Rolled back"
	if rep.DryRun {
		verb = "Dry-run rollback"
	}
	what := "snapshot " + rep.SnapshotID
	if rep.Snapshots > 0 {
		what = fmt.Sprintf("all %d snapshots", rep.Snapshots)
	}
	_, _ = fmt.Fprintf(w, "%s %s (restored=%d removed=%d kept=%d omb_removed=%v)\n", verb, what, rep.Restored, rep.Removed, rep.Kept, rep.OMBRemoved)
	for _, a := range rep.Actions {
		target := a.Path
		if a.Detail != "" {
			target += " (" + a.Detail + ")"
		}
		_, _ = fmt.Fprintf(w, "  [%-13s] %-10s %s\n", a.Status, a.Name, target)
	}
}

func printDeployUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki deploy [--json] <status|apply|rollback>")
}
