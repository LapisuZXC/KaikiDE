package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type overlayToggleParams struct {
	Target string `json:"target"`
}

type overlaySetParams struct {
	overlay.Config
	ResetTheme bool `json:"reset_theme,omitempty"`
}

func buildOverlayManager() *overlay.Manager {
	home, _ := os.UserHomeDir()
	return overlay.NewManager(overlay.Deps{
		HomeDir:   home,
		ConfigDir: kaikiConfigRoot(),
	})
}

func runOverlay(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printOverlayUsage(stdout)
		return 0
	}
	mgr := buildOverlayManager()
	switch args[0] {
	case "status":
		return runOverlayStatus(ctx, mgr, args[1:], asJSON, stdout, stderr)
	case "clock":
		return runOverlayClockSet(ctx, mgr, args[1:], asJSON, stdout, stderr)
	case "activate":
		return runOverlayActivateSet(ctx, mgr, args[1:], asJSON, stdout, stderr)
	case "toggle":
		return runOverlayToggle(ctx, mgr, args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki overlay: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runOverlayStatus(ctx context.Context, mgr *overlay.Manager, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki overlay [--json] status", stderr) {
		return 2
	}
	cfg, err := fetchOverlayConfig(ctx, mgr)
	if err != nil {
		return overlayError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, cfg, func(w io.Writer) { formatOverlayConfig(w, cfg) })
}

func runOverlayClockSet(ctx context.Context, mgr *overlay.Manager, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("clock", flag.ContinueOnError)
	fs.SetOutput(stderr)
	enabled := fs.String("enabled", "", "true|false")
	style := fs.String("style", "", "stacked|outline|editorial|cyber|analog|japanese")
	position := fs.String("position", "", "top-left|top-center|top-right|center|bottom-left|bottom-right")
	size := fs.String("size", "", "S|M|L")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki overlay [--json] clock [--enabled=true|false] [--style=...] [--position=...] [--size=S|M|L]", stderr) {
		return 2
	}
	cfg, err := fetchOverlayConfig(ctx, mgr)
	if err != nil {
		return overlayError(stderr, err)
	}
	if !applyOptionalBool(*enabled, "enabled", &cfg.Clock.Enabled, stderr) {
		return 2
	}
	if *style != "" {
		cfg.Clock.Style = overlay.ClockStyle(*style)
	}
	if *position != "" {
		cfg.Clock.Position = overlay.ClockPosition(*position)
	}
	if *size != "" {
		cfg.Clock.Size = overlay.ClockSize(*size)
	}
	return saveAndPrintOverlayConfig(ctx, mgr, cfg, asJSON, stdout, stderr)
}

func runOverlayActivateSet(ctx context.Context, mgr *overlay.Manager, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("activate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	enabled := fs.String("enabled", "", "true|false")
	lang := fs.String("lang", "", "ru|en")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki overlay [--json] activate [--enabled=true|false] [--lang=ru|en]", stderr) {
		return 2
	}
	cfg, err := fetchOverlayConfig(ctx, mgr)
	if err != nil {
		return overlayError(stderr, err)
	}
	if !applyOptionalBool(*enabled, "enabled", &cfg.ActivateLinux.Enabled, stderr) {
		return 2
	}
	if *lang != "" {
		cfg.ActivateLinux.Lang = overlay.WatermarkLang(*lang)
	}
	return saveAndPrintOverlayConfig(ctx, mgr, cfg, asJSON, stdout, stderr)
}

func runOverlayToggle(ctx context.Context, mgr *overlay.Manager, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) != 1 || (args[0] != "clock" && args[0] != "activate" && args[0] != "activate-linux") {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki overlay [--json] toggle <clock|activate>")
		return 2
	}
	var cfg overlay.Config
	used, err := tryDaemonCall(ctx, protocol.MethodOverlayToggle, overlayToggleParams{Target: args[0]}, &cfg)
	if !used {
		cfg, err = mgr.Toggle(args[0])
	}
	if err != nil {
		return overlayError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, cfg, func(w io.Writer) { formatOverlayConfig(w, cfg) })
}

func fetchOverlayConfig(ctx context.Context, mgr *overlay.Manager) (overlay.Config, error) {
	var cfg overlay.Config
	used, err := tryDaemonCall(ctx, protocol.MethodOverlayStatus, nil, &cfg)
	if !used {
		return mgr.Config()
	}
	return cfg, err
}

func saveAndPrintOverlayConfig(ctx context.Context, mgr *overlay.Manager, cfg overlay.Config, asJSON bool, stdout, stderr io.Writer) int {
	var saved overlay.Config
	used, err := tryDaemonCall(ctx, protocol.MethodOverlaySet, cfg, &saved)
	if !used {
		curThemeID, _ := buildThemeService().CurrentID()
		saved, err = mgr.SetConfigForTheme(curThemeID, cfg)
	}
	if err != nil {
		return overlayError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, saved, func(w io.Writer) { formatOverlayConfig(w, saved) })
}

func formatOverlayConfig(w io.Writer, cfg overlay.Config) {
	_, _ = fmt.Fprintf(w, "clock:          enabled=%t style=%s position=%s size=%s\n",
		cfg.Clock.Enabled, cfg.Clock.Style, cfg.Clock.Position, cfg.Clock.Size)
	_, _ = fmt.Fprintf(w, "activate-linux: enabled=%t lang=%s\n",
		cfg.ActivateLinux.Enabled, cfg.ActivateLinux.Lang)
}

func printOverlayUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki overlay [--json] <status|clock|activate|toggle <clock|activate>>")
}

func overlayError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki overlay: %v\n", err)
	return 1
}

func (d *daemonRuntime) registerOverlayHandlers() {
	d.srv.Handle(protocol.MethodOverlayStatus, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		cfg, err := d.overlayMgr.Config()
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return cfg, nil
	})
	d.srv.Handle(protocol.MethodOverlaySet, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		return d.handleOverlaySet(raw)
	})
	d.srv.Handle(protocol.MethodOverlayToggle, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p overlayToggleParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		saved, err := d.overlayMgr.Toggle(p.Target)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		d.publishEvent(protocol.TopicOverlay, "toggled", saved)
		return saved, nil
	})
}

func (d *daemonRuntime) handleOverlaySet(raw json.RawMessage) (any, *protocol.RPCError) {
	var p overlaySetParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	curThemeID, _ := d.themeSvc.CurrentID()
	saved, err := d.saveOverlayConfig(curThemeID, p)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.publishEvent(protocol.TopicOverlay, "updated", saved)
	return saved, nil
}

func (d *daemonRuntime) saveOverlayConfig(curThemeID string, p overlaySetParams) (overlay.Config, error) {
	if !p.ResetTheme {
		return d.overlayMgr.SetConfigForTheme(curThemeID, p.Config)
	}
	var preset overlay.ClockPreset
	if curThemeID != "" {
		if resolved, loadErr := d.themeSvc.Load(curThemeID); loadErr == nil {
			preset = clockPresetFromTheme(resolved.Clock)
		}
	}
	return d.overlayMgr.ResetThemeOverride(curThemeID, preset)
}
