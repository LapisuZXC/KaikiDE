package app

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
	"github.com/LapisuZXC/KaikiDE/internal/tui"
)

type menuExecRunner struct{}

func (menuExecRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

func (menuExecRunner) Run(ctx context.Context, stdin []byte, name string, args ...string) (_, _ []byte, err error) {
	ctx, op := trace.Start(ctx, "exec", filepath.Base(name))
	defer func() { op.End(err) }()
	//nolint:gosec // G204: adapter invokes fixed system binaries (nmcli, cliphist, wl-copy, systemctl, dmenu) without shell.
	cmd := exec.CommandContext(ctx, name, args...)
	if len(stdin) > 0 {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if name == "nmcli" {
		// Force C locale on nmcli status keywords (enabled/yes) while keeping UTF-8 SSIDs intact.
		cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "LANGUAGE=C",
			// nmcli reads the Wi-Fi password from stdin through readline: a
			// macro in the user's ~/.inputrc must not rewrite it.
			"INPUTRC=/dev/null")
	}
	if name == "wl-copy" {
		// wl-copy forks a background clipboard owner; Go pipes on stdout/stderr block cmd.Wait.
		return nil, nil, cmd.Run()
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if name != "nmcli" || !slices.Contains(args, "--ask") {
		err := cmd.Run()
		return outBuf.Bytes(), errBuf.Bytes(), err
	}
	asks := &askCounter{out: &outBuf, stop: func() { _ = cmd.Process.Kill() }}
	cmd.Stdout = asks
	err = cmd.Run()
	if err != nil && asks.again {
		err = menu.ErrPasswordRefused
	}
	return outBuf.Bytes(), errBuf.Bytes(), err
}

// nmcliAsks is what nmcli prints, in the C locale, before each question for a
// network's secrets.
const nmcliAsks = "Passwords or encryption keys are required"

// askCounter stops an nmcli that asks a second time. Its one answer was
// refused then, and nmcli would go on asking, although stdin has ended, until
// its own limit of 90 s.
type askCounter struct {
	out   *bytes.Buffer
	stop  func()
	again bool
}

func (a *askCounter) Write(p []byte) (int, error) {
	n, err := a.out.Write(p)
	if !a.again && bytes.Count(a.out.Bytes(), []byte(nmcliAsks)) > 1 {
		a.again = true
		a.stop()
	}
	return n, err
}

func buildMenuService(ctx context.Context, pickerMode string, needPicker bool) (*menu.Service, error) {
	runner := menuExecRunner{}
	picker, err := buildMenuPicker(ctx, runner, pickerMode, needPicker)
	if err != nil {
		return nil, err
	}
	hypr, _, _ := connectHyprFromEnv()
	var hyprPort menu.HyprClient
	if hypr != nil {
		hyprPort = hypr
	}
	return menu.NewService(menu.Deps{
		Runner:     runner,
		Hypr:       hyprPort,
		Picker:     picker,
		BindPlaces: readBindPlaces,
	}), nil
}

func buildMenuPicker(ctx context.Context, runner menu.CommandRunner, mode string, needPicker bool) (menu.Picker, error) {
	norm := strings.ToLower(strings.TrimSpace(mode))
	switch norm {
	case "", "auto", "dmenu", "fuzzel", "rofi", "wofi":
		if !needPicker {
			return nil, nil
		}
		picker := menu.NewDMenuPicker(runner, norm)
		if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
			dmenuTheme := filepath.Join(cfgDir, "rofi", "dmenu.rasi")
			if st, statErr := os.Stat(dmenuTheme); statErr == nil && !st.IsDir() {
				picker.WithRofiTheme(dmenuTheme)
			}
		}
		return picker, nil
	case "tui":
		if !needPicker {
			return nil, nil
		}
		return tui.NewPicker(currentTUIPalette(ctx)), nil
	default:
		return nil, fmt.Errorf("%w: unknown picker %q", menu.ErrInvalidAction, mode)
	}
}

func runMenu(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printMenuUsage(stdout)
		return 0
	}
	if part, ok := feature.ByCommand("menu " + args[0]); ok && !wantsHelp(args[1:]) && partOff(part, stderr) {
		refusePartOff("menu "+args[0], part, stderr)
		return exitPartOff
	}
	switch args[0] {
	case "power":
		return runMenuPower(ctx, args[1:], asJSON, stdout, stderr)
	case "wifi":
		return runMenuWiFi(ctx, args[1:], asJSON, stdout, stderr)
	case "keybinds":
		return runMenuKeybinds(ctx, args[1:], asJSON, stdout, stderr)
	case "clip":
		return runMenuClip(ctx, args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki menu: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runMenuPower(ctx context.Context, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("power", flag.ContinueOnError)
	fs.SetOutput(stderr)
	list := fs.Bool("list", false, "print actions without opening picker")
	pickerMode := fs.String("picker", "auto", "auto|dmenu|fuzzel|rofi|wofi|tui")
	action := fs.String("action", "", "execute power action directly")
	yes := fs.Bool("yes", false, "confirm destructive action")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki menu [--json] power [--list] [--picker=...] [--action=<id>] [--yes]", stderr) {
		return 2
	}
	svc, err := buildMenuService(ctx, *pickerMode, !*list && *action == "")
	if err != nil {
		return menuError(stderr, err)
	}
	if *list {
		actions := menu.PowerActions()
		return writeOutput(stdout, stderr, asJSON, actions, func(w io.Writer) {
			for _, act := range actions {
				_, _ = fmt.Fprintf(w, "%-10s %s\n", act.ID, act.Description)
			}
		})
	}
	if *action != "" {
		if err := svc.ExecutePower(ctx, *action, *yes); err != nil {
			return menuError(stderr, err)
		}
		return writeOutput(stdout, stderr, asJSON, map[string]string{"action": *action}, func(w io.Writer) {
			_, _ = fmt.Fprintf(w, "power action %s executed\n", *action)
		})
	}
	chosen, err := svc.RunPowerMenu(ctx)
	if err != nil {
		return menuError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, chosen, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s\n", chosen.ID)
	})
}

func runMenuWiFi(ctx context.Context, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("wifi", flag.ContinueOnError)
	fs.SetOutput(stderr)
	list := fs.Bool("list", false, "print networks without opening picker")
	pickerMode := fs.String("picker", "auto", "auto|dmenu|fuzzel|rofi|wofi|tui")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki menu [--json] wifi [--list] [--picker=...]", stderr) {
		return 2
	}
	svc, err := buildMenuService(ctx, *pickerMode, !*list)
	if err != nil {
		return menuError(stderr, err)
	}
	if *list {
		state, err := svc.WiFiStatus(ctx)
		if err != nil {
			return menuError(stderr, err)
		}
		return writeOutput(stdout, stderr, asJSON, state, func(w io.Writer) { formatWiFiState(w, state) })
	}
	result, err := svc.RunWiFiMenu(ctx)
	if err != nil {
		return menuError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, map[string]string{"result": result}, func(w io.Writer) {
		_, _ = fmt.Fprintln(w, result)
	})
}

func runMenuKeybinds(ctx context.Context, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("keybinds", flag.ContinueOnError)
	fs.SetOutput(stderr)
	list := fs.Bool("list", false, "print keybinds without opening picker")
	pickerMode := fs.String("picker", "auto", "auto|dmenu|fuzzel|rofi|wofi|tui")
	category := fs.String("category", "all", "all|configuration|windows|apps")
	query := fs.String("query", "", "search query")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki menu [--json] keybinds [--list] [--picker=...] [--category=...] [--query=...]", stderr) {
		return 2
	}
	svc, err := buildMenuService(ctx, *pickerMode, !*list)
	if err != nil {
		return menuError(stderr, err)
	}
	if *list {
		entries, err := svc.Keybinds(ctx, *category, *query)
		if err != nil {
			return menuError(stderr, err)
		}
		return writeOutput(stdout, stderr, asJSON, entries, func(w io.Writer) {
			for _, e := range entries {
				_, _ = fmt.Fprintf(w, "%-20s [%-13s] %s\n", e.Keys, e.Category, e.Label())
			}
		})
	}
	chosen, err := svc.RunKeybindsMenu(ctx, *category, *query)
	if err != nil {
		return menuError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, chosen, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s  %s\n", chosen.Keys, chosen.Action)
	})
}

func runMenuClip(ctx context.Context, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("clip", flag.ContinueOnError)
	fs.SetOutput(stderr)
	list := fs.Bool("list", false, "print clipboard entries without opening picker")
	pickerMode := fs.String("picker", "auto", "auto|dmenu|fuzzel|rofi|wofi|tui")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !requireNoArgs(fs.Args(), "Usage: kaiki menu [--json] clip [--list] [--picker=...]", stderr) {
		return 2
	}
	svc, err := buildMenuService(ctx, *pickerMode, !*list)
	if err != nil {
		return menuError(stderr, err)
	}
	if *list {
		entries, err := svc.ClipList(ctx)
		if err != nil {
			return menuError(stderr, err)
		}
		return writeOutput(stdout, stderr, asJSON, entries, func(w io.Writer) {
			for _, e := range entries {
				_, _ = fmt.Fprintf(w, "%s\t%s\n", e.ID, e.Preview)
			}
		})
	}
	chosen, err := svc.RunClipMenu(ctx)
	if err != nil {
		return menuError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, chosen, func(w io.Writer) {
		if chosen.ID == "" {
			_, _ = fmt.Fprintln(w, "clipboard history wiped")
			return
		}
		_, _ = fmt.Fprintln(w, chosen.Preview)
	})
}

func formatWiFiState(w io.Writer, state menu.WiFiState) {
	if !state.Enabled {
		_, _ = fmt.Fprintln(w, "wifi: disabled")
		return
	}
	_, _ = fmt.Fprintf(w, "wifi: enabled (active=%s)\n", state.ActiveSSID)
	for _, n := range state.Networks {
		marker := " "
		if n.Active {
			marker = "*"
		}
		_, _ = fmt.Fprintf(w, "%s %-24s %3d%% %s\n", marker, n.SSID, n.Signal, n.Security)
	}
}

func printMenuUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki menu [--json] <power|wifi|keybinds|clip> [--list] [--picker=auto|dmenu|fuzzel|rofi|wofi|tui]")
}

func menuError(stderr io.Writer, err error) int {
	if errors.Is(err, menu.ErrCanceled) {
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "kaiki menu: %v\n", err)
	if errors.Is(err, menu.ErrInvalidAction) || errors.Is(err, menu.ErrInvalidCategory) || errors.Is(err, menu.ErrConfirmationRequired) {
		return 2
	}
	return 1
}
