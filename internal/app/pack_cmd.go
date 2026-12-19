package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func runPack(ctx context.Context, args []string, stdout, stderr io.Writer) int {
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
		return runPackApply(ctx, svc, args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki pack: unknown subcommand %q\n", args[0])
		printPackUsage(stderr)
		return 2
	}
}

func runPackExport(ctx context.Context, svc *deploy.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	only := fs.String("only", "", "comma-separated modules to include (themes,wm,apps,packages)")
	name := fs.String("name", "", "pack name written to pack.yaml")
	desc := fs.String("desc", "", "pack description written to pack.yaml")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki pack [--json] export [--only=themes,wm,apps,packages] [--name=NAME] [--desc=DESC] <dir|out.tar.gz>")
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

func runPackApply(ctx context.Context, svc *deploy.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "plan pack install without modifying files")
	only := fs.String("only", "", "comma-separated modules to apply (themes,wm,apps,packages)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki pack [--json] apply [--dry-run] [--only=themes,wm,apps,packages] <dir|archive.tar.gz>")
		return 2
	}
	rep, err := svc.ApplyPack(ctx, deploy.PackOptions{
		Path:         fs.Arg(0),
		DryRun:       *dryRun,
		Modules:      splitPackOnlyFlag(*only),
		ExcludeLocal: true,
	})
	if err != nil {
		return deployError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatDeployPack(w, rep) })
}

func splitPackOnlyFlag(only string) []string {
	if strings.TrimSpace(only) == "" {
		return nil
	}
	return []string{only}
}

func formatPackExport(w io.Writer, rep deploy.PackExportReport) {
	kind := "directory"
	if rep.Archive {
		kind = "archive"
	}
	_, _ = fmt.Fprintf(w, "Exported pack %s (%s -> %s, modules=%s, files=%d)\n", rep.Name, kind, rep.Output, strings.Join(rep.Modules, ","), rep.Files)
}

func printPackUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki pack [--json] <export|apply>")
}
