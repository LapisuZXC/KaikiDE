package app

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
	"github.com/LapisuZXC/KaikiDE/internal/tui"
)

func runTUI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		printTUIUsage(stdout)
		return 0
	}
	if len(args) > 1 {
		printTUIUsage(stderr)
		return 2
	}
	rawMode := ""
	if len(args) == 1 {
		rawMode = args[0]
	}
	mode, err := tui.ParseMode(rawMode)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki tui: %v\n", err)
		return 2
	}
	return openTUI(ctx, mode, stderr)
}

func openTUI(ctx context.Context, mode tui.Mode, stderr io.Writer) int {
	if part, ok := feature.ByTUI(string(mode)); ok && partOff(part, stderr) {
		refusePartOff("tui", part, stderr)
		return exitPartOff
	}
	backend := buildLiveTUIBackend()
	if err := tui.Run(ctx, tui.Config{Mode: mode, Backend: backend, Hidden: hiddenTUIModes(stderr)}); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki tui: %v\n", err)
		return 1
	}
	return 0
}

// hiddenTUIModes are the tabs of the parts that are off.
func hiddenTUIModes(stderr io.Writer) []tui.Mode {
	var hidden []tui.Mode
	for _, mode := range tui.Modes() {
		if part, ok := feature.ByTUI(string(mode)); ok && partOff(part, stderr) {
			hidden = append(hidden, mode)
		}
	}
	return hidden
}

func buildLiveTUIBackend() *tui.LiveBackend {
	sockPath, _ := ipc.SocketPath(os.Getenv("XDG_RUNTIME_DIR"))
	hypr, _, _ := connectHyprFromEnv()
	var hyprPort menu.HyprClient
	if hypr != nil {
		hyprPort = hypr
	}
	return tui.NewLiveBackend(tui.LiveDeps{
		SocketPath: sockPath,
		Menu: menu.NewService(menu.Deps{
			Runner: menuExecRunner{},
			Hypr:   hyprPort,
		}),
		Theme:    buildThemeService(),
		Calendar: buildCalendarService(nil),
	})
}

func currentTUIPalette(ctx context.Context) tui.Palette {
	var resolved theme.ResolvedTheme
	if used, err := tryDaemonCall(ctx, protocol.MethodThemeCurrent, nil, &resolved); used && err == nil {
		return tui.PaletteFromTheme(resolved)
	}
	svc := buildThemeService()
	id, err := svc.CurrentID()
	if err != nil {
		return tui.DefaultPalette()
	}
	resolved, err = svc.Load(id)
	if err != nil {
		return tui.DefaultPalette()
	}
	return tui.PaletteFromTheme(resolved)
}

func printTUIUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki tui [keybinds|wifi|power|clip|theme|calendar|pomodoro]")
}
