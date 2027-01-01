package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

// uiRequest is a parsed `kaiki ui` call. Section is set only for the settings hub.
type uiRequest struct {
	mode    string
	panel   string
	section string
}

func runUI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		printUIUsage(stdout)
		return 0
	}
	req, ok := parseUIArgs(args, stderr)
	if !ok {
		return 2
	}
	if uiPartOff(req, stderr) {
		// Not a failure: a keybind or a bar cell may still call the panel.
		return 0
	}
	return showUI(ctx, req, stdout, stderr)
}

func showUI(ctx context.Context, req uiRequest, stdout, stderr io.Writer) int {
	if name, ok := strings.CutPrefix(req.panel, pluginPanelPrefix); ok {
		return runUIPluginPanel(ctx, name, req.mode, stderr)
	}
	switch req.panel {
	case "lang":
		return runUILang(ctx, req.mode, stdout, stderr)
	case "apps":
		return runUIApps(ctx, req.mode, stderr)
	case "launcher":
		return runUILauncher(ctx, req.mode, stderr)
	case "settings":
		return runUISettings(ctx, req, stdout, stderr)
	}
	if req.mode == "fast" {
		return runTUI(ctx, []string{req.panel}, stdout, stderr)
	}
	if tryQuickshellPanel(ctx, req.panel, req.mode == "pretty", stderr) {
		return 0
	}
	if req.mode == "pretty" {
		return 1
	}
	return runTUI(ctx, []string{req.panel}, stdout, stderr)
}

// uiPartOff reports, and says, that the panel or section asked for belongs to
// a part that is switched off.
func uiPartOff(req uiRequest, stderr io.Writer) bool {
	part, owned := feature.ByPanel(req.panel)
	if !owned {
		part, owned = feature.BySection(req.section)
	}
	if !owned || !partOff(part, stderr) {
		return false
	}
	refusePartOff("ui", part, stderr)
	return true
}

func parseUIArgs(args []string, stderr io.Writer) (uiRequest, bool) {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	modeFlag := fs.String("mode", "auto", "auto|pretty|fast")
	if err := fs.Parse(args); err != nil {
		return uiRequest{}, false
	}
	req := uiRequest{mode: *modeFlag, panel: fs.Arg(0), section: fs.Arg(1)}
	if (req.mode != "auto" && req.mode != "pretty" && req.mode != "fast") || fs.NArg() < 1 || fs.NArg() > 2 {
		printUIUsage(stderr)
		return uiRequest{}, false
	}
	if isPluginPanel(req) {
		return req, true
	}
	if !isValidUIPanel(req.panel) {
		_, _ = fmt.Fprintf(stderr, "kaiki ui: unknown panel %q\n", req.panel)
		printUIUsage(stderr)
		return uiRequest{}, false
	}
	return resolveSettingsSection(req, stderr)
}

func isPluginPanel(req uiRequest) bool {
	name, ok := strings.CutPrefix(req.panel, pluginPanelPrefix)
	return ok && req.section == "" && plugin.ValidName(name)
}

// isValidUIPanel accepts the windows and overlays of the parts, the language
// menu, the launcher and the settings hub's older name.
func isValidUIPanel(panel string) bool {
	switch panel {
	case "wallpaper", "lang", "launcher":
		return true
	}
	return slices.ContainsFunc(feature.Registry(), func(p feature.Part) bool {
		return p.Opens(panel)
	})
}

func tryQuickshellPanel(ctx context.Context, panel string, strict bool, stderr io.Writer) bool {
	return callQuickshell(ctx, strict, stderr, "kaiki", "toggle", panel)
}

// callQuickshell calls the shell and reports whether that worked; strict says why not.
func callQuickshell(ctx context.Context, strict bool, stderr io.Writer, target, function string, args ...string) bool {
	err := callShell(ctx, target, function, args...)
	if err == nil {
		return true
	}
	if strict {
		if errors.Is(err, errNoQuickshell) {
			err = fmt.Errorf("%w; run: sudo pacman -S quickshell", err)
		}
		_, _ = fmt.Fprintf(stderr, "kaiki ui: %v\n", err)
	}
	return false
}

func findQuickshellBin() (string, error) {
	for _, cand := range []string{"qs", "quickshell"} {
		if path, err := exec.LookPath(cand); err == nil {
			return path, nil
		}
	}
	return "", exec.ErrNotFound
}

func printUIUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki ui [--mode=auto|pretty|fast] <calendar|settings [section]|theme|keybinds|clip|lang|apps|launcher|plugin:<name>>")
	_, _ = fmt.Fprintf(w, "Settings sections: %s. `kaiki ui wallpaper` is `kaiki ui settings wallpapers`.\n", strings.Join(uiSettingsSectionIDs(), ", "))
}

// runUILang opens the language dropdown under the cursor, which is on the Waybar
// button after a click. Without Quickshell, or in fast mode, the click switches to
// the next language as the button did before the dropdown.
func runUILang(ctx context.Context, mode string, stdout, stderr io.Writer) int {
	if mode != "fast" {
		call := langMenuCall(ctx)
		if callQuickshell(ctx, mode == "pretty", stderr, "lang", call[0], call[1:]...) {
			return 0
		}
		if mode == "pretty" {
			return 1
		}
	}
	return runLang(ctx, []string{"next"}, stdout, stderr)
}

// langMenuCall opens the dropdown at the cursor; without one it opens at the top right.
func langMenuCall(ctx context.Context) []string {
	hypr, _, _ := connectHyprFromEnv()
	if hypr == nil {
		return []string{"toggle"}
	}
	x, y, err := hypr.CursorPos(ctx)
	if err != nil {
		return []string{"toggle"}
	}
	return []string{"toggleAt", strconv.Itoa(x), strconv.Itoa(y)}
}

// runUIApps toggles the apps hub. Without the shell, or in fast mode, rofi's
// window switcher covers half of it: the open windows.
func runUIApps(ctx context.Context, mode string, stderr io.Writer) int {
	if mode != "fast" {
		if callQuickshell(ctx, mode == "pretty", stderr, "apps", "toggle") {
			return 0
		}
		if mode == "pretty" {
			return 1
		}
	}
	if _, errOut, err := (execRunner{}).Run(ctx, "rofi", "-show", "window"); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki ui apps: rofi: %v (%s)\n", err, errOut)
		return 1
	}
	return 0
}
