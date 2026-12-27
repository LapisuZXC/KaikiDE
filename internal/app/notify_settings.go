package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

const notifySettingsUsage = "Usage: kaiki notify [--dry-run] settings [--json] [--layout=follow|talismans|stacks] [--history=true|false] [--popup-low=<ms>] [--popup-normal=<ms>] [--popup-max=<n>] [--popup-fullscreen=true|false] [--reset]"

// editNotifySettings merges a patch into notifications.json and returns the
// settings in force after it. Every key the patch does not name is kept, the
// rules included. A patch that changes nothing writes nothing (changed is
// false), and a file kaikid cannot read is an error, never replaced.
func editNotifySettings(patch notify.SettingsPatch, dryRun bool) (notify.Settings, bool, error) {
	path := notifySettingsPath()
	plan, err := planNotifySettings(path, patch)
	if err != nil {
		return notify.Settings{}, false, err
	}
	if !plan.changed || dryRun {
		// What keepStyle would write down is the style in force now.
		return plan.after.Following(layoutOfStyle(styleInForce())), plan.changed, nil
	}
	if plan.layoutChanged {
		if err := keepStyle(); err != nil {
			return notify.Settings{}, false, err
		}
	}
	unlock, err := lockNotifySettings(path, true)
	if err != nil {
		return notify.Settings{}, false, err
	}
	defer unlock()
	// Another writer may have come first.
	plan, err = planNotifySettings(path, patch)
	if err != nil {
		return notify.Settings{}, false, err
	}
	return plan.after.Following(followedLayout()), true, writeNotifySettings(path, plan.keys)
}

// notifySettingsPlan is what a patch makes of notifications.json as it is now.
type notifySettingsPlan struct {
	keys                   map[string]json.RawMessage
	after                  notify.Settings
	changed, layoutChanged bool
}

func planNotifySettings(path string, patch notify.SettingsPatch) (notifySettingsPlan, error) {
	keys, err := readNotifySettings(path)
	if err != nil {
		return notifySettingsPlan{}, err
	}
	layout := notify.ChosenLayout(keys)
	before, err := notify.ParseSettings(keys)
	if err != nil {
		return notifySettingsPlan{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := patch.Apply(keys); err != nil {
		return notifySettingsPlan{}, err
	}
	after, err := notify.ParseSettings(keys)
	if err != nil {
		return notifySettingsPlan{}, err
	}
	return notifySettingsPlan{keys: keys, after: after, changed: after != before, layoutChanged: notify.ChosenLayout(keys) != layout}, nil
}

// parseNotifySettingsFlags maps the flags to a patch: a flag left out is a
// setting left as it is.
func parseNotifySettingsFlags(args []string, stderr io.Writer) (notify.SettingsPatch, bool, bool) {
	fs := flag.NewFlagSet("settings", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the settings as JSON")
	layout := fs.String("layout", "", "follow|talismans|stacks: follow takes the one of the style")
	history := fs.String("history", "", "true|false: keep the history on disk")
	popupPatch := popupFlags(fs)
	reset := fs.Bool("reset", false, "back to the defaults; the per-app rules are kept")
	if err := fs.Parse(args); err != nil {
		return notify.SettingsPatch{}, false, false
	}
	if !requireNoArgs(fs.Args(), notifySettingsUsage, stderr) {
		return notify.SettingsPatch{}, false, false
	}
	patch := notify.SettingsPatch{Reset: notify.Reset{All: *reset}}
	var ok bool
	if patch.History, ok = optionalBoolFlag(*history, "kaiki notify settings", "history", stderr); !ok {
		return notify.SettingsPatch{}, false, false
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "layout" {
			patch.Layout = layout
		}
	})
	patch.Popup = popupPatch()
	// A value out of range is a usage error, whatever the file holds.
	if err := patch.Apply(map[string]json.RawMessage{}); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return notify.SettingsPatch{}, false, false
	}
	return patch, *asJSON, true
}

func runNotifySettings(ctx context.Context, args []string, dryRun bool, stdout, stderr io.Writer) int {
	patch, asJSON, ok := parseNotifySettingsFlags(args, stderr)
	if !ok {
		return 2
	}
	st, err := applyNotifySettings(ctx, patch, dryRun)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return 1
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) {
		if dryRun && !patch.Empty() {
			_, _ = fmt.Fprintf(w, "would write to %s:\n", notifySettingsPath())
		}
		formatNotifySettings(w, st)
	})
}

// applyNotifySettings sends a change to kaikid, which tells the shell at
// once; the command writes the file itself only when no kaikid runs. A read or a dry run needs no kaikid.
func applyNotifySettings(ctx context.Context, patch notify.SettingsPatch, dryRun bool) (notify.SettingsStatus, error) {
	if !dryRun && !patch.Empty() {
		var st notify.SettingsStatus
		if used, err := tryDaemonCall(ctx, protocol.MethodNotifySettings, patch, &st); used {
			return st, err
		}
	}
	s, _, err := editNotifySettings(patch, dryRun)
	return notifySettingsStatus(s), err
}

// notifySettingsStatus is the `v1/notify.settings` reply and the `settings`
// event: the settings with their defaults, ranges and sources.
func notifySettingsStatus(s notify.Settings) notify.SettingsStatus {
	st := notify.StatusOf(s, followedLayout())
	st.Sources = s.Sources(notifySettingsPath())
	if desk := buildDesktopService().Status(); s.LayoutChoice == notify.LayoutFollow {
		st.Sources["layout"] = desk.Sources["style"]
	}
	return st
}

func formatNotifySettings(w io.Writer, s notify.SettingsStatus) {
	history := "off (in memory only)"
	if s.History {
		history = "on"
	}
	layout := s.Layout
	if s.Choice == notify.LayoutFollow {
		layout += " (follows the style)"
	}
	_, _ = fmt.Fprintf(w, "layout        %s\n", layout)
	_, _ = fmt.Fprintf(w, "history       %s\n", history)
	_, _ = fmt.Fprintf(w, "popup low     %d ms\n", s.Popup.LowMS)
	_, _ = fmt.Fprintf(w, "popup normal  %d ms\n", s.Popup.NormalMS)
	_, _ = fmt.Fprintf(w, "popup max     %d\n", s.Popup.Max)
	fullscreen := "wait in the hub"
	if s.Popup.Fullscreen {
		fullscreen = "show"
	}
	_, _ = fmt.Fprintf(w, "fullscreen    popups %s\n", fullscreen)
}

// mapNotifySettingsError: a bad value and a file kaikid cannot follow are
// both "the request was not applied", as for the other settings writes.
func mapNotifySettingsError(err error) *protocol.RPCError {
	if errors.Is(err, notify.ErrBadSettings) {
		return &protocol.RPCError{Code: protocol.CodeValidationFailed, Message: err.Error()}
	}
	return mapDomainRPCError(err)
}

// popupFlags declares the popup flags. After the parse the returned function
// gives the patch of those that were set, or nil.
func popupFlags(fs *flag.FlagSet) func() *notify.PopupPatch {
	low := fs.Int("popup-low", -1, "how long a low popup stays, in ms")
	normal := fs.Int("popup-normal", -1, "how long a normal popup stays, in ms")
	maxShown := fs.Int("popup-max", -1, "how many popups show at once")
	fullscreen := fs.Bool("popup-fullscreen", false, "show popups over a fullscreen window")
	return func() *notify.PopupPatch {
		var p notify.PopupPatch
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "popup-low":
				p.LowMS = low
			case "popup-normal":
				p.NormalMS = normal
			case "popup-max":
				p.Max = maxShown
			case "popup-fullscreen":
				p.Fullscreen = fullscreen
			}
		})
		if p == (notify.PopupPatch{}) {
			return nil
		}
		return &p
	}
}
