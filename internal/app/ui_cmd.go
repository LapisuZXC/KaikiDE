package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os/exec"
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
	case "calendar", "wallpaper", "theme", "keybinds", "clip":
		return true
	default:
		return false
	}
}

func tryQuickshellPanel(ctx context.Context, panel string, strict bool, stderr io.Writer) bool {
	bin, err := findQuickshellBin()
	if err != nil {
		if strict {
			_, _ = fmt.Fprintln(stderr, "kaiki ui: quickshell (qs) is not installed; run: sudo pacman -S quickshell")
		}
		return false
	}
	_, errOut, runErr := execRunner{}.Run(ctx, bin, "ipc", "-c", "kaiki", "call", "kaiki", "toggle", panel)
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
	_, _ = fmt.Fprintln(w, "Usage: kaiki ui [--mode=auto|pretty|fast] <calendar|wallpaper|theme|keybinds|clip>")
}
