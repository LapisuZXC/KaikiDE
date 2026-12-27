package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
)

func buildDiagService() *diag.Service {
	client, runtimeDir, sig := connectHyprFromEnv()
	var hypr diag.HyprClient
	if client != nil {
		hypr = client
	}
	return diag.New(diag.Deps{
		Hypr:          hypr,
		Runner:        execRunner{},
		Signaler:      osSignaler{},
		Themes:        themeValidatorAdapter{svc: buildThemeService()},
		ConfigDir:     kaikiConfigRoot(),
		RuntimeDir:    runtimeDir,
		HyprSignature: sig,
	})
}

func runDiag(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printDiagUsage(stdout)
		return 0
	}
	return dispatchDiag(ctx, buildDiagService(), args[0], args[1:], asJSON, stdout, stderr)
}

func dispatchDiag(ctx context.Context, svc *diag.Service, sub string, args []string, asJSON bool, stdout, stderr io.Writer) int {
	switch sub {
	case "health":
		return runDiagHealth(ctx, svc, args, asJSON, stdout, stderr)
	case "validate":
		return runDiagValidate(ctx, svc, args, asJSON, stdout, stderr)
	case "hypr":
		return runDiagHypr(ctx, svc, args, asJSON, stdout, stderr)
	case "sample":
		return runDiagSample(svc, args, asJSON, stdout, stderr)
	case "asset-check":
		return runDiagAssetCheck(svc, args, asJSON, stdout, stderr)
	case "shot":
		return runDiagShot(ctx, svc, args, asJSON, stdout, stderr)
	case "reload":
		return runDiagReload(ctx, svc, args, asJSON, stdout, stderr)
	case "mimes":
		return runDiagMimes(ctx, svc, args, asJSON, stdout, stderr)
	case "logs":
		return runDiagLogs(ctx, svc, args, asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki diag: unknown diag subcommand %q\n", sub)
		return 2
	}
}

func runDiagHealth(ctx context.Context, svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki diag [--json] health", stderr) {
		return 2
	}
	rep, err := svc.Health(ctx)
	if err != nil {
		return diagError(stderr, err)
	}
	rep.KaikiVersion = Version
	rep.WineProblem = wineProblem(buildWineService().Status())
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatHealth(w, rep) })
}

func runDiagValidate(ctx context.Context, svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki diag [--json] validate", stderr) {
		return 2
	}
	rep := svc.Validate(ctx)
	code := writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatValidate(w, rep) })
	if code == 0 && !rep.OK {
		return 1
	}
	return code
}

func runDiagHypr(ctx context.Context, svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] hypr [state|monitors|clients|layers|binds|errors|version]")
		return 2
	}
	mode := "state"
	if len(args) == 1 {
		mode = args[0]
	}
	if mode == "errors" {
		return runDiagHyprErrors(ctx, svc, asJSON, stdout, stderr)
	}
	payload, textFn, err := queryHyprMode(ctx, svc, mode)
	if err != nil {
		if errors.Is(err, diag.ErrInvalidArgument) {
			_, _ = fmt.Fprintf(stderr, "kaiki diag hypr: unknown mode %q\n", mode)
			return 2
		}
		return diagError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, payload, textFn)
}

func queryHyprMode(ctx context.Context, svc *diag.Service, mode string) (any, func(io.Writer), error) {
	switch mode {
	case "state":
		v, err := svc.HyprState(ctx)
		return v, func(w io.Writer) { formatHyprState(w, v) }, err
	case "monitors":
		v, err := svc.HyprMonitors(ctx)
		return v, func(w io.Writer) { formatMonitors(w, v) }, err
	case "clients":
		v, err := svc.HyprClients(ctx)
		return v, func(w io.Writer) { formatClients(w, v) }, err
	case "layers":
		v, err := svc.HyprLayers(ctx)
		return v, func(w io.Writer) { formatLayers(w, v) }, err
	case "binds":
		v, err := svc.HyprBinds(ctx)
		return v, func(w io.Writer) { formatBinds(w, v) }, err
	case "version":
		v, err := svc.HyprVersion(ctx)
		return v, func(w io.Writer) { _, _ = fmt.Fprintf(w, "%s (%s %s)\n", v.Tag, v.Branch, v.Commit) }, err
	default:
		return nil, nil, diag.ErrInvalidArgument
	}
}

func runDiagHyprErrors(ctx context.Context, svc *diag.Service, asJSON bool, stdout, stderr io.Writer) int {
	errs, err := svc.HyprErrors(ctx)
	if err != nil {
		return diagError(stderr, err)
	}
	code := writeOutput(stdout, stderr, asJSON, errs, func(w io.Writer) { formatHyprErrors(w, errs) })
	if code == 0 && len(errs) > 0 {
		return 1
	}
	return code
}

func runDiagSample(svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] sample <image> <x,y> [x2,y2 ...]")
		return 2
	}
	pts := make([]diag.Point, 0, len(args)-1)
	for _, raw := range args[1:] {
		pt, err := diag.ParsePoint(raw)
		if err != nil {
			return diagError(stderr, err)
		}
		pts = append(pts, pt)
	}
	rep, err := svc.Sample(args[0], pts)
	if err != nil {
		return diagError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatSample(w, rep) })
}

func runDiagAssetCheck(svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("asset-check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	minW := fs.Int("min-width", 1920, "minimum image width")
	minH := fs.Int("min-height", 1080, "minimum image height")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 || *minW <= 0 || *minH <= 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] asset-check [--min-width=1920] [--min-height=1080] <dir>")
		return 2
	}
	rep, err := svc.AssetCheck(fs.Arg(0), diag.AssetOptions{MinWidth: *minW, MinHeight: *minH})
	if err != nil {
		return diagError(stderr, err)
	}
	code := writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatAssetReport(w, rep) })
	if code == 0 && rep.HasWarnings() {
		return 1
	}
	return code
}

func runDiagShot(ctx context.Context, svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] shot <screen|window|layer> [target] <out.png>")
		return 2
	}
	var (
		res diag.ShotResult
		err error
	)
	switch args[0] {
	case "screen":
		if len(args) != 2 {
			_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] shot screen <out.png>")
			return 2
		}
		res, err = svc.ShotScreen(ctx, args[1])
	case "window":
		if len(args) != 3 {
			_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] shot window <target> <out.png>")
			return 2
		}
		res, err = svc.ShotWindow(ctx, args[1], args[2])
	case "layer":
		if len(args) != 3 {
			_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] shot layer <target> <out.png>")
			return 2
		}
		res, err = svc.ShotLayer(ctx, args[1], args[2])
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki diag shot: unknown mode %q\n", args[0])
		return 2
	}
	if err != nil {
		return diagError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatShot(w, res) })
}

func runDiagReload(ctx context.Context, svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] reload [hypr|waybar|swaync|all]")
		return 2
	}
	target := "all"
	if len(args) == 1 {
		target = args[0]
	}
	rep, err := svc.Reload(ctx, target)
	if err != nil {
		return diagError(stderr, err)
	}
	code := writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatReload(w, rep) })
	if code != 0 {
		return code
	}
	for _, st := range rep.Steps {
		if !st.OK {
			return 1
		}
	}
	return 0
}

func runDiagMimes(ctx context.Context, svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki diag [--json] mimes", stderr) {
		return 2
	}
	rep, err := svc.Mimes(ctx)
	if err != nil {
		return diagError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatMimes(w, rep) })
}

func runDiagLogs(ctx context.Context, svc *diag.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 2 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki diag [--json] logs <hypr|portal|waybar|swaync|fcitx5|kaikid> [lines]")
		return 2
	}
	service := "hypr"
	lines := 40
	if len(args) > 0 {
		service = args[0]
	}
	if len(args) > 1 {
		n, ok := parsePositiveInt(args[1])
		if !ok {
			_, _ = fmt.Fprintf(stderr, "kaiki diag logs: invalid line count %q\n", args[1])
			return 2
		}
		lines = n
	}
	res, err := svc.Logs(ctx, service, lines)
	if err != nil {
		return diagError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatLogs(w, res) })
}

func diagError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki diag: %v\n", err)
	if errors.Is(err, diag.ErrInvalidArgument) {
		return 2
	}
	return 1
}
