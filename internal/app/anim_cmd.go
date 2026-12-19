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

type notifySendAdapter struct {
	runner execRunner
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
		Notifier:       notifySendAdapter{},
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
	cfg, err := svc.LoadConfig()
	if err != nil {
		return animError(stderr, err)
	}
	updated, noApply, ok := parseAnimSetFlags(cfg, args, stderr)
	if !ok {
		return 2
	}
	curThemeID, _ := buildThemeService().CurrentID()
	if err := svc.SaveConfigForTheme(curThemeID, updated); err != nil {
		return animError(stderr, err)
	}
	if noApply {
		return writeOutput(stdout, stderr, asJSON, updated, func(w io.Writer) { formatAnimConfig(w, updated) })
	}
	rep, err := applyAnimWithDaemonFallback(ctx, svc, anim.ApplyOptions{})
	if err != nil {
		return animError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatAnimApply(w, rep) })
}

func parseAnimSetFlags(cfg anim.Config, args []string, stderr io.Writer) (anim.Config, bool, bool) {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	engine := fs.String("engine", "", "auto|hyprimate|native")
	style := fs.String("style", "", "cloth|liquid|paper|bubble|smoke|swarm|construction|burn")
	intensity := fs.String("intensity", "", "full|reduced|minimal")
	speed := fs.String("speed", "", "fast|normal|smooth")
	drag := fs.String("drag", "", "true|false")
	blur := fs.String("blur", "", "true|false")
	noApply := fs.Bool("no-apply", false, "save anim.json without applying")
	if err := fs.Parse(args); err != nil {
		return anim.Config{}, false, false
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki anim [--json] set [--engine=...] [--style=...] [--intensity=...] [--speed=...] [--drag=true|false] [--blur=true|false] [--no-apply]", stderr) {
		return anim.Config{}, false, false
	}
	if *engine != "" {
		cfg.Engine = anim.Engine(*engine)
	}
	if *style != "" {
		cfg.WindowStyle = anim.WindowStyle(*style)
	}
	if *intensity != "" {
		cfg.Intensity = anim.Intensity(*intensity)
	}
	if *speed != "" {
		cfg.Speed = anim.Speed(*speed)
	}
	if ok := applyOptionalBool(*drag, "drag", &cfg.DragEnabled, stderr); !ok {
		return anim.Config{}, false, false
	}
	if ok := applyOptionalBool(*blur, "blur", &cfg.BlurEnabled, stderr); !ok {
		return anim.Config{}, false, false
	}
	return cfg, *noApply, true
}

func applyOptionalBool(raw, flagName string, dst *bool, stderr io.Writer) bool {
	if raw == "" {
		return true
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki anim set: invalid boolean for --%s: %q\n", flagName, raw)
		return false
	}
	*dst = v
	return true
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
