package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// notifySendAdapter runs while a theme switch holds up the next one, so it is limited as the theme's own programs are.
type notifySendAdapter struct {
	runner limitedRunner
}

func (n notifySendAdapter) Notify(ctx context.Context, title, body string) error {
	if _, err := exec.LookPath("notify-send"); err != nil {
		return err
	}
	_, _, err := n.runner.Run(ctx, "notify-send", "-a", "kaiki-anim", "-u", "normal", title, body)
	return err
}

func buildAnimService() *anim.Service {
	home, _ := os.UserHomeDir()
	client, _, _ := connectHyprFromEnv()
	var hypr anim.HyprClient
	if client != nil {
		hypr = client
	}
	return anim.New(anim.Deps{
		HomeDir:        home,
		ConfigDir:      kaikiConfigRoot(),
		CacheDir:       kaikiCacheDir(),
		DataDir:        kaikiDataDir(),
		WaylandDisplay: os.Getenv("WAYLAND_DISPLAY"),
		Hypr:           hypr,
		Runner:         execRunner{},
		Notifier:       notifySendAdapter{runner: limitedRunner{limit: themeProgramLimit, grace: programOutputGrace}},
	})
}

func runAnim(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printAnimUsage(stdout)
		return 0
	}
	svc := buildAnimService()
	switch args[0] {
	case "status":
		return runAnimStatus(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "apply":
		return runAnimApply(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "set":
		return runAnimSet(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "build-hyprimate":
		return runAnimBuild(ctx, svc, args[1:], false, asJSON, stdout, stderr)
	case "rebuild-hyprimate":
		return runAnimBuild(ctx, svc, args[1:], true, asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki anim: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runAnimStatus(ctx context.Context, svc *anim.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki anim [--json] status", stderr) {
		return 2
	}
	rep, err := svc.Status(ctx)
	if err != nil {
		return animError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatAnimStatus(w, rep) })
}

func runAnimApply(ctx context.Context, svc *anim.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "plan animations without writing files")
	quiet := fs.Bool("quiet", false, "suppress fallback desktop notification")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki anim [--json] apply [--dry-run] [--quiet]", stderr) {
		return 2
	}
	rep, err := applyAnimWithDaemonFallback(ctx, svc, anim.ApplyOptions{DryRun: *dryRun, Quiet: *quiet})
	if err != nil {
		return animError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatAnimApply(w, rep) })
}

func applyAnimWithDaemonFallback(ctx context.Context, svc *anim.Service, opts anim.ApplyOptions) (anim.ApplyReport, error) {
	var rep anim.ApplyReport
	used, err := tryDaemonCall(ctx, protocol.MethodAnimApply, animApplyParams{
		DryRun:       opts.DryRun,
		Quiet:        opts.Quiet,
		ReloadPlugin: opts.ReloadPlugin,
	}, &rep)
	if !used {
		return svc.Apply(ctx, opts)
	}
	return rep, err
}

func runAnimSet(ctx context.Context, svc *anim.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	p, dryRun, ok := parseAnimSetFlags(args, stderr)
	if !ok {
		return 2
	}
	var res animSetResult
	var err error
	if dryRun {
		// Planned here, not by kaikid: it only reads, and an older kaikid would
		// skip a parameter it does not know and make the change.
		curThemeID, _ := buildThemeService().CurrentID()
		res.Apply, err = svc.PlanForTheme(ctx, curThemeID, p.ThemePreset)
		res.Config = res.Apply.Config
	} else {
		res, err = setAnimWithDaemonFallback(ctx, svc, p)
	}
	if err != nil {
		return animError(stderr, err)
	}
	if p.NoApply {
		return writeOutput(stdout, stderr, asJSON, res.Config, func(w io.Writer) { formatAnimConfig(w, res.Config, dryRun) })
	}
	return writeOutput(stdout, stderr, asJSON, res.Apply, func(w io.Writer) { formatAnimApply(w, res.Apply) })
}

// setAnimWithDaemonFallback sends the flags to kaikid as a patch. The daemon
// serializes writers of anim.json and tells the shell about the change; the
// CLI writes the file itself only when no daemon runs.
func setAnimWithDaemonFallback(ctx context.Context, svc *anim.Service, p animSetParams) (animSetResult, error) {
	var res animSetResult
	used, err := tryDaemonCall(ctx, protocol.MethodAnimSet, p, &res)
	if used {
		return res, err
	}
	curThemeID, _ := buildThemeService().CurrentID()
	res.Config, err = svc.UpdateConfigForTheme(curThemeID, p.ThemePreset)
	if err != nil || p.NoApply {
		return res, err
	}
	res.Apply, err = svc.Apply(ctx, anim.ApplyOptions{})
	return res, err
}

func parseAnimSetFlags(args []string, stderr io.Writer) (p animSetParams, dryRun, ok bool) {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	engine := fs.String("engine", "", "auto|hyprimate|native")
	style := fs.String("style", "", "cloth|liquid|paper|bubble|smoke|swarm|construction|burn")
	intensity := fs.String("intensity", "", "full|reduced|minimal")
	speed := fs.String("speed", "", "fast|normal|smooth")
	drag := fs.String("drag", "", "true|false")
	blur := fs.String("blur", "", "true|false")
	noApply := fs.Bool("no-apply", false, "save anim.json without applying")
	fs.BoolVar(&dryRun, "dry-run", false, "print the resulting settings without saving or applying them")
	if err := fs.Parse(args); err != nil {
		return animSetParams{}, false, false
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki anim [--json] set [--engine=...] [--style=...] [--intensity=...] [--speed=...] [--drag=true|false] [--blur=true|false] [--no-apply] [--dry-run]", stderr) {
		return animSetParams{}, false, false
	}
	p.NoApply = *noApply
	p.Engine = anim.Engine(*engine)
	p.WindowStyle = anim.WindowStyle(*style)
	p.Intensity = anim.Intensity(*intensity)
	p.Speed = anim.Speed(*speed)
	var dragOK, blurOK bool
	p.DragEnabled, dragOK = optionalBoolFlag(*drag, "kaiki anim set", "drag", stderr)
	p.BlurEnabled, blurOK = optionalBoolFlag(*blur, "kaiki anim set", "blur", stderr)
	return p, dryRun, dragOK && blurOK
}

// optionalBoolFlag parses a true|false flag that may be absent: nil means the
// flag was not given, so the setting it names is left as it is.
func optionalBoolFlag(raw, cmd, flagName string, stderr io.Writer) (*bool, bool) {
	if raw == "" {
		return nil, true
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: invalid boolean for --%s: %q\n", cmd, flagName, raw)
		return nil, false
	}
	return &v, true
}

func runAnimBuild(ctx context.Context, svc *anim.Service, args []string, rebuild, asJSON bool, stdout, stderr io.Writer) int {
	subcmd := "build-hyprimate"
	if rebuild {
		subcmd = "rebuild-hyprimate"
	}
	fs := flag.NewFlagSet(subcmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	force := fs.Bool("force", false, "force re-downloading toolchain archives")
	jobs := fs.Int("jobs", 0, "parallel build jobs (0 = auto memory-safe limit)")
	ref := fs.String("ref", "", "hyprimate git commit or branch to build (default: the pinned, tested commit)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), fmt.Sprintf("Usage: kaiki anim [--json] %s [--force] [--jobs=<N>] [--ref=<commit>]", subcmd), stderr) {
		return 2
	}
	res, err := svc.BuildHyprimate(ctx, anim.BuildOptions{Force: *force, Jobs: *jobs, RepoRef: *ref})
	if err != nil {
		return animError(stderr, err)
	}
	if rebuild && !res.RestartRequired {
		if _, applyErr := applyAnimWithDaemonFallback(ctx, svc, anim.ApplyOptions{ReloadPlugin: true}); applyErr != nil {
			return animError(stderr, applyErr)
		}
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatAnimBuild(w, res) })
}

func animError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki anim: %v\n", err)
	if errors.Is(err, anim.ErrInvalidConfig) {
		return 2
	}
	var rpcErr *protocol.RPCError
	if errors.As(err, &rpcErr) && (rpcErr.Code == protocol.CodeInvalidParams || rpcErr.Code == protocol.CodeValidationFailed) {
		return 2
	}
	return 1
}
