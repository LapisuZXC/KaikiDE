package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/gitrepo"
)

func runPack(ctx context.Context, args []string, in Input, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printPackUsage(stdout)
		return 0
	}
	svc := buildDeployService()
	switch args[0] {
	case "export":
		return runPackExport(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "apply":
		return runPackApply(ctx, svc, args[1:], in, asJSON, stdout, stderr)
	case "remove":
		return runPackRemove(ctx, svc, args[1:], in, asJSON, stdout, stderr)
	case "enable", "disable":
		return runPackSwitch(ctx, svc, args[0], args[1:], in, asJSON, stdout, stderr)
	case "list":
		return runPackList(ctx, svc, args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki pack: unknown subcommand %q\n", args[0])
		printPackUsage(stderr)
		return 2
	}
}

func runPackExport(ctx context.Context, svc *deploy.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	only := fs.String("only", "", "comma-separated modules to include (themes,wm,apps,packages,plugins)")
	name := fs.String("name", "", "pack name written to pack.yaml")
	desc := fs.String("desc", "", "pack description written to pack.yaml")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki pack [--json] export [--only=themes,wm,apps,packages,plugins] [--name=NAME] [--desc=DESC] <dir|out.tar.gz>")
		return 2
	}
	rep, err := svc.ExportPack(ctx, deploy.PackExportOptions{
		Output:      fs.Arg(0),
		Name:        *name,
		Description: *desc,
		Modules:     splitPackOnlyFlag(*only),
	})
	if err != nil {
		return deployError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatPackExport(w, rep) })
}

const packApplyUsage = "Usage: kaiki pack [--json] apply [--dry-run] [--yes] [--only=themes,wm,apps,packages,config,plugins] [--pack=NAME] [--replace-config=DIR[,DIR]] [--replace-edited=all|FILE[,FILE]] [--take-over] <dir|archive.tar.gz|git-url>"

// packApplyFlags fills opts with what the command line says and returns the
// pack's source.
func packApplyFlags(args []string, opts *deploy.PackOptions, stderr io.Writer) (src string, yes, ok bool) {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "plan pack install without modifying files")
	agreed := fs.Bool("yes", false, "apply without asking (required when not run from a terminal)")
	only := fs.String("only", "", "comma-separated modules to apply (themes,wm,apps,packages,config,plugins)")
	pack := fs.String("pack", "", "apply packs/NAME of a shared pack repository instead of a pack at its root")
	replaceConfig := fs.String("replace-config", "", "comma-separated config/DIR directories the pack may write although ~/.config/DIR holds your own files (each replaced file is kept as <file>.kaiki-backup)")
	replaceEdited := fs.String("replace-edited", "", "comma-separated files of the pack to overwrite although you changed them since it wrote them, or all (your versions are kept in the pack's directory of saved files)")
	takeOver := fs.Bool("take-over", false, "write files another installed pack owns and make this pack their owner")
	if err := fs.Parse(args); err != nil {
		return "", false, false
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, packApplyUsage)
		return "", false, false
	}
	// The name is checked before the clone, so a typo costs no fetch.
	if flagWasSet(fs, "pack") {
		if err := deploy.ValidatePackName(*pack); err != nil {
			_ = deployError(stderr, err)
			return "", false, false
		}
	}
	opts.Pack = *pack
	opts.DryRun = *dryRun
	opts.Modules = splitPackOnlyFlag(*only)
	opts.ReplaceConfig = splitCommaList(*replaceConfig)
	opts.ReplaceEdited = splitFileList(*replaceEdited)
	opts.TakeOver = *takeOver
	return fs.Arg(0), *agreed, true
}

func runPackApply(ctx context.Context, svc *deploy.Service, args []string, in Input, asJSON bool, stdout, stderr io.Writer) int {
	var opts deploy.PackOptions
	src, yes, ok := packApplyFlags(args, &opts, stderr)
	if !ok {
		return 2
	}
	from, cleanup, err := resolvePackSource(ctx, src)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki pack: %v\n", err)
		return 1
	}
	defer cleanup()
	opts.Path, opts.Source = from.Path, from.Source
	if !opts.DryRun && !yes {
		if code, ok := confirmPackPlan(ctx, svc, &opts, in, stderr); !ok {
			return code
		}
	}
	theme := activeThemeID()
	// A pack can install plugins, and with them bar buttons.
	return reloadBarIfChanged(func() int {
		rep, err := svc.ApplyPack(ctx, opts)
		if !opts.DryRun {
			// Also after a failure: the binds whose file is gone should go.
			refreshAfterPack(ctx, rep.Actions, stderr, tellKaikid)
		}
		if err != nil {
			return deployError(stderr, err)
		}
		noteActiveTheme(rep.Actions, &rep.Notes, theme)
		return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatDeployPack(w, rep) })
	})
}

// resolvePackSource clones a pack published as a git repository (a Neovim
// config, a language pack), the way kaiki theme import takes a theme
// repository; a local directory or archive is used as it is. The clone is
// planned and applied once, so the plan the user agrees to is what is written.
func resolvePackSource(ctx context.Context, src string) (deploy.PackOptions, func(), error) {
	opts := deploy.PackOptions{Path: src}
	if !gitrepo.IsURL(src) {
		return opts, func() {}, nil
	}
	dir, cleanup, err := gitrepo.Clone(ctx, src)
	if err != nil {
		return opts, nil, err
	}
	opts.Path, opts.Source = dir, src
	return opts, cleanup, nil
}

// confirmPackPlan shows the dry-run plan and asks before anything is written. A
// pack can replace hypr/user.lua, which Hyprland runs, and install a plugin
// whose bar buttons run programs; the plan names each of those programs. So
// without a terminal there is nobody to agree and it refuses, as kaiki deploy
// apply does.
func confirmPackPlan(ctx context.Context, svc *deploy.Service, opts *deploy.PackOptions, in Input, stderr io.Writer) (int, bool) {
	planOpts := *opts
	planOpts.DryRun = true
	plan, err := svc.ApplyPack(ctx, planOpts)
	if err != nil {
		return deployError(stderr, err), false
	}
	if !in.Terminal {
		_, _ = fmt.Fprintln(stderr, "kaiki pack apply: not running in a terminal; pass --yes to apply non-interactively (or --dry-run to preview)")
		return 2, false
	}
	opts.Shown = new(deploy.PackReport)
	*opts.Shown = plan // without the note, which the service does not make
	noteActiveTheme(plan.Actions, &plan.Notes, activeThemeID())
	formatDeployPack(stderr, plan)
	if !in.confirm(stderr, "Apply this pack? A snapshot is taken first; undo with kaiki deploy rollback. [y/N] ") {
		_, _ = fmt.Fprintln(stderr, "kaiki pack apply: aborted, nothing changed")
		return 1, false
	}
	return 0, true
}

// flagWasSet tells --pack= (an empty name, a mistake to report) from no
// --pack at all.
func flagWasSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

func splitPackOnlyFlag(only string) []string {
	if strings.TrimSpace(only) == "" {
		return nil
	}
	return []string{only}
}

func splitCommaList(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if item := strings.TrimSpace(part); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// splitFileList is splitCommaList for paths: a comma in one is given as "\,".
func splitFileList(raw string) []string {
	const comma = "\x00" // in no path
	files := splitCommaList(strings.ReplaceAll(raw, `\,`, comma))
	for i := range files {
		files[i] = strings.ReplaceAll(files[i], comma, ",")
	}
	return files
}

// fileArgument is path as splitFileList and a shell take it.
func fileArgument(path string) string {
	path = strings.ReplaceAll(path, ",", `\,`)
	plain := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("/._-+:@%~", r)
	}
	if strings.IndexFunc(path, func(r rune) bool { return !plain(r) }) < 0 {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func formatPackExport(w io.Writer, rep deploy.PackExportReport) {
	kind := "directory"
	if rep.Archive {
		kind = "archive"
	}
	_, _ = fmt.Fprintf(w, "Exported pack %s (%s -> %s, modules=%s, files=%d)\n", rep.Name, kind, rep.Output, strings.Join(rep.Modules, ","), rep.Files)
	for _, note := range rep.Notes {
		_, _ = fmt.Fprintf(w, "Note: %s\n", note)
	}
}

func printPackUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki pack [--json] <export|apply|list|enable|disable|remove>\n\napply takes a pack directory, a .tar.gz archive or a git URL (https://, ssh://, git@, file://).\nA shared repository keeps one pack per folder of packs/: list shows them, apply --pack=NAME applies one. Without a source, list shows the installed packs.\nA pack leaves a ~/.config/DIR that holds your own files alone; apply --replace-config=DIR lets it in.\nremove takes an installed pack away again, by the name list shows, and says what stays; --dry-run only says it.\ndisable switches off the Hyprland files and plugins of an installed pack and says what of it still works; enable switches them on again.")
}
