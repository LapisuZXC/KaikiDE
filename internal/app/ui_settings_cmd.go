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

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

// uiSettingsSections lists the sections in the order of the hub's column.
func uiSettingsSections() []feature.Section {
	var sections []feature.Section
	for _, part := range feature.Registry() {
		sections = append(sections, part.Sections...)
	}
	return sections
}

func uiSettingsSectionIDs() []string {
	var ids []string
	for _, s := range uiSettingsSections() {
		ids = append(ids, s.ID)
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
	// Its name while it listed only packs.
	if req.section == "packs" {
		req.section = "parts"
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
		if section == "" || section == s.ID {
			_, _ = fmt.Fprintf(stdout, "\n%s\n  %s\n", s.ID, strings.Join(s.Terminal, "\n  "))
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
