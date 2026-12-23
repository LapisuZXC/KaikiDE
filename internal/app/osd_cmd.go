package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/osd"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

const osdUsage = "Usage: kaiki osd [--dry-run] <volume|brightness> <up|down|mute>"

func runOSD(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, osdUsage)
		_, _ = fmt.Fprintln(stdout, "\nChanges the volume (wpctl) or the screen brightness (brightnessctl) and shows")
		_, _ = fmt.Fprintln(stdout, "the new level in the shell's on-screen display. The media keys call it.")
		_, _ = fmt.Fprintln(stdout, "Brightness has no mute.")
		return 0
	}
	fs := flag.NewFlagSet("osd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "print the commands instead of running them")
	if err := fs.Parse(args); err != nil || fs.NArg() != 2 {
		_, _ = fmt.Fprintln(stderr, osdUsage)
		return 2
	}
	kind, action := osd.Kind(fs.Arg(0)), osd.Action(fs.Arg(1))
	steps := osdSteps(stderr)
	apply, read, err := osd.CommandsWith(kind, action, steps)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki osd: %v\n%s\n", err, osdUsage)
		return 2
	}
	if *dryRun {
		printOSDPlan(stdout, kind, apply, read)
		return 0
	}
	return applyOSD(ctx, kind, action, steps, stdout, stderr)
}

// osdSteps reads how far a key press moves the level from desktop.json. The
// file is read here, not asked of kaikid: a key press must not wait for the
// daemon. A broken file costs the setting, never the key.
func osdSteps(stderr io.Writer) osd.Steps {
	settings, err := buildDesktopService().Settings()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki osd: using the default steps: %v\n", err)
	}
	return osd.Steps{Volume: settings.OSD.VolumeStep, Brightness: settings.OSD.BrightnessStep}
}

func printOSDPlan(w io.Writer, kind osd.Kind, apply, read []string) {
	_, _ = fmt.Fprintf(w, "would run: %s\n", strings.Join(apply, " "))
	if read != nil {
		_, _ = fmt.Fprintf(w, "would run: %s\n", strings.Join(read, " "))
	}
	_, _ = fmt.Fprintf(w, "would run: qs ipc -c kaiki call osd level %s <percent> <muted>\n", kind)
}

func applyOSD(ctx context.Context, kind osd.Kind, action osd.Action, steps osd.Steps, stdout, stderr io.Writer) int {
	level, err := osd.Service{Runner: execRunner{}, Steps: steps}.Apply(ctx, kind, action)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki osd: %v\n", err)
		return 1
	}
	muted := ""
	if level.Muted {
		muted = " muted"
	}
	_, _ = fmt.Fprintf(stdout, "%s %d%%%s\n", level.Kind, level.Percent, muted)
	// The change already happened; a shell that is down or not installed only
	// costs the popup, so the key press still succeeds.
	if err := showOSD(ctx, level); err != nil && !errors.Is(err, errNoQuickshell) {
		_, _ = fmt.Fprintf(stderr, "kaiki osd: the shell did not show the level: %v\n", err)
	}
	if event := osdSoundEvent(level); event != "" {
		playSoundEvent(ctx, event)
	}
	return 0
}

var errNoQuickshell = errors.New("quickshell (qs) is not installed")

func showOSD(ctx context.Context, level osd.Level) error {
	bin, err := findQuickshellBin()
	if err != nil {
		return errNoQuickshell
	}
	if _, errOut, err := (execRunner{}).Run(ctx, bin, osd.ShowArgs(level)...); err != nil {
		return fmt.Errorf("qs ipc: %w (%s)", err, strings.TrimSpace(errOut))
	}
	return nil
}

// osdSoundEvent is the sound a level change makes. A muted sink makes none:
// the tick is how the new volume is judged, and there is nothing to hear.
func osdSoundEvent(level osd.Level) string {
	switch {
	case level.Kind == osd.Brightness:
		return sound.EventBrightness
	case level.Muted:
		return ""
	default:
		return sound.EventVolume
	}
}
