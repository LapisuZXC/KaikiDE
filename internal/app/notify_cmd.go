package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/renameio/v2"
)

const notifyUsage = "Usage: kaiki notify [--dry-run] <toggle|open|close|clear|dnd [on|off|toggle]|layout [talismans|stacks]>"

// The hub layouts: the paranormal talismans (the default) and the plain stacks.
const (
	notifyLayoutTalismans = "talismans"
	notifyLayoutStacks    = "stacks"
)

// The shell owns the notifications (Quickshell holds org.freedesktop.Notifications),
// so every subcommand is one call into its "notify" IPC target: the keybind, the
// Waybar bell and a terminal all drive the same state.
func runNotify(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, notifyUsage)
		_, _ = fmt.Fprintln(stdout, "\nOpens or closes the notification hub, clears its history, and turns Do Not")
		_, _ = fmt.Fprintln(stdout, "Disturb on or off (critical notifications still pop up). SUPER + N and the")
		_, _ = fmt.Fprintln(stdout, "Waybar bell call it. `layout` shows or sets the hub's look: talismans (the")
		_, _ = fmt.Fprintln(stdout, "paranormal board) or stacks (plain cards in one pile per app), saved in")
		_, _ = fmt.Fprintln(stdout, "~/.config/kaiki/notifications.json; the shell follows the file at once.")
		return 0
	}
	fs := flag.NewFlagSet("notify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "print the shell call instead of making it")
	if err := fs.Parse(args); err != nil {
		_, _ = fmt.Fprintln(stderr, notifyUsage)
		return 2
	}
	if fs.NArg() > 0 && fs.Arg(0) == "layout" {
		return runNotifyLayout(fs.Args()[1:], *dryRun, stdout, stderr)
	}
	call, ok := notifyCall(fs.Args())
	if !ok {
		_, _ = fmt.Fprintln(stderr, notifyUsage)
		return 2
	}
	argv := notifyIPCArgs(call...)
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

// notifyIPCArgs is the qs command line that calls the shell's "notify" target.
func notifyIPCArgs(call ...string) []string {
	return append([]string{"ipc", "-c", "kaiki", "call", "notify"}, call...)
}

// notifyCall maps the command line to the IPC function and its argument.
func notifyCall(args []string) ([]string, bool) {
	if len(args) == 0 || len(args) > 2 {
		return nil, false
	}
	switch args[0] {
	case "dnd":
		mode := "toggle"
		if len(args) == 2 {
			mode = args[1]
		}
		if mode != "on" && mode != "off" && mode != "toggle" {
			return nil, false
		}
		return []string{"dnd", mode}, true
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
		if out, _, err := (execRunner{}).Run(ctx, bin, notifyIPCArgs("bar")...); err == nil {
			if out = strings.TrimSpace(out); json.Valid([]byte(out)) {
				line = out
			}
		}
	}
	_, _ = fmt.Fprintln(stdout, line)
	return 0
}

func notifySettingsPath() string {
	return filepath.Join(kaikiDirs().Config, "notifications.json")
}

var errNotifySettingsNotObject = errors.New("not a JSON object")

// readNotifySettings returns the settings as raw keys, so a write keeps every
// key it does not know (the coming per-app rules among them). A missing file
// is empty settings; a broken one is an error, never silently replaced.
func readNotifySettings(path string) (map[string]json.RawMessage, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, err
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	// JSON null decodes to a nil map without an error.
	if settings == nil {
		return nil, fmt.Errorf("%s: %w", path, errNotifySettingsNotObject)
	}
	return settings, nil
}

func notifyLayoutOf(settings map[string]json.RawMessage) string {
	var layout string
	if err := json.Unmarshal(settings["layout"], &layout); err == nil && layout == notifyLayoutStacks {
		return notifyLayoutStacks
	}
	return notifyLayoutTalismans
}

func runNotifyLayout(args []string, dryRun bool, stdout, stderr io.Writer) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != notifyLayoutTalismans && args[0] != notifyLayoutStacks) {
		_, _ = fmt.Fprintln(stderr, notifyUsage)
		return 2
	}
	path := notifySettingsPath()
	settings, err := readNotifySettings(path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return 1
	}
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stdout, notifyLayoutOf(settings))
		return 0
	}
	if dryRun {
		_, _ = fmt.Fprintf(stdout, "would set layout to %s in %s\n", args[0], path)
		return 0
	}
	settings["layout"] = json.RawMessage(`"` + args[0] + `"`)
	if err := writeNotifySettings(path, settings); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "layout: %s\n", args[0])
	return 0
}

// writeNotifySettings replaces the file atomically, so the shell watching it
// never reads half a file.
func writeNotifySettings(path string, settings map[string]json.RawMessage) error {
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return renameio.WriteFile(path, append(out, '\n'), 0o600)
}
