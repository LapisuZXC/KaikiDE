package app

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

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
			"Exported theme %s -> %s (%d bytes · wallpapers=%d emblems=%d logos=%d fonts=%d cursors=%d)\n",
			rep.ThemeID, rep.OutputPath, rep.Bytes, rep.Wallpapers, rep.Emblems, rep.Logos, rep.Fonts, rep.Cursors,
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
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki theme [--json] export [theme-id] [out.tar.gz] [--raw]")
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
	if absSrc, err := filepath.Abs(srcPath); err == nil {
		srcPath = absSrc
	}

	var rep theme.ImportReport
	used, err := tryDaemonCall(ctx, protocol.MethodThemeImport, themeImportParams{
		Path:   srcPath,
		Force:  opts.Force,
		As:     opts.AsID,
		DryRun: opts.DryRun,
	}, &rep)
	if !used {
		rep, err = svc.Import(ctx, srcPath, opts)
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) {
		mode := "Imported"
		if rep.DryRun {
			mode = "Dry-run import"
		}
		_, _ = fmt.Fprintf(
			w,
			"%s theme %s (wallpapers=%d emblems=%d logos=%d fonts=%d cursors=%d overwritten=%v)\n",
			mode, rep.ThemeID, rep.Wallpapers, rep.Emblems, rep.Logos, rep.Fonts, rep.Cursors, rep.Overwritten,
		)
	})
}

func parseThemeImportArgs(args []string, stderr io.Writer) (string, theme.ImportOptions, bool) {
	var opts theme.ImportOptions
	var pos []string
	for _, arg := range args {
		switch {
		case arg == "--force":
			opts.Force = true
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
	if len(pos) != 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki theme [--json] import <archive|dir> [--force] [--as=<new-id>] [--dry-run]")
		return "", theme.ImportOptions{}, false
	}
	return pos[0], opts, true
}
