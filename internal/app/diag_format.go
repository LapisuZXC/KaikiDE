package app

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func printDiagUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki diag [--json] <health|validate|hypr|sample|asset-check|shot|reload|mimes|logs> [args...]")
}

func formatValidate(w io.Writer, rep diag.ValidateReport) {
	for _, st := range rep.Steps {
		tag := " OK "
		if !st.OK {
			tag = "FAIL"
		}
		if st.Detail != "" {
			_, _ = fmt.Fprintf(w, "[%s] %s — %s\n", tag, st.Name, st.Detail)
			continue
		}
		_, _ = fmt.Fprintf(w, "[%s] %s\n", tag, st.Name)
	}
}

func formatHyprErrors(w io.Writer, errs []string) {
	if len(errs) == 0 {
		_, _ = fmt.Fprintln(w, "OK (0 errors)")
		return
	}
	for _, line := range errs {
		_, _ = fmt.Fprintln(w, line)
	}
}

func writeOutput(stdout, stderr io.Writer, asJSON bool, payload any, textFn func(io.Writer)) int {
	if !asJSON {
		textFn(stdout)
		return 0
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki: encode json: %v\n", err)
		return 1
	}
	return 0
}

func formatHealth(w io.Writer, rep diag.HealthReport) {
	ver := rep.HyprVersion
	if ver == "" {
		ver = "unavailable"
	}
	sockStatus := "DOWN"
	if rep.KaikiSocketPresent {
		sockStatus = "UP"
	}
	_, _ = fmt.Fprintf(w, "=== HYPRLAND & KAIKID ===\n  kaiki=%s  hyprland=%s  kaiki.sock=%s\n", rep.KaikiVersion, ver, sockStatus)
	if note := hyprCompatNote(rep.HyprCompat); note != "" {
		_, _ = fmt.Fprintf(w, "  [WARN] %s\n", note)
	}
	if rep.WineProblem != "" {
		_, _ = fmt.Fprintf(w, "  [WARN] %s\n", rep.WineProblem)
	}
	_, _ = fmt.Fprintln(w, "\n=== DAEMONS ===")
	names := make([]string, 0, len(rep.Daemons))
	for name := range rep.Daemons {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		state := "DOWN"
		if rep.Daemons[name] {
			state = "UP"
		}
		_, _ = fmt.Fprintf(w, "  [%-4s] %s\n", state, name)
	}
	if rep.Wallpaper != "" {
		_, _ = fmt.Fprintf(w, "\n=== WALLPAPER (awww) ===\n  %s\n", strings.ReplaceAll(rep.Wallpaper, "\n", "\n  "))
	}
}

func formatHyprState(w io.Writer, rep diag.HyprStateReport) {
	formatMonitors(w, rep.Monitors)
	_, _ = fmt.Fprintln(w, "--- layers ---")
	formatLayers(w, rep.Layers)
	_, _ = fmt.Fprintln(w, "--- clients ---")
	formatClients(w, rep.Clients)
}

func formatMonitors(w io.Writer, mons []hypripc.Monitor) {
	for _, m := range mons {
		_, _ = fmt.Fprintf(
			w, "  %s: %dx%d@%.0fHz scale=%.2f logical=%dx%d active_ws=%d\n",
			m.Name, m.Width, m.Height, m.RefreshRate, m.Scale, m.LogicalWidth(), m.LogicalHeight(), m.ActiveWorkspace.ID,
		)
	}
}

func formatClients(w io.Writer, clients []hypripc.ClientInfo) {
	for _, c := range clients {
		_, _ = fmt.Fprintf(
			w, "  ws=%-2d pid=%-7d float=%-5t at=%v size=%v class=%s title=%q\n",
			c.Workspace.ID, c.PID, c.Floating, c.At, c.Size, c.Class, c.Title,
		)
	}
}

func formatLayers(w io.Writer, layers []hypripc.LayerSurface) {
	for _, l := range layers {
		_, _ = fmt.Fprintf(
			w, "  %s [%-10s] ns=%-18s x=%d y=%d %dx%d\n",
			l.Monitor, l.LevelName, l.Namespace, l.X, l.Y, l.W, l.H,
		)
	}
}

func formatBinds(w io.Writer, binds []hypripc.Bind) {
	for _, b := range binds {
		if strings.Contains(b.Dispatcher, "exec") || (b.Modmask&64) != 0 {
			_, _ = fmt.Fprintf(w, "  mod=%-3d key=%-10s -> %s %s\n", b.Modmask, b.Key, b.Dispatcher, b.Arg)
		}
	}
}

func formatSample(w io.Writer, rep diag.SampleReport) {
	_, _ = fmt.Fprintf(w, "Image: %s (%dx%d)\n", rep.Path, rep.Width, rep.Height)
	for _, sp := range rep.Samples {
		_, _ = fmt.Fprintf(w, "  (%d,%d) -> %s rgb(%d,%d,%d)\n", sp.Point.X, sp.Point.Y, sp.Hex, sp.RGB.R, sp.RGB.G, sp.RGB.B)
	}
	if rep.HasContrast {
		_, _ = fmt.Fprintf(
			w, "  WCAG contrast (%s vs %s): %.2f:1\n",
			rep.Samples[0].Hex, rep.Samples[1].Hex, rep.ContrastRatio,
		)
	}
}

func formatAssetReport(w io.Writer, rep diag.AssetReport) {
	for _, it := range rep.Items {
		flags := strings.Join(it.Flags, " ")
		_, _ = fmt.Fprintf(w, "  %-34s %dx%-6d (%.2f) mode=%-8s %s\n", it.Name, it.Width, it.Height, it.Ratio, it.Mode, flags)
	}
}

func formatShot(w io.Writer, res diag.ShotResult) {
	if res.Geometry == "" {
		_, _ = fmt.Fprintf(w, "Captured %s -> %s\n", res.Mode, res.Output)
		return
	}
	_, _ = fmt.Fprintf(w, "Captured %s %s (%s) -> %s\n", res.Mode, res.Target, res.Geometry, res.Output)
}

func formatReload(w io.Writer, rep diag.ReloadReport) {
	for _, st := range rep.Steps {
		tag := " OK "
		if !st.OK {
			tag = "FAIL"
		}
		_, _ = fmt.Fprintf(w, "[%s] %s: %s\n", tag, st.Target, st.Detail)
	}
}

func formatMimes(w io.Writer, rep diag.MimeReport) {
	_, _ = fmt.Fprintln(w, "=== XDG DEFAULT APPS ===")
	for _, e := range rep.Entries {
		_, _ = fmt.Fprintf(w, "  %-72s -> %s\n", e.MIME, e.Handler)
	}
}

func formatLogs(w io.Writer, res diag.LogsResult) {
	_, _ = fmt.Fprintf(w, "=== %s (%s) ===\n", res.Service, res.Source)
	for _, line := range res.Lines {
		_, _ = fmt.Fprintln(w, line)
	}
}

// hyprCompatNote explains a Hyprland version KaikiDE is not built for.
func hyprCompatNote(c diag.Compat) string {
	switch c {
	case diag.CompatTooOld:
		return "Hyprland is older than " + diag.HyprTarget() + ": the Lua config KaikiDE writes will not load; update Hyprland"
	case diag.CompatNewer:
		return "Hyprland is newer than " + diag.HyprTarget() + ", which KaikiDE is tested on: config keys or the hyprimate ABI may have changed (kaiki anim status shows the engine in use)"
	case diag.CompatUnknown:
		return "could not read the Hyprland version (a git build, or no Hyprland IPC)"
	}
	return ""
}
