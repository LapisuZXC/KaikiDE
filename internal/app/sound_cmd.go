package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

const soundUsage = "Usage: kaiki sound [--json] [--dry-run] <status|play [--preview] <event>|event <id> on|off|event <id> file <path|none> [--local]|volume <0-100>|theme <name>|on|off>"

type soundPlayParams struct {
	Event string `json:"event"`
	// Once plays the event at most once per login session.
	Once bool `json:"once,omitempty"`
	// Preview plays it whatever the switches and Do Not Disturb say: the
	// settings hub's preview key.
	Preview bool `json:"preview,omitempty"`
}

type soundPlayResult struct {
	Outcome string `json:"outcome"`
}

func printSoundHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, soundUsage)
	_, _ = fmt.Fprintln(w, "\nSounds for desktop events, each on or off on its own. `status` lists the")
	_, _ = fmt.Fprintln(w, "events with the file each would play. `on` and `off` are the master switch;")
	_, _ = fmt.Fprintln(w, "`event <id> on|off` switches one event, and `event <id> file <path>` gives it")
	_, _ = fmt.Fprintln(w, "your own sound (`none` goes back to the theme's). With --local the file is")
	_, _ = fmt.Fprintln(w, "recorded in ~/.config/kaiki/local.json, which config packs never export;")
	_, _ = fmt.Fprintln(w, "everything else goes to ~/.config/kaiki/sounds.json. kaikid follows both")
	_, _ = fmt.Fprintln(w, "files at once.")
	_, _ = fmt.Fprintln(w, "\n`theme <name>` picks an installed freedesktop sound theme (kaiki-shrine is")
	_, _ = fmt.Fprintln(w, "the bundled one). `play <event>` asks kaikid to make the event's sound now,")
	_, _ = fmt.Fprintln(w, "under the same rules as the real event: the switches, Do Not Disturb and the")
	_, _ = fmt.Fprintln(w, "rate limits. Keybinds use it (the screenshot binds do). `play --preview` plays")
	_, _ = fmt.Fprintln(w, "the sound whatever the switches and Do Not Disturb say, to hear what an")
	_, _ = fmt.Fprintln(w, "event sounds like before switching it on.")
}

func runSound(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		printSoundHelp(stdout)
		return 0
	}
	fs := flag.NewFlagSet("sound", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	dryRun := fs.Bool("dry-run", false, "print what would change instead of writing it")
	if err := fs.Parse(args); err != nil || fs.NArg() == 0 {
		_, _ = fmt.Fprintln(stderr, soundUsage)
		return 2
	}
	rest := fs.Args()
	switch rest[0] {
	case "status":
		if len(rest) != 1 {
			break
		}
		return runSoundStatus(*asJSON, stdout, stderr)
	case "play":
		if params, ok := parseSoundPlay(rest[1:]); ok {
			return runSoundPlay(ctx, params, *asJSON, *dryRun, stdout, stderr)
		}
	default:
		if ch, ok := parseSoundChange(rest); ok {
			return runSoundSet(ch, *asJSON, *dryRun, stdout, stderr)
		}
	}
	_, _ = fmt.Fprintln(stderr, soundUsage)
	return 2
}

// parseSoundPlay reads `<event>` or `--preview <event>`.
func parseSoundPlay(args []string) (soundPlayParams, bool) {
	switch {
	case len(args) == 1:
		return soundPlayParams{Event: args[0]}, true
	case len(args) == 2 && args[0] == "--preview":
		return soundPlayParams{Event: args[1], Preview: true}, true
	}
	return soundPlayParams{}, false
}

// parseSoundChange maps the subcommands that change settings to a change.
func parseSoundChange(args []string) (sound.Change, bool) {
	switch {
	case len(args) == 1 && (args[0] == "on" || args[0] == "off"):
		enabled := args[0] == "on"
		return sound.Change{Enabled: &enabled}, true
	case len(args) == 2 && args[0] == "volume":
		v, err := strconv.Atoi(args[1])
		return sound.Change{Volume: &v}, err == nil
	case len(args) == 2 && args[0] == "theme":
		return sound.Change{Theme: &args[1]}, true
	case len(args) >= 3 && args[0] == "event":
		return parseSoundEventChange(args[1], args[2:])
	}
	return sound.Change{}, false
}

// parseSoundEventChange handles `event <id> on|off` and
// `event <id> file <path|none> [--local]`.
func parseSoundEventChange(id string, args []string) (sound.Change, bool) {
	ch := sound.Change{Event: id}
	switch {
	case len(args) == 1 && (args[0] == "on" || args[0] == "off"):
		enabled := args[0] == "on"
		ch.EventEnabled = &enabled
		return ch, true
	case args[0] == "file" && (len(args) == 2 || (len(args) == 3 && args[2] == "--local")):
		file := args[1]
		if file == "none" {
			file = ""
		}
		ch.EventFile, ch.Local = &file, len(args) == 3
		return ch, true
	}
	return ch, false
}

func runSoundStatus(asJSON bool, stdout, stderr io.Writer) int {
	settings, err := loadSoundSettings()
	if err != nil {
		// The valid part still applies, as it does in kaikid.
		_, _ = fmt.Fprintf(stderr, "kaiki sound: %v\n", err)
	}
	return printSoundStatus(describeSound(settings, err), asJSON, stdout, stderr)
}

func printSoundStatus(st sound.Status, asJSON bool, stdout, stderr io.Writer) int {
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "sounds %s · theme %s · volume %d\n", onOff(st.Enabled), st.Theme, st.Volume)
		width := 0
		for _, e := range st.Events {
			width = max(width, len(e.ID))
		}
		for _, e := range st.Events {
			_, _ = fmt.Fprintf(w, "  %-3s  %-*s  %s\n", onOff(e.Enabled), width, e.ID, describeSoundFile(e))
		}
	})
}

func describeSoundFile(e sound.EventStatus) string {
	switch {
	case e.DisabledByTheme:
		return "(disabled by the theme)"
	case e.File == "":
		return "(no sound in the theme)"
	case e.Source == sound.SourceTheme:
		return e.File
	default:
		return e.File + " (" + e.Source + ")"
	}
}

// runSoundSet writes the change to the settings file. It needs no kaikid:
// the daemon watches the files and follows them.
func runSoundSet(ch sound.Change, asJSON, dryRun bool, stdout, stderr io.Writer) int {
	settings, path, err := editSoundSettings(ch, dryRun)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki sound: %v\n", err)
		if isBadSoundChange(err) {
			return 2
		}
		return 1
	}
	if dryRun {
		_, _ = fmt.Fprintf(stdout, "would set %s in %s\n", describeSoundChange(ch), path)
		return 0
	}
	return writeOutput(stdout, stderr, asJSON, soundResolver().Describe(settings), func(w io.Writer) {
		_, _ = fmt.Fprintln(w, describeSoundChange(ch))
	})
}

func describeSoundChange(ch sound.Change) string {
	var parts []string
	if ch.Enabled != nil {
		parts = append(parts, "sounds "+onOff(*ch.Enabled))
	}
	if ch.Volume != nil {
		parts = append(parts, "volume "+strconv.Itoa(*ch.Volume))
	}
	if ch.Theme != nil {
		parts = append(parts, "theme "+*ch.Theme)
	}
	if ch.EventEnabled != nil {
		parts = append(parts, ch.Event+" "+onOff(*ch.EventEnabled))
	}
	if ch.EventFile != nil {
		file := *ch.EventFile
		if file == "" {
			file = "the theme's sound"
		}
		parts = append(parts, ch.Event+" file "+file)
	}
	return strings.Join(parts, ", ")
}

// runSoundPlay asks kaikid for the sound: it owns Do Not Disturb and the
// rate limits, so a keybind and a real event follow one set of rules.
func runSoundPlay(ctx context.Context, params soundPlayParams, asJSON, dryRun bool, stdout, stderr io.Writer) int {
	event := params.Event
	if _, ok := sound.FindEvent(event); !ok {
		_, _ = fmt.Fprintf(stderr, "kaiki sound: %v: %s (see `kaiki sound status`)\n", sound.ErrUnknownEvent, event)
		return 2
	}
	if dryRun {
		raw, _ := json.Marshal(params)
		_, _ = fmt.Fprintf(stdout, "would call %s %s\n", protocol.MethodSoundPlay, raw)
		return 0
	}
	var res soundPlayResult
	reached, err := tryDaemonCall(ctx, protocol.MethodSoundPlay, params, &res)
	if !reached {
		_, _ = fmt.Fprintln(stderr, "kaiki sound: kaikid is not running; start it with: systemctl --user start kaikid")
		return 1
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki sound: %v\n", err)
		return 1
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s: %s\n", event, res.Outcome)
	})
}

// playSoundEvent asks kaikid for an event's sound from another command (the
// volume keys). A missing kaikid only costs the sound.
func playSoundEvent(ctx context.Context, event string) {
	_, _ = tryDaemonCall(ctx, protocol.MethodSoundPlay, soundPlayParams{Event: event}, nil)
}
