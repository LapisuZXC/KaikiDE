package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/diag"
	"github.com/LapisuZXC/KaikiDE/internal/platform/kittyipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type kittySocketBroadcaster struct{}

func (kittySocketBroadcaster) BroadcastColors(ctx context.Context, colors map[string]string) error {
	socks := kittyipc.DiscoverSockets(os.Getuid())
	if errs := kittyipc.BroadcastColors(ctx, socks, colors); len(errs) > 0 {
		return errs[0].Err
	}
	return nil
}

type themeValidatorAdapter struct {
	svc *theme.Service
}

func (a themeValidatorAdapter) ValidateAll() ([]diag.ThemeCheck, error) {
	res, err := a.svc.ValidateAll()
	if err != nil {
		return nil, err
	}
	out := make([]diag.ThemeCheck, len(res))
	for i, r := range res {
		out[i] = diag.ThemeCheck{ID: r.ID, Valid: r.Valid, Errors: r.Errors}
	}
	return out, nil
}

func buildThemeService() *theme.Service {
	home, _ := os.UserHomeDir()
	client, _, _ := connectHyprFromEnv()
	var hypr theme.HyprReloader
	if client != nil {
		hypr = client
	}
	return theme.New(theme.Deps{
		HomeDir:        home,
		ConfigDir:      kaikiConfigRoot(),
		CacheDir:       kaikiCacheDir(),
		StateDir:       kaikiStateDir(),
		DataDir:        kaikiDataDir(),
		WaylandDisplay: os.Getenv("WAYLAND_DISPLAY"),
		LoginDir:       buildLoginService().ActiveDataDir,
		Hypr:           hypr,
		Runner:         limitedRunner{limit: themeProgramLimit, grace: programOutputGrace},
		Signaler:       osSignaler{},
		Kitty:          kittySocketBroadcaster{},
	})
}

func runTheme(ctx context.Context, args []string, in Input, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printThemeUsage(stdout)
		return 0
	}
	svc := buildThemeService()
	dispatch := map[string]func() int{
		"list":      func() int { return runThemeList(svc, args[1:], asJSON, stdout, stderr) },
		"current":   func() int { return runThemeCurrent(svc, args[1:], asJSON, stdout, stderr) },
		"validate":  func() int { return runThemeValidate(svc, args[1:], asJSON, stdout, stderr) },
		"switch":    func() int { return runThemeSwitch(ctx, svc, args[1:], asJSON, stdout, stderr) },
		"wallpaper": func() int { return runThemeWallpaper(ctx, svc, args[1:], asJSON, stdout, stderr) },
		"fonts":     func() int { return runThemeFonts(ctx, svc, args[1:], asJSON, stdout, stderr) },
		"ui":        func() int { return runThemeUI(ctx, svc, args[1:], asJSON, stdout, stderr) },
		"export":    func() int { return runThemeExport(ctx, svc, args[1:], asJSON, stdout, stderr) },
		"import":    func() int { return runThemeImport(ctx, svc, args[1:], asJSON, stdout, stderr) },
		"delete":    func() int { return runThemeDelete(ctx, svc, args[1:], in, asJSON, stdout, stderr) },
	}
	if fn, ok := dispatch[args[0]]; ok {
		return fn()
	}
	_, _ = fmt.Fprintf(stderr, "kaiki theme: unknown subcommand %q\n", args[0])
	return 2
}

func runThemeList(svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme list"))
		return 2
	}
	items, err := svc.List()
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, items, func(w io.Writer) { formatThemeList(w, items) })
}

func runThemeCurrent(svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme current"))
		return 2
	}
	id, err := svc.CurrentID()
	if err != nil {
		return themeError(stderr, err)
	}
	resolved, err := svc.Load(id)
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, resolved, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s (%s · %s · %s)\n", resolved.ID, resolved.Short, resolved.Variant, resolved.Label)
	})
}

func runThemeValidate(svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme validate"))
		return 2
	}
	var results []theme.ValidationResult
	if len(args) == 1 {
		t, err := svc.Load(args[0])
		if err != nil {
			return themeError(stderr, err)
		}
		results = []theme.ValidationResult{theme.Validate(t)}
	} else {
		var err error
		results, err = svc.ValidateAll()
		if err != nil {
			return themeError(stderr, err)
		}
	}
	code := writeOutput(stdout, stderr, asJSON, results, func(w io.Writer) { formatThemeValidation(w, results) })
	if code != 0 {
		return code
	}
	for _, r := range results {
		if !r.Valid {
			return 1
		}
	}
	return 0
}

func runThemeSwitch(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	target, opts, ok := parseThemeSwitchArgs(args, stderr)
	if !ok {
		return 2
	}
	var rep theme.ApplyReport
	used, err := tryDaemonCall(ctx, protocol.MethodThemeSwitch, themeSwitchParams{
		Target:   target,
		DryRun:   opts.DryRun,
		NoNotify: opts.NoNotify,
	}, &rep)
	if !used {
		animSync := &themeAnimSync{run: func(ctx context.Context, t theme.ResolvedTheme) (anim.ApplyReport, error) {
			return syncThemeAnim(ctx, buildAnimService(), t)
		}}
		opts.SyncHypr = animSync.beforeReload
		rep, err = svc.Apply(ctx, target, opts)
		if err == nil && !opts.DryRun {
			if resolved, loadErr := svc.Load(rep.ThemeID); loadErr == nil {
				_, clockErr := syncThemeClock(buildOverlayManager(), resolved)
				reportThemeSyncError(stderr, "kaiki", "clock", clockErr)
				_, animErr := animSync.finish(ctx, resolved)
				reportThemeSyncError(stderr, "kaiki", "animations", animErr)
			}
		}
	}
	if err != nil {
		return themeError(stderr, err)
	}
	code := writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatApplyReport(w, rep) })
	if code == 0 && rep.Failed > 0 {
		return 1
	}
	return code
}

func parseThemeSwitchArgs(args []string, stderr io.Writer) (string, theme.ApplyOptions, bool) {
	var opts theme.ApplyOptions
	var pos []string
	for _, arg := range args {
		switch arg {
		case "--dry-run":
			opts.DryRun = true
		case "--no-notify":
			opts.NoNotify = true
		default:
			if strings.HasPrefix(arg, "-") {
				_, _ = fmt.Fprintf(stderr, "kaiki theme switch: unknown flag %q\n", arg)
				return "", theme.ApplyOptions{}, false
			}
			pos = append(pos, arg)
		}
	}
	if len(pos) > 1 {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme switch"))
		return "", theme.ApplyOptions{}, false
	}
	if len(pos) == 1 {
		return pos[0], opts, true
	}
	return "", opts, true
}

func runThemeWallpaper(ctx context.Context, svc *theme.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	dir, noNotify, ok := parseThemeWallpaperArgs(args, stderr)
	if !ok {
		return 2
	}
	if dir == "" {
		res, err := svc.CurrentWallpaper()
		if err != nil {
			return themeError(stderr, err)
		}
		return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatWallpaperResult(w, res) })
	}
	// Through kaikid when it runs: the bar starts one process per scroll notch,
	// and a change must neither race a theme switch nor go unheard by the shell.
	var res theme.WallpaperResult
	used, err := tryDaemonCall(ctx, protocol.MethodThemeWallpaper, themeWallpaperParams{Direction: dir, NoNotify: noNotify}, &res)
	if !used {
		res, err = svc.CycleWallpaper(ctx, dir, noNotify)
	}
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatWallpaperResult(w, res) })
}

func parseThemeWallpaperArgs(args []string, stderr io.Writer) (dir string, noNotify, ok bool) {
	var pos []string
	for _, arg := range args {
		if arg == "--no-notify" {
			noNotify = true
			continue
		}
		if strings.HasPrefix(arg, "-") {
			_, _ = fmt.Fprintf(stderr, "kaiki theme wallpaper: unknown flag %q\n", arg)
			return "", false, false
		}
		pos = append(pos, arg)
	}
	if len(pos) > 1 {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme wallpaper"))
		return "", false, false
	}
	if len(pos) == 1 {
		dir = pos[0]
	}
	return dir, noNotify, true
}

func runThemeDelete(ctx context.Context, svc *theme.Service, args []string, in Input, asJSON bool, stdout, stderr io.Writer) int {
	id, opts, yes, ok := parseThemeDeleteArgs(args, stderr)
	if !ok {
		return 2
	}
	if !yes && !opts.DryRun {
		if code, agreed := confirmThemeDelete(ctx, svc, id, opts, in, stderr); !agreed {
			return code
		}
	}
	rep, err := deleteTheme(ctx, svc, id, opts, stderr)
	if err != nil {
		return themeError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatDeleteReport(w, rep) })
}

func confirmThemeDelete(ctx context.Context, svc *theme.Service, id string, opts theme.DeleteOptions, in Input, stderr io.Writer) (int, bool) {
	opts.DryRun = true
	plan, err := deleteTheme(ctx, svc, id, opts, stderr)
	if err != nil {
		return themeError(stderr, err), false
	}
	if !in.Terminal {
		_, _ = fmt.Fprintln(stderr, "kaiki theme delete: not running in a terminal; pass --yes to delete non-interactively (or --dry-run to preview)")
		return 2, false
	}
	formatDeleteReport(stderr, plan)
	question := "Delete this theme? Its files are copied to the backup first. [y/N] "
	if plan.BackupPath == "" {
		question = "Delete this theme? There is no backup, so this cannot be undone. [y/N] "
	}
	if !in.confirm(stderr, question) {
		_, _ = fmt.Fprintln(stderr, "kaiki theme delete: aborted, nothing changed")
		return 1, false
	}
	return 0, true
}

// deleteTheme goes through kaikid when it runs.
func deleteTheme(ctx context.Context, svc *theme.Service, id string, opts theme.DeleteOptions, stderr io.Writer) (theme.DeleteReport, error) {
	var rep theme.DeleteReport
	used, err := tryDaemonCall(ctx, protocol.MethodThemeDelete, themeDeleteParams{
		ID:             id,
		DryRun:         opts.DryRun,
		NoBackup:       opts.NoBackup,
		KeepWallpapers: opts.KeepWallpapers,
	}, &rep)
	if !used {
		rep, err = svc.Delete(id, opts)
		if err == nil && !opts.DryRun {
			forgetThemeAnim(buildAnimService(), id)
			forgetThemeClock(buildOverlayManager(), id)
			if active, _ := svc.CurrentID(); rep.BuiltinRestored && active == id {
				_, applyErr := svc.Apply(ctx, id, theme.ApplyOptions{NoNotify: true})
				reportThemeSyncError(stderr, "kaiki", "app configs", applyErr)
			}
		}
	}
	return rep, err
}

func parseThemeDeleteArgs(args []string, stderr io.Writer) (id string, opts theme.DeleteOptions, yes, ok bool) {
	var pos []string
	for _, arg := range args {
		switch arg {
		case "--dry-run":
			opts.DryRun = true
		case "--no-backup":
			opts.NoBackup = true
		case "--keep-wallpapers":
			opts.KeepWallpapers = true
		case "--yes":
			yes = true
		default:
			if strings.HasPrefix(arg, "-") {
				_, _ = fmt.Fprintf(stderr, "kaiki theme delete: unknown flag %q\n", arg)
				return "", theme.DeleteOptions{}, false, false
			}
			pos = append(pos, arg)
		}
	}
	if len(pos) != 1 {
		_, _ = fmt.Fprintln(stderr, leafUsage("theme delete"))
		return "", theme.DeleteOptions{}, false, false
	}
	return pos[0], opts, yes, true
}

func themeError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki theme: %v\n", err)
	return 1
}
