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

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

const notifyUsage = "Usage: kaiki notify [--dry-run] <toggle|open|close|clear|dnd [on|off|toggle]|layout [talismans|stacks]|rules|rule <app> ...>"

// The hub layouts: the paranormal talismans (the default) and the plain stacks.
const (
	notifyLayoutTalismans = "talismans"
	notifyLayoutStacks    = "stacks"
)

// kaikid owns the notifications (ADR-0010), so every subcommand is one call
// to it: the keybind, the Waybar bell and a terminal all drive one state, and
// the shell follows it.
func runNotify(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, notifyUsage)
		_, _ = fmt.Fprintln(stdout, "\nOpens or closes the notification hub, clears its history, and turns Do Not")
		_, _ = fmt.Fprintln(stdout, "Disturb on or off (critical notifications still pop up). SUPER + N and the")
		_, _ = fmt.Fprintln(stdout, "Waybar bell call it; kaikid keeps the notifications. `layout` shows or sets")
		_, _ = fmt.Fprintln(stdout, "the hub's look: talismans (the paranormal board) or stacks (plain cards in")
		_, _ = fmt.Fprintln(stdout, "one pile per app), saved in ~/.config/kaiki/notifications.json; the shell")
		_, _ = fmt.Fprintln(stdout, "follows the file at once.")
		_, _ = fmt.Fprintln(stdout, "\n`rules` lists the per-app rules; `rule <app> ...` changes one (also on the")
		_, _ = fmt.Fprintln(stdout, "hub's Rules tab). Critical notifications break through every rule.")
		_, _ = fmt.Fprintln(stdout, notifyRulesUsage)
		return 0
	}
	fs := flag.NewFlagSet("notify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "print the kaikid call instead of making it")
	if err := fs.Parse(args); err != nil {
		_, _ = fmt.Fprintln(stderr, notifyUsage)
		return 2
	}
	if code, ok := runNotifyFileCmd(fs.Args(), *dryRun, stdout, stderr); ok {
		return code
	}
	if code, ok := runNotifySystemCmd(ctx, fs.Args(), stdout, stderr); ok {
		return code
	}
	method, params, ok := notifyCall(fs.Args())
	if !ok {
		_, _ = fmt.Fprintln(stderr, notifyUsage)
		return 2
	}
	if *dryRun {
		raw := []byte{}
		if params != nil {
			raw, _ = json.Marshal(params)
		}
		_, _ = fmt.Fprintln(stdout, strings.TrimSpace("would call "+method+" "+string(raw)))
		return 0
	}
	reached, err := tryDaemonCall(ctx, method, params, nil)
	if !reached {
		_, _ = fmt.Fprintln(stderr, "kaiki notify: kaikid is not running; start it with: systemctl --user start kaikid")
		return 1
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return 1
	}
	return 0
}

// runNotifyFileCmd runs the subcommands that edit notifications.json and so
// need no kaikid; ok is false for any other.
func runNotifyFileCmd(args []string, dryRun bool, stdout, stderr io.Writer) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case "layout":
		return runNotifyLayout(args[1:], dryRun, stdout, stderr), true
	case "rule":
		return runNotifyRule(args[1:], dryRun, stdout, stderr), true
	case "rules":
		return runNotifyRules(stdout, stderr), true
	default:
		return 0, false
	}
}

// notifyCall maps the command line to the kaikid method and its params.
func notifyCall(args []string) (string, any, bool) {
	if len(args) == 0 || len(args) > 2 {
		return "", nil, false
	}
	switch args[0] {
	case "dnd":
		mode := "toggle"
		if len(args) == 2 {
			mode = args[1]
		}
		if mode != "on" && mode != "off" && mode != "toggle" {
			return "", nil, false
		}
		return protocol.MethodNotifyDND, map[string]string{"mode": mode}, true
	case "toggle", "open", "close":
		return protocol.MethodNotifyHub, map[string]string{"mode": args[0]}, len(args) == 1
	case "clear":
		return protocol.MethodNotifyClear, nil, len(args) == 1
	default:
		return "", nil, false
	}
}

// waybarNotifyOff is the bell while kaikid is down: no count rather than a
// stale one, and a tooltip that says why.
const waybarNotifyOff = `{"text":"󰂚","alt":"off","class":["off"],"tooltip":"Notifications: kaikid is not running"}`

// runWaybarNotify prints one status line for the Waybar bell. Waybar reruns it
// on signal 11, which kaikid sends whenever the bell changes, so nothing polls.
func runWaybarNotify(ctx context.Context, stdout io.Writer) int {
	line := waybarNotifyOff
	var bar json.RawMessage
	if reached, err := tryDaemonCall(ctx, protocol.MethodNotifyBar, nil, &bar); reached && err == nil && json.Valid(bar) {
		line = string(bar)
	}
	_, _ = fmt.Fprintln(stdout, line)
	return 0
}

func notifySettingsPath() string {
	return filepath.Join(kaikiDirs().Config, "notifications.json")
}

var errNotifySettingsNotObject = errors.New("not a JSON object")

// readNotifySettings returns the settings as raw keys, so a write keeps every
// key it does not know. A missing file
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
