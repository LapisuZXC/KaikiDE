package app

import (
	"fmt"
	"io"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
)

func printAnimUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki anim [--json] <status|apply|set|build-hyprimate|rebuild-hyprimate> [args...]")
}

func formatAnimStatus(w io.Writer, rep anim.StatusReport) {
	r := rep.Resolution
	_, _ = fmt.Fprintf(w, "Engine: %s (requested=%s, fallback=%t)\n", r.EffectiveEngine, r.RequestedEngine, r.Fallback)
	if r.FallbackReason != "" {
		_, _ = fmt.Fprintf(w, "Fallback reason: %s\n", r.FallbackReason)
	}
	_, _ = fmt.Fprintf(w, "Style: %s · Intensity: %s · Speed: %s · Drag: %t · Blur: %t\n",
		rep.Config.WindowStyle, rep.Config.Intensity, rep.Config.Speed, rep.Config.DragEnabled, rep.Config.BlurEnabled)
	_, _ = fmt.Fprintf(w, "Plugin loaded: %t · suppress_event=maximize: %t\n", rep.PluginLoaded, rep.SuppressMaximizeRule)
	if r.Stamp != nil {
		if r.Stamp.ABIHash != "" {
			_, _ = fmt.Fprintf(w, "ABI stamp: %s (abi=%s, %s)\n", r.Stamp.HyprlandTag, shortenABIHash(r.Stamp.ABIHash), r.Stamp.BuiltAt)
		} else {
			_, _ = fmt.Fprintf(w, "ABI stamp: %s (%s)\n", r.Stamp.HyprlandTag, r.Stamp.BuiltAt)
		}
	}
	if len(rep.HyprimateErrors) > 0 {
		_, _ = fmt.Fprintln(w, "Hyprimate config errors:")
		for _, line := range rep.HyprimateErrors {
			_, _ = fmt.Fprintf(w, "  %s\n", line)
		}
	}
}

func shortenABIHash(s string) string {
	if prefix, suffix, ok := strings.Cut(s, "_"); ok && len(prefix) > 12 {
		return prefix[:12] + "_" + suffix
	}
	if len(s) > 16 {
		return s[:16]
	}
	return s
}

func formatAnimApply(w io.Writer, rep anim.ApplyReport) {
	mode := "applied"
	if rep.DryRun {
		mode = "dry-run"
	}
	_, _ = fmt.Fprintf(w, "Animations %s: effective=%s style=%s -> %s\n",
		mode, rep.Resolution.EffectiveEngine, rep.Config.WindowStyle, rep.OutputLuaPath)
	if rep.Resolution.Fallback {
		_, _ = fmt.Fprintf(w, "Fallback active: %s\n", rep.Resolution.FallbackReason)
	}
	if rep.Resolution.GazeError != "" {
		_, _ = fmt.Fprintf(w, "Showing swarm, gaze could not be installed: %s\n", rep.Resolution.GazeError)
	}
	if rep.PluginAction != "" {
		_, _ = fmt.Fprintf(w, "Plugin: %s (reloaded=%t)\n", rep.PluginAction, rep.Reloaded)
	}
}

func formatAnimConfig(w io.Writer, cfg anim.Config, dryRun bool) {
	did := "Saved"
	if dryRun {
		did = "Would save"
	}
	_, _ = fmt.Fprintf(w, "%s anim config: engine=%s style=%s intensity=%s speed=%s drag=%t blur=%t\n",
		did, cfg.Engine, cfg.WindowStyle, cfg.Intensity, cfg.Speed, cfg.DragEnabled, cfg.BlurEnabled)
}

func formatAnimBuild(w io.Writer, res anim.BuildResult) {
	_, _ = fmt.Fprintf(w, "Built hyprimate.so for Hyprland %s -> %s (sha256=%s)\n",
		res.Stamp.HyprlandTag, res.Stamp.SOPath, res.Stamp.SOSHA256)
	if res.RestartRequired {
		_, _ = fmt.Fprintln(w, "Hyprland was updated since session start; restart Hyprland to load the newly built hyprimate plugin.")
	}
}
