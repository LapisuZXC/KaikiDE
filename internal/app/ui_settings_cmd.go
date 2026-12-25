package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// uiSettingsSection is a section of the settings hub: its name, which is the
// `sectionId` of its shell/*Tab.qml, and the commands that change what it
// shows, for where the hub cannot open.
type uiSettingsSection struct {
	id       string
	commands []string
}

// uiSettingsSections lists the sections in the order of the hub's column. A
// test holds the names to the shell's.
func uiSettingsSections() []uiSettingsSection {
	return []uiSettingsSection{
		{"wallpapers", []string{"kaiki theme wallpaper [next|prev]"}},
		{"animations", []string{
			"kaiki anim status",
			"kaiki anim set [--engine=...] [--style=...] [--intensity=...] [--speed=...] [--drag=true|false] [--blur=true|false]",
		}},
		{"clock", []string{
			"kaiki overlay status",
			"kaiki overlay clock [--enabled=true|false] [--style=...] [--position=...] [--size=S|M|L]",
		}},
		{"fonts", []string{
			"kaiki theme fonts list",
			"kaiki theme fonts set [--ui=<family>] [--mono=<family>] [--cjk=<family>] [--size=<n>] [--reset]",
			"kaiki theme fonts import <font-file>...",
			"kaiki theme fonts delete <filename>",
			"kaiki config edit targets.json  (font_apps and builtin: fonts in other apps)",
		}},
		{"desktop", []string{
			"kaiki theme ui status",
			"kaiki theme ui set [--radius=<n>] [--border-width=<n>] [--glow=<0-1>] [--cursor=<name>] [--cursor-size=<n>]",
			"kaiki theme ui reset [field...]",
			"kaiki desktop status",
			"kaiki desktop set [--style=kaiki|plain] [--idle-lock=<sec|off>] [--idle-dpms=<sec|off>] [--idle-suspend=<sec|off>] [--osd-volume-step=<n>] [--osd-brightness-step=<n>] [--osd-timeout=<ms>]",
			"kaiki desktop reset [field...]",
		}},
		{"notifications", []string{
			"kaiki notify settings [--layout=follow|talismans|stacks] [--history=true|false] [--popup-low=<ms>] [--popup-normal=<ms>] [--popup-max=<n>] [--reset]",
			"kaiki theme ui set [--layout=glass|ledger|shrine]  (the card shape of the stacks layout, per theme)",
			"kaiki theme ui reset layout",
			"kaiki notify dnd [on|off|toggle]",
			"kaiki notify rules",
			"kaiki notify rule <app> <mute|unmute|popup on|off|sound <name>|reset>",
		}},
		{"sounds", []string{
			"kaiki sound status",
			"kaiki sound on|off",
			"kaiki sound volume <0-100>",
			"kaiki sound theme <name>",
			"kaiki sound event <id> on|off",
			"kaiki sound play --preview <event>",
		}},
		{"calendar", []string{
			"kaiki calendar vaults",
			"kaiki calendar set-vault <name>",
			"kaiki calendar settings [--dry-run] [--reminder-lead=<0-120|default>]",
			"kaiki pomodoro preset [--keep-timer] <focus-min> <break-min>",
		}},
		{"files", []string{
			"kaiki config files",
			"kaiki config edit <id>",
			"kaiki config explain [domain[.field]]",
		}},
		{"packs", []string{
			"kaiki pack list",
			"kaiki pack enable|disable [--dry-run] <name>",
			"kaiki pack remove [--dry-run] <name>",
		}},
	}
}

func uiSettingsSectionIDs() []string {
	var ids []string
	for _, s := range uiSettingsSections() {
		ids = append(ids, s.id)
	}
	return ids
}

// resolveSettingsSection settles which panel and section a call names.
func resolveSettingsSection(req uiRequest, stderr io.Writer) (uiRequest, bool) {
	if req.section != "" && req.panel != "settings" {
		printUIUsage(stderr)
		return uiRequest{}, false
	}
	// The hub's name before it held more than wallpapers; keybind files and bar
	// configs written for it keep working.
	if req.panel == "wallpaper" {
		req.panel, req.section = "settings", "wallpapers"
	}
	ids := uiSettingsSectionIDs()
	if req.section != "" && !slices.Contains(ids, req.section) {
		_, _ = fmt.Fprintf(stderr, "kaiki ui: unknown settings section %q; sections: %s\n", req.section, strings.Join(ids, ", "))
		return uiRequest{}, false
	}
	return req, true
}

// runUISettings opens the settings hub. A named section opens the hub on it,
// or closes the hub when that section is already showing, so a keybind for a
// section toggles like any other panel's.
func runUISettings(ctx context.Context, req uiRequest, stdout, stderr io.Writer) int {
	if req.mode == "fast" {
		explainNoSettingsPanel(ctx, "fast mode has no settings panel", req.section, stdout, stderr)
		return 0
	}
	call := []string{"toggle", "settings"}
	if req.section != "" {
		call = []string{"toggleSection", "settings", req.section}
	}
	if callQuickshell(ctx, req.mode == "pretty", stderr, "kaiki", call[0], call[1:]...) {
		return 0
	}
	if req.mode == "auto" {
		explainNoSettingsPanel(ctx, "the Quickshell shell is not running", req.section, stdout, stderr)
	}
	return 1
}

// explainNoSettingsPanel prints why the hub did not open and the commands that
// cover it. From a keybind nobody reads the output, so the reason also goes to
// a desktop notification: a key that does nothing looks broken. A terminal on
// either stream means somebody does read it, through a pager or a redirect.
func explainNoSettingsPanel(ctx context.Context, reason, section string, stdout, stderr io.Writer) {
	_, _ = fmt.Fprintf(stdout, "kaiki ui settings: %s. The same settings from the command line:\n", reason)
	for _, s := range uiSettingsSections() {
		if section == "" || section == s.id {
			_, _ = fmt.Fprintf(stdout, "\n%s\n  %s\n", s.id, strings.Join(s.commands, "\n  "))
		}
	}
	if isTerminalWriter(stdout) || isTerminalWriter(stderr) {
		return
	}
	if _, err := exec.LookPath("notify-send"); err != nil {
		return
	}
	body := "Settings: " + reason + ". Run `kaiki ui --mode=fast settings` in a terminal for the commands that change the same settings."
	_, _, _ = execRunner{}.Run(ctx, "notify-send", "-a", "kaiki", "KaikiDE", body)
}

// isTerminalWriter asks the kernel, as stdinInput does: a keybind's output goes
// to /dev/null, which a character-device check would take for a terminal.
func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}
