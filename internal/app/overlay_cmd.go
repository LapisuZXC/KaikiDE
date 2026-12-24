package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

type overlayToggleParams struct {
	Target string `json:"target"`
}

// overlaySetParams is a patch: only the fields a client names change. A
// "themes" key is not part of it; the per-theme map is the daemon's to keep.
type overlaySetParams struct {
	overlay.Patch
	// ThemeID is the theme the client shows; empty means the active one.
	ThemeID string `json:"theme_id,omitempty"`
	// Reset names the fields to return to the theme's own value: "clock.style".
	Reset      []string `json:"reset,omitempty"`
	ResetTheme bool     `json:"reset_theme,omitempty"`
}

// overlaySetResult is the saved config with the theme the look was saved for.
type overlaySetResult struct {
	overlay.Config
	ThemeID string `json:"theme_id,omitempty"`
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
		return overlayWatermarkRemoved(stderr)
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
	dryRun, args := peelDryRun(args)
	fs := flag.NewFlagSet("clock", flag.ContinueOnError)
	fs.SetOutput(stderr)
	enabled := fs.String("enabled", "", "true|false")
	style := fs.String("style", "", "stacked|outline|editorial|cyber|analog|japanese")
	position := fs.String("position", "", "top-left|top-center|top-right|center|bottom-left|bottom-right")
	size := fs.String("size", "", "S|M|L")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki overlay [--json] clock [--dry-run] [--enabled=true|false] [--style=...] [--position=...] [--size=S|M|L]", stderr) {
		return 2
	}
	on, ok := optionalBoolFlag(*enabled, "kaiki overlay clock", "enabled", stderr)
	if !ok {
		return 2
	}
	patch := overlay.Patch{Clock: overlay.ClockPreset{
		Enabled:  on,
		Style:    overlay.ClockStyle(*style),
		Position: overlay.ClockPosition(*position),
		Size:     overlay.ClockSize(*size),
	}}
	if dryRun {
		return previewOverlayConfig(ctx, mgr, patch, asJSON, stdout, stderr)
	}
	return saveAndPrintOverlayConfig(ctx, mgr, patch, asJSON, stdout, stderr)
}

// overlayWatermarkRemoved answers the commands of the removed watermark. They
// keep failing by name for a release, so a keybind or script that still calls
// one says what happened instead of "unknown subcommand".
func overlayWatermarkRemoved(stderr io.Writer) int {
	_, _ = fmt.Fprintln(stderr, "kaiki overlay: the Activate Linux watermark was removed in 0.5, see CHANGELOG")
	return 2
}

func runOverlayToggle(ctx context.Context, mgr *overlay.Manager, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "activate" || args[0] == "activate-linux") {
		return overlayWatermarkRemoved(stderr)
	}
	if len(args) != 1 || args[0] != "clock" {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki overlay [--json] toggle clock")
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

// saveAndPrintOverlayConfig sends only the flags that were given. Reading the
// config first and sending it back whole would undo a change made in between.
func saveAndPrintOverlayConfig(ctx context.Context, mgr *overlay.Manager, patch overlay.Patch, asJSON bool, stdout, stderr io.Writer) int {
	var saved overlay.Config
	used, err := tryDaemonCall(ctx, protocol.MethodOverlaySet, overlaySetParams{Patch: patch}, &saved)
	if !used {
		curThemeID, _ := buildThemeService().CurrentID()
		saved, err = mgr.Update(curThemeID, patch)
	}
	if err != nil {
		return overlayError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, saved, func(w io.Writer) { formatOverlayConfig(w, saved) })
}

func previewOverlayConfig(ctx context.Context, mgr *overlay.Manager, patch overlay.Patch, asJSON bool, stdout, stderr io.Writer) int {
	if err := patch.Validate(); err != nil {
		return overlayError(stderr, err)
	}
	cfg, err := fetchOverlayConfig(ctx, mgr)
	if err != nil {
		return overlayError(stderr, err)
	}
	cfg.Clock = cfg.Clock.WithPreset(patch.Clock)
	return writeOutput(stdout, stderr, asJSON, cfg, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "would write to %s:\n", filepath.Join(kaikiConfigRoot(), "kaiki", "overlay.json"))
		formatOverlayConfig(w, cfg)
	})
}

func formatOverlayConfig(w io.Writer, cfg overlay.Config) {
	_, _ = fmt.Fprintf(w, "clock: enabled=%t style=%s position=%s size=%s\n",
		cfg.Clock.Enabled, cfg.Clock.Style, cfg.Clock.Position, cfg.Clock.Size)
}

func printOverlayUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki overlay [--json] <status|clock|toggle clock>")
}

func overlayError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki overlay: %v\n", err)
	return 1
}

func (d *daemonRuntime) registerOverlayHandlers() {
	d.srv.Handle(protocol.MethodOverlayStatus, func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		_, op := trace.Start(ctx, "overlay", "read-status")
		st, err := overlayStatusWithSources(d.overlayMgr, d.themeSvc)
		op.End(err)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return st, nil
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
	// Under themeMu, so a theme switch cannot change the active theme between
	// reading its id and saving the clock look under it.
	d.themeMu.Lock()
	defer d.themeMu.Unlock()
	target, err := d.settingsTheme(p.ThemeID)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	saved, err := d.saveOverlayConfig(target, p)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.publishEvent(protocol.TopicOverlay, "updated", saved)
	return overlaySetResult{Config: saved, ThemeID: target.id}, nil
}

func (d *daemonRuntime) saveOverlayConfig(target settingsTarget, p overlaySetParams) (overlay.Config, error) {
	own := clockPresetFromTheme(target.theme.Clock)
	switch {
	case p.ResetTheme && target.inactive:
		if err := d.overlayMgr.RemoveThemeOverride(target.id); err != nil {
			return overlay.Config{}, err
		}
		return d.overlayMgr.Config()
	case p.ResetTheme:
		return d.overlayMgr.ResetThemeOverride(target.id, own)
	}
	return d.overlayMgr.EditTheme(overlay.Edit{
		ThemeID: target.id, ThemeDefault: own, Inactive: target.inactive,
		Patch: p.Patch, Reset: p.Reset,
	})
}
