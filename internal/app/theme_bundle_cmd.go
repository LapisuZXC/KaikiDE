package app

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/gitrepo"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func runThemeExport(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	id, outPath, rawFlag, ok := parseThemeExportArgs(args, stderr)
	if !ok {
		return 2
	}
	if strings.TrimSpace(id) == "" {
		cur, err := svc.CurrentID()
		if err != nil {
			return themeError(stderr, err)
		}
		id = cur
	}
	if outPath == "" {
		outPath = id + ".kaiki-theme.tar.gz"
	}
	if absOut, err := filepath.Abs(outPath); err == nil {
		outPath = absOut
	}

	var rep theme.ExportReport
	used, err := tryDaemonCall(ctx, protocol.MethodThemeExport, themeExportParams{
		ID:     id,
		Output: outPath,
		Raw:    rawFlag,
	}, &rep)
	if !used {
		activeID, _ := svc.CurrentID()
		opts := buildThemeExportOptions(id, activeID, buildOverlayManager(), buildAnimService(), rawFlag)
		rep, err = svc.Export(ctx, id, outPath, opts)
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) {
		_, _ = fmt.Fprintf(
			w,
			"Exported theme %s -> %s (%d bytes · wallpapers=%d logos=%d fonts=%d cursors=%d)\n",
			rep.ThemeID, rep.OutputPath, rep.Bytes, rep.Wallpapers, rep.Logos, rep.Fonts, rep.Cursors,
		)
	})
}

func parseThemeExportArgs(args []string, stderr io.Writer) (id, outPath string, rawFlag, ok bool) {
	var pos []string
	for _, arg := range args {
		if arg == "--raw" {
			rawFlag = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			_, _ = fmt.Fprintf(stderr, "kaiki theme export: unknown flag %q\n", arg)
			return "", "", false, false
		}
		pos = append(pos, arg)
	}
	if len(pos) > 2 {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme export"))
		return "", "", false, false
	}
	if len(pos) >= 1 {
		id = pos[0]
	}
	if len(pos) == 2 {
		outPath = pos[1]
	}
	return id, outPath, rawFlag, true
}

func runThemeImport(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	srcPath, opts, ok := parseThemeImportArgs(args, stderr)
	if !ok {
		return 2
	}
	srcPath, cleanup, err := resolveImportSource(ctx, srcPath)
	if err != nil {
		return themeError(stderr, err)
	}
	defer cleanup()

	bundles := findThemeBundles(srcPath)
	if len(bundles) > 1 && opts.AsID != "" {
		_, _ = fmt.Fprintf(stderr, "kaiki theme import: --as needs a single bundle; %s holds %d\n", srcPath, len(bundles))
		return 2
	}
	reports, failed := importThemeBundles(ctx, svc, bundles, opts, stderr)
	if len(reports) == 0 {
		return 1
	}
	var payload any = reports
	if len(bundles) == 1 {
		payload = reports[0]
	}
	code := writeOutput(stdout, stderr, asJSON, payload, func(w io.Writer) {
		for _, rep := range reports {
			formatImportReport(w, rep)
		}
	})
	if failed {
		return 1
	}
	return code
}

// importThemeBundles imports what it can. The bundles of a repository have
// nothing to do with each other, so one the user already has in their own
// version is no reason to go without the rest.
func importThemeBundles(ctx context.Context, svc *theme.Service, bundles []string, opts theme.ImportOptions, stderr io.Writer) ([]theme.ImportReport, bool) {
	reports := make([]theme.ImportReport, 0, len(bundles))
	failed := false
	for _, bundle := range bundles {
		if ctx.Err() != nil {
			themeError(stderr, ctx.Err())
			return reports, true
		}
		rep, err := importThemeBundle(ctx, svc, bundle, opts)
		if err != nil {
			themeError(stderr, err)
			failed = true
			continue
		}
		reports = append(reports, rep)
	}
	return reports, failed
}

// resolveImportSource turns a theme repository URL into a fresh clone and a
// local path into an absolute one (the daemon resolves it from another cwd).
func resolveImportSource(ctx context.Context, src string) (string, func(), error) {
	// A theme repository keeps bundles whose art cannot ship with KaikiDE, as
	// HyDE keeps its theme galleries: the URL is cloned and every bundle in it
	// is installed.
	if gitrepo.IsURL(src) {
		return gitrepo.Clone(ctx, src)
	}
	if abs, err := filepath.Abs(src); err == nil {
		src = abs
	}
	return src, func() {}, nil
}

func importThemeBundle(ctx context.Context, svc *theme.Service, path string, opts theme.ImportOptions) (theme.ImportReport, error) {
	var rep theme.ImportReport
	used, err := tryDaemonCall(ctx, protocol.MethodThemeImport, themeImportParams{
		Path:   path,
		Force:  opts.Force,
		Keep:   opts.Keep,
		As:     opts.AsID,
		DryRun: opts.DryRun,
	}, &rep)
	if !used {
		rep, err = svc.Import(ctx, path, opts)
	}
	return rep, err
}

func formatImportReport(w io.Writer, rep theme.ImportReport) {
	mode := "Imported"
	if rep.DryRun {
		mode = "Dry-run import"
	}
	if rep.Pack {
		_, _ = fmt.Fprintf(w, "%s wallpaper pack for %s (wallpapers=%d)\n", mode, rep.ThemeID, rep.Wallpapers)
		if rep.DefaultWallpaper != "" {
			_, _ = fmt.Fprintf(w, "  %s wallpaper: %s\n", rep.ThemeID, filepath.Base(rep.DefaultWallpaper))
		}
		return
	}
	if rep.Updated {
		_, _ = fmt.Fprintf(w, "%s the new version of theme %s; your settings for it stay\n", mode, rep.ThemeID)
	}
	if rep.Kept {
		_, _ = fmt.Fprintf(
			w,
			"%s files for theme %s, which is installed already (wallpapers=%d logos=%d fonts=%d cursors=%d)\n",
			mode, rep.ThemeID, rep.Wallpapers, rep.Logos, rep.Fonts, rep.Cursors,
		)
		return
	}
	_, _ = fmt.Fprintf(
		w,
		"%s theme %s (wallpapers=%d logos=%d fonts=%d cursors=%d overwritten=%v)\n",
		mode, rep.ThemeID, rep.Wallpapers, rep.Logos, rep.Fonts, rep.Cursors, rep.Overwritten,
	)
}

func parseThemeImportArgs(args []string, stderr io.Writer) (string, theme.ImportOptions, bool) {
	var opts theme.ImportOptions
	var pos []string
	for _, arg := range args {
		switch {
		case arg == "--force":
			opts.Force = true
		case arg == "--keep":
			opts.Keep = true
		case arg == "--dry-run":
			opts.DryRun = true
		case strings.HasPrefix(arg, "--as="):
			opts.AsID = strings.TrimPrefix(arg, "--as=")
		case strings.HasPrefix(arg, "-"):
			_, _ = fmt.Fprintf(stderr, "kaiki theme import: unknown flag %q\n", arg)
			return "", theme.ImportOptions{}, false
		default:
			pos = append(pos, arg)
		}
	}
	if len(pos) != 1 || (opts.Force && opts.Keep) {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme import"))
		return "", theme.ImportOptions{}, false
	}
	return pos[0], opts, true
}
