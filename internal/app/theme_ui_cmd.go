package app

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const themeUIUsage = `Usage: kaiki theme [--json] ui [status] [--theme=<id>]
       kaiki theme [--json] ui set [--theme=<id>] [--radius=<0-48>] [--border-width=<0-8>] [--glow=<0-1>]
                                   [--layout=glass|ledger|shrine] [--cursor=<name>] [--cursor-size=<16-128>]
                                   [--launcher=rofi|eyes]
       kaiki theme [--json] ui reset [--theme=<id>] [field...]

The look of a theme: corner radius, border width, glow, notification card shape, cursor
theme and cursor size, and the launcher that the bar button and SUPER + A open
(kaiki ui launcher): rofi, or eyes, the one of KaikiDE. Changes are saved per theme in ~/.config/kaiki/ui.json;
without --theme they apply to the active theme. "reset" with no field returns
the whole theme to its own look. Fields: radius, border_width, glow_intensity,
layout, cursor, cursor_size, launcher.`

func runThemeUI(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, themeUIUsage)
		return 0
	}
	sub := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	var p themeUISetParams
	var ok bool
	switch sub {
	case "status":
		return runThemeUIStatus(ctx, svc, args, asJSON, stdout, stderr)
	case "set":
		p, ok = parseThemeUISetArgs(args, stderr)
	case "reset":
		p, ok = parseThemeUIResetArgs(args, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki theme ui: unknown subcommand %q\n%s\n", sub, themeUIUsage)
	}
	if !ok {
		return 2
	}
	st, err := saveThemeUI(ctx, svc, p)
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatThemeUIStatus(w, st) })
}

func saveThemeUI(ctx context.Context, svc *theme.Service, p themeUISetParams) (themeUIReply, error) {
	// Through kaikid when it runs: it serializes the writers of ui.json and
	// tells the shell, so open panels and the hub follow the change.
	var st themeUIReply
	used, err := tryDaemonCall(ctx, protocol.MethodThemeUISet, p, &st)
	if !used {
		st.UIStatus, err = svc.ApplyUI(ctx, p.ThemeID, p.UIOverride, p.reset())
		st = themeUIReplyOf(st.UIStatus)
	}
	if err == nil && p.Launcher != "" && len(st.Launchers) == 0 {
		return st, errOldKaikid // it passes over what it does not know
	}
	return st, err
}

func runThemeUIStatus(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	var p themeUIStatusParams
	for _, arg := range args {
		id, isTheme := strings.CutPrefix(arg, "--theme=")
		if !isTheme {
			_, _ = fmt.Fprintf(stderr, "kaiki theme ui status: unknown arg %q\n", arg)
			return 2
		}
		p.ThemeID = id
	}
	var st themeUIReply
	used, err := tryDaemonCall(ctx, protocol.MethodThemeUIStatus, p, &st)
	if !used {
		st.UIStatus, err = svc.UIStatus(p.ThemeID)
		st = themeUIReplyOf(st.UIStatus)
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatThemeUIStatus(w, st) })
}

func parseThemeUISetArgs(args []string, stderr io.Writer) (themeUISetParams, bool) {
	var p themeUISetParams
	for _, arg := range args {
		name, val, _ := strings.Cut(arg, "=")
		set, known := themeUISetFlags()[name]
		if !known {
			_, _ = fmt.Fprintf(stderr, "kaiki theme ui set: unknown arg %q\n", arg)
			return themeUISetParams{}, false
		}
		if err := set(&p, val); err != nil {
			_, _ = fmt.Fprintf(stderr, "kaiki theme ui set: %s wants a number, got %q\n", name, val)
			return themeUISetParams{}, false
		}
	}
	if p.UIOverride == (theme.UIOverride{}) {
		_, _ = fmt.Fprintln(stderr, themeUIUsage)
		return themeUISetParams{}, false
	}
	return p, true
}

// themeUISetFlags maps each flag of `kaiki theme ui set` to the field it fills.
func themeUISetFlags() map[string]func(p *themeUISetParams, val string) error {
	intFlag := func(dst func(p *themeUISetParams) **int) func(*themeUISetParams, string) error {
		return func(p *themeUISetParams, val string) error {
			n, err := strconv.Atoi(val)
			*dst(p) = &n
			return err
		}
	}
	return map[string]func(p *themeUISetParams, val string) error{
		"--theme":        func(p *themeUISetParams, val string) error { p.ThemeID = val; return nil },
		"--layout":       func(p *themeUISetParams, val string) error { p.Layout = val; return nil },
		"--launcher":     func(p *themeUISetParams, val string) error { p.Launcher = val; return nil },
		"--cursor":       func(p *themeUISetParams, val string) error { p.Cursor = val; return nil },
		"--radius":       intFlag(func(p *themeUISetParams) **int { return &p.Radius }),
		"--border-width": intFlag(func(p *themeUISetParams) **int { return &p.BorderWidth }),
		"--cursor-size":  intFlag(func(p *themeUISetParams) **int { return &p.CursorSize }),
		"--glow": func(p *themeUISetParams, val string) error {
			glow, err := strconv.ParseFloat(val, 64)
			p.GlowIntensity = &glow
			return err
		},
	}
}

func parseThemeUIResetArgs(args []string, stderr io.Writer) (themeUISetParams, bool) {
	var p themeUISetParams
	for _, arg := range args {
		if id, isTheme := strings.CutPrefix(arg, "--theme="); isTheme {
			p.ThemeID = id
			continue
		}
		if !slices.Contains(theme.UIFields(), arg) {
			_, _ = fmt.Fprintf(stderr, "kaiki theme ui reset: unknown field %q (fields: %s)\n", arg, strings.Join(theme.UIFields(), ", "))
			return themeUISetParams{}, false
		}
		p.Reset = append(p.Reset, arg)
	}
	p.ResetTheme = len(p.Reset) == 0
	return p, true
}

func formatThemeUIStatus(w io.Writer, st themeUIReply) {
	_, _ = fmt.Fprintf(w, "Theme %s\n", st.ThemeID)
	rows := []struct {
		field    string
		val, own any
	}{
		{"radius", st.Values.Radius, st.Defaults.Radius},
		{"border_width", st.Values.BorderWidth, st.Defaults.BorderWidth},
		{"glow_intensity", st.Values.GlowIntensity, st.Defaults.GlowIntensity},
		{"layout", st.Values.Layout, st.Defaults.Layout},
		{"cursor", st.Values.Cursor, st.Defaults.Cursor},
		{"cursor_size", st.Values.CursorSize, st.Defaults.CursorSize},
		{"launcher", st.Values.Launcher, st.Defaults.Launcher},
	}
	for _, r := range rows {
		note := ""
		if slices.Contains(st.Overridden, r.field) {
			note = fmt.Sprintf("  (theme: %v)", r.own)
		}
		_, _ = fmt.Fprintf(w, "  %-15s %v%s\n", r.field, r.val, note)
	}
	if len(st.RofiIn) > 0 {
		_, _ = fmt.Fprintf(w, "Still opens rofi: %s. Put `kaiki ui launcher` in place of its rofi command.\n", strings.Join(st.RofiIn, ", "))
	}
	if st.FileError != "" {
		_, _ = fmt.Fprintf(w, "Not in effect: %s\n", st.FileError)
		return
	}
	_, _ = fmt.Fprintf(w, "Your changes are saved in %s\n", st.File)
}
