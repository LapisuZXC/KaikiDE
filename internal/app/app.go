// Package app wires the kaiki and kaikid binaries without domain logic.
package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

// Version stores the default build version (overridden at link time via -ldflags -X).
//
//nolint:gochecknoglobals // Injected at build time via -ldflags -X for packaged releases.
var Version = "0.0.0-dev"

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	return runProgram(ctx, 0, name, args...)
}

// runProgram waits for the program and its output; with a grace, for the output
// no longer than that once the program ended or ctx is done.
func runProgram(ctx context.Context, grace time.Duration, name string, args ...string) (string, string, error) {
	ctx, op := trace.Start(ctx, "exec", filepath.Base(name))
	//nolint:gosec // G204: adapter invokes fixed system binaries without a shell (args passed as slice).
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = grace
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	op.End(err)
	return outBuf.String(), errBuf.String(), err
}

type osSignaler struct{}

func (osSignaler) SignalPID(pid int, sig syscall.Signal) error {
	return syscall.Kill(pid, sig)
}

// RunCLI parses the CLI subcommand and returns the process exit code.
func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return RunCLIWithInput(ctx, args, stdinInput(), stdout, stderr)
}

// RunCLIWithInput is RunCLI with an explicit Input, so confirmation prompts can be tested.
func RunCLIWithInput(ctx context.Context, args []string, in Input, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		printRootUsage(stdout)
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		_, _ = fmt.Fprintf(stdout, "kaiki %s\n", Version)
		return 0
	}
	migrateLayout(args, stderr)
	return dispatchCLICommand(ctx, args[0], args[1:], in, stdout, stderr)
}

type cliHandler func(context.Context, []string, io.Writer, io.Writer) int

// cliCommand is one row of the root command table. Dispatch and `kaiki help`
// both read the table, so a command cannot exist without a help line.
type cliCommand struct {
	name    string
	summary string
	run     cliHandler // nil for version and help, handled before dispatch
}

func cliCommands(in Input) []cliCommand {
	deploy := func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return runDeploy(ctx, args, in, stdout, stderr)
	}
	pack := func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return runPack(ctx, args, in, stdout, stderr)
	}
	config := func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return runConfig(ctx, args, in, stdout, stderr)
	}
	login := func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return runLogin(ctx, args, in, stdout, stderr)
	}
	theme := func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return runTheme(ctx, args, in, stdout, stderr)
	}
	return []cliCommand{
		{"theme", "Switch, list, import and export themes; wallpapers and fonts", theme},
		{"anim", "Window animations: hyprimate physics or native fallback", runAnim},
		{"ui", "Open a panel: theme, settings, calendar, clipboard, keybinds, lang, apps, launcher", runUI},
		{"launcher", "The applications of the eye launcher, in their order", runLauncher},
		{"menu", "Power, Wi-Fi, clipboard and keybind menus in a launcher", runMenu},
		{"tui", "Keyboard control panel in the terminal", runTUI},
		{"calendar", "Calendar days, months and vaults", runCalendar},
		{"pomodoro", "Pomodoro timer: status, toggle, presets", runPomodoro},
		{"overlay", "Desktop clock and other overlays", runOverlay},
		{"waybar", "Status modules for Waybar", runWaybar},
		{"lang", "Input languages: list and switch layouts and fcitx5 methods", runLang},
		{"caffeine", "Keep the screen awake: no idle lock or blanking", runCaffeine},
		{"osd", "Change volume or brightness and show the level", runOSD},
		{"desktop", "Idle lock, screen-off and suspend times; volume and brightness steps", runDesktop},
		{"notify", "Notification hub and Do Not Disturb", runNotify},
		{"sound", "Sounds for desktop events: switches, theme, volume", runSound},
		{"assets", "List and import bundled art with its license", runAssets},
		{"deploy", "Install the desktop configs, check status, roll back", deploy},
		{"login", "Graphical login screen (SDDM) in the active theme: enable, disable, status", login},
		{"wine", "Windows programs through Wine: set up, status, display driver", runWine},
		{"pack", "Export or apply a config pack: a directory, archive or git URL", pack},
		{"plugin", "Bar buttons installed by config packs: list, enable, disable", runPlugin},
		{"feature", "Built-in parts of KaikiDE: list, switch on or off", runFeature},
		{"config", "Where each setting comes from, and the files you can edit", config},
		{"diag", "Session health, config validation and logs", runDiag},
		{"version", "Print the version", nil},
		{"help", "Show this help", nil},
	}
}

func printRootUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "kaiki: the KaikiDE command line")
	_, _ = fmt.Fprintln(w, "\nUsage: kaiki <command> [args...]\n\nCommands:")
	for _, c := range cliCommands(Input{}) {
		_, _ = fmt.Fprintf(w, "  %-10s  %s\n", c.name, c.summary)
	}
	_, _ = fmt.Fprintln(w, "\nRun 'kaiki <command> --help' for its subcommands and flags.")
}

func dispatchCLICommand(ctx context.Context, cmd string, args []string, in Input, stdout, stderr io.Writer) int {
	for _, c := range cliCommands(in) {
		if c.name == cmd && c.run != nil {
			if part, ok := feature.ByCommand(cmd); ok && !asksForHelp(args) && !wantsHelp(args) && partOff(part, stderr) {
				refusePartOff(cmd, part, stderr)
				return exitPartOff
			}
			if answerLeafHelp(ctx, cmd, args, c.run, stdout) {
				return 0
			}
			return c.run(ctx, args, stdout, stderr)
		}
	}
	_, _ = fmt.Fprintf(stderr, "kaiki: unknown command %q; run 'kaiki help' for the list\n", cmd)
	return 2
}

func isHelpArgs(args []string) bool {
	return len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help"
}

// asksForHelp is isHelpArgs behind an optional --json.
func asksForHelp(args []string) bool {
	_, args = peelJSONFlag(args)
	return isHelpArgs(args)
}

func peelJSONFlag(args []string) (bool, []string) {
	if len(args) > 0 && args[0] == "--json" {
		return true, args[1:]
	}
	return false, args
}

// peelDryRun takes --dry-run out of a command's flags, wherever it stands
// among them; after "--" it is text.
func peelDryRun(args []string) (bool, []string) {
	flags := args
	if i := slices.Index(args, "--"); i >= 0 {
		flags = args[:i]
	}
	i := slices.Index(flags, "--dry-run")
	if i < 0 {
		return false, args
	}
	return true, slices.Concat(args[:i], args[i+1:])
}

func parsePositiveInt(raw string) (int, bool) {
	n, err := strconv.Atoi(raw)
	return n, err == nil && n > 0
}

func requireNoArgs(args []string, usage string, stderr io.Writer) bool {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(stderr, usage)
		return false
	}
	return true
}

func connectHyprFromEnv() (*hypripc.Client, string, string) {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	sig := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	sock, err := hypripc.SocketPath(runtimeDir, sig)
	if err != nil {
		return nil, runtimeDir, sig
	}
	return hypripc.NewClient(sock), runtimeDir, sig
}
