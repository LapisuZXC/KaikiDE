package app

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func runThemeFonts(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) == 0 || isHelpArgs(args) {
		printThemeFontsUsage(stdout)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch args[0] {
	case "list":
		return runThemeFontsList(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "set":
		return runThemeFontsSet(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "import":
		return runThemeFontsImport(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "delete":
		return runThemeFontsDelete(ctx, svc, args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki theme fonts: unknown subcommand %q\n", args[0])
		return 2
	}
}

func printThemeFontsUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki theme [--json] fonts <list|set|import|delete> [args...]")
}

func runThemeFontsList(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki theme [--json] fonts list")
		return 2
	}
	var cat theme.FontsCatalog
	used, err := tryDaemonCall(ctx, protocol.MethodThemeFontsList, struct{}{}, &cat)
	if !used {
		cat, err = svc.ListFonts(ctx)
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, cat, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "Theme %s (override=%v)\n", cat.ThemeID, cat.HasOverride)
		_, _ = fmt.Fprintf(w, "  UI:       %s (%dpx)\n", cat.Active.UI, cat.Active.Size)
		_, _ = fmt.Fprintf(w, "  Mono:     %s\n", cat.Active.Mono)
		_, _ = fmt.Fprintf(w, "  CJK:      %s\n", cat.Active.CJK)
		_, _ = fmt.Fprintf(w, "  Imported: %d · Families: %d\n", len(cat.Imported), len(cat.Families))
	})
}

func runThemeFontsSet(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	p, ok := parseThemeFontsSetArgs(args, stderr)
	if !ok {
		return 2
	}
	var cat theme.FontsCatalog
	used, err := tryDaemonCall(ctx, protocol.MethodThemeFontsSet, p, &cat)
	if !used {
		patch := theme.FontConfig{UI: p.UI, Mono: p.Mono, CJK: p.CJK, Size: p.Size}
		cat, err = svc.ApplyFonts(ctx, p.ThemeID, patch, theme.FontsReset{Theme: p.ResetTheme})
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, cat, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "Updated %s fonts: UI=%q Mono=%q CJK=%q Size=%d\n", cat.ThemeID, cat.Active.UI, cat.Active.Mono, cat.Active.CJK, cat.Active.Size)
	})
}

func parseThemeFontsSetArgs(args []string, stderr io.Writer) (themeFontsSetParams, bool) {
	var p themeFontsSetParams
	for _, arg := range args {
		if arg == "--reset" {
			p.ResetTheme = true
			continue
		}
		if !applyFontSetFlag(arg, &p, stderr) {
			return themeFontsSetParams{}, false
		}
	}
	if !p.ResetTheme && p.UI == "" && p.Mono == "" && p.CJK == "" && p.Size == nil {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki theme [--json] fonts set [--theme=<id>] [--ui=<family>] [--mono=<family>] [--cjk=<family>] [--size=<n>] [--reset]")
		return themeFontsSetParams{}, false
	}
	return p, true
}

func applyFontSetFlag(arg string, p *themeFontsSetParams, stderr io.Writer) bool {
	switch {
	case strings.HasPrefix(arg, "--theme="):
		p.ThemeID = strings.TrimPrefix(arg, "--theme=")
	case strings.HasPrefix(arg, "--ui="):
		p.UI = strings.TrimPrefix(arg, "--ui=")
	case strings.HasPrefix(arg, "--mono="):
		p.Mono = strings.TrimPrefix(arg, "--mono=")
	case strings.HasPrefix(arg, "--cjk="):
		p.CJK = strings.TrimPrefix(arg, "--cjk=")
	case strings.HasPrefix(arg, "--size="):
		sz, err := strconv.Atoi(strings.TrimPrefix(arg, "--size="))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "kaiki theme fonts set: invalid size %q\n", arg)
			return false
		}
		p.Size = &sz
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki theme fonts set: unknown arg %q\n", arg)
		return false
	}
	return true
}

func runThemeFontsImport(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki theme [--json] fonts import <font-file> [font-file...]")
		return 2
	}
	var res theme.FontImportResult
	used, err := tryDaemonCall(ctx, protocol.MethodThemeFontsImport, themeFontsImportParams{Paths: args}, &res)
	if !used {
		res, err = svc.ImportFonts(ctx, args)
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "Imported %d font(s), failed %d\n", len(res.Imported), len(res.Failed))
		for _, f := range res.Failed {
			_, _ = fmt.Fprintf(w, "  [failed] %s: %s\n", f.Source, f.Error)
		}
	})
}

func runThemeFontsDelete(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki theme [--json] fonts delete <filename>")
		return 2
	}
	out := map[string]any{"deleted": args[0], "theme_updated": false}
	used, err := tryDaemonCall(ctx, protocol.MethodThemeFontsDelete, themeFontsDeleteParams{Name: args[0]}, &out)
	if !used {
		var affected bool
		affected, err = svc.DeleteFont(ctx, args[0])
		out["theme_updated"] = affected
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, out, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "Deleted font %s\n", args[0])
	})
}
