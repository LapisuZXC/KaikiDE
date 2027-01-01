package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const desktopUsage = `Usage: kaiki desktop [--json] status
       kaiki desktop [--json] set [--dry-run] [--style=kaiki|plain] [--launcher=rofi|eyes]
                                  [--idle-lock=<sec|off>] [--idle-dpms=<sec|off>] [--idle-suspend=<sec|off>]
                                  [--osd-volume-step=<1-50>] [--osd-brightness-step=<1-50>] [--osd-timeout=<ms>]
                                  [--osd-show=on|off]
       kaiki desktop [--json] reset [--dry-run] [field...]

Settings of the desktop that belong to no theme, saved in
~/.config/kaiki/desktop.json: when the idle session locks, the screens switch
off and the machine suspends (30-86400 seconds, or off), how far one press of
a volume or brightness key moves the level, whether a press shows
the level on screen, and how long it stays there (300-10000 ms). The style is the look of the shell: kaiki, or plain
without kanji marks, talismans and the shrine; while it is not set, a
notification layout you chose decides it. The launcher is what the bar button
and SUPER + A open (kaiki ui launcher): rofi, or eyes, the one of KaikiDE. "reset" with no field restores every default. Fields:
style, launcher, idle.lock, idle.dpms, idle.suspend, osd.volume_step, osd.brightness_step,
osd.timeout_ms, osd.show.

The idle times are written to ~/.config/hypr/hypridle.conf. A hypridle.conf
you wrote yourself is left alone, and the idle times then cannot be set here.`

func buildDesktopService() *desktop.Service {
	return desktop.New(desktop.Deps{
		ConfigDir: kaikiConfigRoot(),
		Runner:    execRunner{},
		Live:      os.Getenv("WAYLAND_DISPLAY") != "",

		DerivedStyle: derivedStyle,
	})
}

// desktopIdleTimeouts are the idle times `kaiki deploy apply` renders
// hypridle.conf with. A broken desktop.json gives the defaults: a deploy must
// not fail on it.
func desktopIdleTimeouts() hypridle.Timeouts {
	settings, _ := buildDesktopService().Settings()
	return hypridle.Timeouts{Lock: settings.Idle.Lock, DPMS: settings.Idle.DPMS, Suspend: settings.Idle.Suspend}
}

// desktopStatus is the status as a client gets it: with the id under which
// the user's own hypridle.conf or template is listed, so the hub's Open
// button asks `v1/config.open` for it and never names a path.
func desktopStatus(st desktop.Status) desktop.Status {
	if st.Values.Launcher == desktop.LauncherEyes {
		st.RofiIn = filesOpeningRofi()
	}
	if st.Hypridle.ManagedBy == "" {
		return st
	}
	for _, f := range kaikiDirs().Files(theme.TemplateNames()) {
		if f.Path == st.Hypridle.ManagedBy {
			st.Hypridle.OpenID = f.ID
			break
		}
	}
	return st
}

// setDesktop applies a patch here, without kaikid.
func setDesktop(ctx context.Context, p desktopSetParams) (desktop.Status, error) {
	st, err := buildDesktopService().Set(ctx, p.Patch, p.Reset)
	return desktopStatus(st), err
}

// desktopSetParams is a patch: only the fields a client names change, and
// `reset` returns fields to their defaults.
type desktopSetParams struct {
	desktop.Patch
	Reset []string `json:"reset,omitempty"`
}

func runDesktop(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, desktopUsage)
		return 0
	}
	sub, args := args[0], args[1:]
	dryRun := false
	if sub != "status" {
		dryRun, args = peelDryRun(args)
	}
	var p desktopSetParams
	var ok bool
	switch sub {
	case "status":
		return runDesktopStatus(ctx, args, asJSON, stdout, stderr)
	case "set":
		p, ok = parseDesktopSetArgs(args, stderr)
	case "reset":
		p, ok = parseDesktopResetArgs(args, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki desktop: unknown subcommand %q\n%s\n", sub, desktopUsage)
	}
	if !ok {
		return 2
	}
	if dryRun {
		return previewDesktop(p, asJSON, stdout, stderr)
	}
	st, err := saveDesktop(ctx, p)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki desktop: %v\n", err)
		return 1
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatDesktopStatus(w, st) })
}

var errOldKaikid = errors.New("the running kaikid has only rofi; restart it: systemctl --user restart kaikid")

// saveDesktop goes through kaikid when it runs: it serializes the writers of
// desktop.json and tells the shell, so the OSD and an open hub follow the change.
func saveDesktop(ctx context.Context, p desktopSetParams) (desktop.Status, error) {
	var st desktop.Status
	used, err := tryDaemonCall(ctx, protocol.MethodDesktopSet, p, &st)
	if !used {
		return setDesktop(ctx, p)
	}
	if err == nil && p.Launcher != nil && len(st.Launchers) == 0 {
		return st, errOldKaikid // it passes over what it does not know
	}
	return st, err
}

func previewDesktop(p desktopSetParams, asJSON bool, stdout, stderr io.Writer) int {
	st, writes, err := buildDesktopService().Preview(p.Patch, p.Reset)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki desktop: %v\n", err)
		return 1
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) {
		if len(writes) == 0 {
			_, _ = fmt.Fprintf(w, "nothing to change in %s\n", st.File)
			return
		}
		_, _ = fmt.Fprintf(w, "would write to %s:\n", strings.Join(writes, " and "))
		formatDesktopValues(w, st)
	})
}

func runDesktopStatus(ctx context.Context, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(stderr, desktopUsage)
		return 2
	}
	var st desktop.Status
	used, err := tryDaemonCall(ctx, protocol.MethodDesktopStatus, nil, &st)
	if !used {
		st = desktopStatus(buildDesktopService().Status())
	} else if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki desktop: %v\n", err)
		return 1
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatDesktopStatus(w, st) })
}

// desktopSetFlags maps each flag of `kaiki desktop set` to the field it fills.
func desktopSetFlags() map[string]func(p *desktop.Patch) **int {
	return map[string]func(p *desktop.Patch) **int{
		"--idle-lock":           func(p *desktop.Patch) **int { return &p.Idle.Lock },
		"--idle-dpms":           func(p *desktop.Patch) **int { return &p.Idle.DPMS },
		"--idle-suspend":        func(p *desktop.Patch) **int { return &p.Idle.Suspend },
		"--osd-volume-step":     func(p *desktop.Patch) **int { return &p.OSD.VolumeStep },
		"--osd-brightness-step": func(p *desktop.Patch) **int { return &p.OSD.BrightnessStep },
		"--osd-timeout":         func(p *desktop.Patch) **int { return &p.OSD.TimeoutMS },
	}
}

// setDesktopWord fills the settings that take a word and not a number. It
// reports whether the flag is one of them and, for a wrong word, what it wants.
func setDesktopWord(p *desktop.Patch, name, val string) (isWord bool, wants string) {
	switch name {
	case "--style":
		if !slices.Contains(desktop.Styles(), val) {
			return true, "one of " + strings.Join(desktop.Styles(), ", ")
		}
		p.Style = &val
	case "--launcher":
		if !slices.Contains(desktop.Launchers(), val) {
			return true, "one of " + strings.Join(desktop.Launchers(), ", ")
		}
		p.Launcher = &val
	case "--osd-show":
		if val != "on" && val != "off" {
			return true, "on or off"
		}
		show := val == "on"
		p.OSD.Show = &show
	default:
		return false, ""
	}
	return true, ""
}

func parseDesktopSetArgs(args []string, stderr io.Writer) (desktopSetParams, bool) {
	var p desktopSetParams
	for _, arg := range args {
		name, val, _ := strings.Cut(arg, "=")
		if isWord, wants := setDesktopWord(&p.Patch, name, val); isWord {
			if wants != "" {
				_, _ = fmt.Fprintf(stderr, "kaiki desktop set: %s wants %s, got %q\n", name, wants, val)
				return desktopSetParams{}, false
			}
			continue
		}
		field, known := desktopSetFlags()[name]
		if !known {
			_, _ = fmt.Fprintf(stderr, "kaiki desktop set: unknown arg %q\n", arg)
			return desktopSetParams{}, false
		}
		// "off" is how a person says 0 for an idle time.
		if val == "off" && strings.HasPrefix(name, "--idle-") {
			val = "0"
		}
		n, err := strconv.Atoi(val)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "kaiki desktop set: %s wants a number, got %q\n", name, val)
			return desktopSetParams{}, false
		}
		*field(&p.Patch) = &n
	}
	if p.Patch == (desktop.Patch{}) {
		_, _ = fmt.Fprintln(stderr, desktopUsage)
		return desktopSetParams{}, false
	}
	return p, true
}

func parseDesktopResetArgs(args []string, stderr io.Writer) (desktopSetParams, bool) {
	for _, arg := range args {
		if !slices.Contains(desktop.Fields(), arg) {
			_, _ = fmt.Fprintf(stderr, "kaiki desktop reset: unknown field %q (fields: %s)\n", arg, strings.Join(desktop.Fields(), ", "))
			return desktopSetParams{}, false
		}
	}
	if len(args) == 0 {
		args = desktop.Fields()
	}
	return desktopSetParams{Reset: args}, true
}

// idleText spells an idle time for a person: "5 min", "1 min 30 s", "never".
func idleText(sec int) string {
	switch {
	case sec == 0:
		return "never"
	case sec%60 == 0:
		return fmt.Sprintf("%d min", sec/60)
	case sec < 60:
		return fmt.Sprintf("%d s", sec)
	default:
		return fmt.Sprintf("%d min %d s", sec/60, sec%60)
	}
}

func formatDesktopValues(w io.Writer, st desktop.Status) {
	percent := func(v int) string { return strconv.Itoa(v) + "%" }
	millis := func(v int) string { return strconv.Itoa(v) + " ms" }
	rows := []struct {
		field    string
		val, def int
		text     func(int) string
	}{
		{"idle.lock", st.Values.Idle.Lock, st.Defaults.Idle.Lock, idleText},
		{"idle.dpms", st.Values.Idle.DPMS, st.Defaults.Idle.DPMS, idleText},
		{"idle.suspend", st.Values.Idle.Suspend, st.Defaults.Idle.Suspend, idleText},
		{"osd.volume_step", st.Values.OSD.VolumeStep, st.Defaults.OSD.VolumeStep, percent},
		{"osd.brightness_step", st.Values.OSD.BrightnessStep, st.Defaults.OSD.BrightnessStep, percent},
		{"osd.timeout_ms", st.Values.OSD.TimeoutMS, st.Defaults.OSD.TimeoutMS, millis},
	}
	style := st.Values.Style
	if from := st.Sources["style"].File; from != "" && from != st.File {
		style += "  (from the notification layout in " + from + ")"
	}
	_, _ = fmt.Fprintf(w, "  %-20s %s\n", "style", style)
	launcherNote := ""
	if slices.Contains(st.Overridden, "launcher") {
		launcherNote = fmt.Sprintf("  (default: %s)", st.Defaults.Launcher)
	}
	_, _ = fmt.Fprintf(w, "  %-20s %s%s\n", "launcher", st.Values.Launcher, launcherNote)
	for _, r := range rows {
		note := ""
		if slices.Contains(st.Overridden, r.field) {
			note = fmt.Sprintf("  (default: %s)", r.text(r.def))
		}
		_, _ = fmt.Fprintf(w, "  %-20s %s%s\n", r.field, r.text(r.val), note)
	}
	note := ""
	if slices.Contains(st.Overridden, "osd.show") {
		note = fmt.Sprintf("  (default: %s)", onOff(st.Defaults.OSD.Show))
	}
	_, _ = fmt.Fprintf(w, "  %-20s %s%s\n", "osd.show", onOff(st.Values.OSD.Show), note)
}

func formatDesktopStatus(w io.Writer, st desktop.Status) {
	formatDesktopValues(w, st)
	if st.Hypridle.ManagedBy != "" {
		_, _ = fmt.Fprintf(w, "The idle times are managed by your %s and are not applied from here.\n", st.Hypridle.ManagedBy)
	}
	if st.Hypridle.Backup != "" {
		_, _ = fmt.Fprintf(w, "Kept your previous hypridle.conf as %s\n", st.Hypridle.Backup)
	}
	if len(st.RofiIn) > 0 {
		_, _ = fmt.Fprintf(w, "Still opens rofi: %s. Put `kaiki ui launcher` in place of its rofi command.\n", strings.Join(st.RofiIn, ", "))
	}
	if st.FileError != "" {
		_, _ = fmt.Fprintf(w, "Not in effect: %s\n", st.FileError)
		return
	}
	_, _ = fmt.Fprintf(w, "Your changes are saved in %s\n", st.File)
}

func (d *daemonRuntime) registerDesktopHandlers() {
	d.srv.Handle(protocol.MethodDesktopStatus, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return desktopStatus(buildDesktopService().Status()), nil
	})
	d.srv.Handle(protocol.MethodDesktopSet, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p desktopSetParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		d.desktopMu.Lock()
		defer d.desktopMu.Unlock()
		st, err := setDesktop(ctx, p)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		// The shell's OSD reads its hold time from this event.
		d.publishEvent(protocol.TopicDesktop, "updated", st)
		d.styleSent = styleKey(st)
		// A notification layout that follows the style changed with it.
		d.publishNotifySettings()
		if p.Launcher != nil && st.Values.Launcher == desktop.LauncherEyes {
			d.blurLauncher(ctx)
		}
		return st, nil
	})
}
