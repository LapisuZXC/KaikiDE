package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"strconv"
)

func runUI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		printUIUsage(stdout)
		return 0
	}
	mode, panel, ok := parseUIArgs(args, stderr)
	if !ok {
		return 2
	}
	switch panel {
	case "lang":
		return runUILang(ctx, mode, stdout, stderr)
	case "apps":
		return runUIApps(ctx, mode, stderr)
	}
	if mode == "fast" {
		return runUIFallbackTUI(ctx, panel, stdout, stderr)
	}
	if tryQuickshellPanel(ctx, panel, mode == "pretty", stderr) {
		return 0
	}
	if mode == "pretty" {
		return 1
	}
	return runUIFallbackTUI(ctx, panel, stdout, stderr)
}

func parseUIArgs(args []string, stderr io.Writer) (mode, panel string, ok bool) {
	fs := flag.NewFlagSet("ui", flag.ContinueOnError)
	fs.SetOutput(stderr)
	modeFlag := fs.String("mode", "auto", "auto|pretty|fast")
	if err := fs.Parse(args); err != nil {
		return "", "", false
	}
	if (*modeFlag != "auto" && *modeFlag != "pretty" && *modeFlag != "fast") || fs.NArg() != 1 {
		printUIUsage(stderr)
		return "", "", false
	}
	panel = fs.Arg(0)
	if !isValidUIPanel(panel) {
		_, _ = fmt.Fprintf(stderr, "kaiki ui: unknown panel %q\n", panel)
		printUIUsage(stderr)
		return "", "", false
	}
	return *modeFlag, panel, true
}

func isValidUIPanel(panel string) bool {
	switch panel {
	case "calendar", "wallpaper", "theme", "keybinds", "clip", "lang", "apps":
		return true
	default:
		return false
	}
}

func tryQuickshellPanel(ctx context.Context, panel string, strict bool, stderr io.Writer) bool {
	return callQuickshell(ctx, strict, stderr, "kaiki", "toggle", panel)
}

// callQuickshell calls a function of an IpcHandler target in the kaiki shell.
func callQuickshell(ctx context.Context, strict bool, stderr io.Writer, target string, fnArgs ...string) bool {
	bin, err := findQuickshellBin()
	if err != nil {
		if strict {
			_, _ = fmt.Fprintln(stderr, "kaiki ui: quickshell (qs) is not installed; run: sudo pacman -S quickshell")
		}
		return false
	}
	argv := append([]string{"ipc", "-c", "kaiki", "call", target}, fnArgs...)
	_, errOut, runErr := execRunner{}.Run(ctx, bin, argv...)
	if runErr != nil {
		if strict {
			_, _ = fmt.Fprintf(stderr, "kaiki ui: qs ipc call failed: %v (%s)\n", runErr, errOut)
		}
		return false
	}
	return true
}

func findQuickshellBin() (string, error) {
	for _, cand := range []string{"qs", "quickshell"} {
		if path, err := exec.LookPath(cand); err == nil {
			return path, nil
		}
	}
	return "", exec.ErrNotFound
}

func runUIFallbackTUI(ctx context.Context, panel string, stdout, stderr io.Writer) int {
	tab := panel
	if tab == "wallpaper" {
		tab = "theme"
	}
	return runTUI(ctx, []string{tab}, stdout, stderr)
}

func printUIUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki ui [--mode=auto|pretty|fast] <calendar|wallpaper|theme|keybinds|clip|lang|apps>")
}

// runUILang opens the language dropdown under the cursor, which is on the Waybar
// button after a click. Without Quickshell, or in fast mode, the click switches to
// the next language as the button did before the dropdown.
func runUILang(ctx context.Context, mode string, stdout, stderr io.Writer) int {
	if mode != "fast" {
		if callQuickshell(ctx, mode == "pretty", stderr, "lang", langMenuCall(ctx)...) {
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
