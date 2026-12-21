package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"
)

const notifyUsage = "Usage: kaiki notify [--dry-run] <toggle|open|close|clear|dnd [on|off|toggle]>"

// The shell owns the notifications (Quickshell holds org.freedesktop.Notifications),
// so every subcommand is one call into its "notify" IPC target: the keybind, the
// Waybar bell and a terminal all drive the same state.
func runNotify(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, notifyUsage)
		_, _ = fmt.Fprintln(stdout, "\nOpens or closes the notification hub, clears its history, and turns Do Not")
		_, _ = fmt.Fprintln(stdout, "Disturb on or off (critical notifications still pop up). SUPER + N and the")
		_, _ = fmt.Fprintln(stdout, "Waybar bell call it.")
		return 0
	}
	fs := flag.NewFlagSet("notify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "print the shell call instead of making it")
	if err := fs.Parse(args); err != nil {
		_, _ = fmt.Fprintln(stderr, notifyUsage)
		return 2
	}
	call, ok := notifyCall(fs.Args())
	if !ok {
		_, _ = fmt.Fprintln(stderr, notifyUsage)
		return 2
	}
	argv := append([]string{"ipc", "-c", "kaiki", "call", "notify"}, call...)
	if *dryRun {
		_, _ = fmt.Fprintf(stdout, "would run: qs %s\n", strings.Join(argv, " "))
		return 0
	}
	bin, err := findQuickshellBin()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "kaiki notify: quickshell (qs) is not installed; run: sudo pacman -S quickshell")
		return 1
	}
	if _, errOut, err := (execRunner{}).Run(ctx, bin, argv...); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: the shell did not answer: %v (%s)\n", err, strings.TrimSpace(errOut))
		return 1
	}
	return 0
}

// notifyCall maps the command line to the IPC function and its argument.
func notifyCall(args []string) ([]string, bool) {
	if len(args) == 0 || len(args) > 2 {
		return nil, false
	}
	if args[0] == "dnd" {
		mode := "toggle"
		if len(args) == 2 {
			mode = args[1]
		}
		if mode != "on" && mode != "off" && mode != "toggle" {
			return nil, false
		}
		return []string{"dnd", mode}, true
	}
	switch args[0] {
	case "toggle", "open", "close", "clear":
		return args[:1], len(args) == 1
	default:
		return nil, false
	}
}

// waybarNotifyOff is the bell while the shell is down: no count rather than a
// stale one, and a tooltip that says why.
const waybarNotifyOff = `{"text":"󰂚","alt":"off","class":["off"],"tooltip":"Notifications: the KaikiDE shell is not running"}`

// runWaybarNotify prints one status line for the Waybar bell. Waybar reruns it
// on signal 11, which the shell sends whenever the count or Do Not Disturb
// changes, so nothing polls.
func runWaybarNotify(ctx context.Context, stdout io.Writer) int {
	line := waybarNotifyOff
	if bin, err := findQuickshellBin(); err == nil {
		if out, _, err := (execRunner{}).Run(ctx, bin, "ipc", "-c", "kaiki", "call", "notify", "bar"); err == nil {
			if out = strings.TrimSpace(out); json.Valid([]byte(out)) {
				line = out
			}
		}
	}
	_, _ = fmt.Fprintln(stdout, line)
	return 0
}
