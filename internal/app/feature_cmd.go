package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

const featureUsage = `Usage: kaiki feature [--json] list
       kaiki feature [--json] on|off [--dry-run] <part>

Switches a built-in part of KaikiDE. A part that is off is out of the way, and
its data and settings stay. The choice is kept in ~/.config/kaiki/features.json.`

// exitPartOff is the exit code of a command whose part is switched off, so a
// script can tell that from a failure.
const exitPartOff = 3

// partOffError says which part is off and how to have it back.
func partOffError(part feature.Part) error {
	return fmt.Errorf("%s is %w (kaiki feature on %s)", part.Title, feature.ErrOff, part.ID)
}

// partOff reports whether the user switched the part off. A file that cannot
// be read stops no command: it warns, and the last choice counts.
func partOff(part feature.Part, stderr io.Writer) bool {
	off, err := featureStore().InForce()
	isOff := slices.Contains(off, part.ID)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki: %v; taking %s as %s\n", err, part.Title, onOff(!isOff))
	}
	return isOff
}

// refusePartOff prints why a command of an off part does nothing.
func refusePartOff(what string, part feature.Part, stderr io.Writer) {
	_, _ = fmt.Fprintf(stderr, "kaiki %s: %v\n", what, partOffError(part))
}

func runFeature(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, featureUsage)
		return 0
	}
	switch args[0] {
	case "list":
		return runFeatureList(args[1:], asJSON, stdout, stderr)
	case "on", "off":
		return runFeatureSwitch(ctx, args[0] == "on", args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki feature: unknown subcommand %q\n%s\n", args[0], featureUsage)
		return 2
	}
}

func runFeatureList(args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki feature [--json] list", stderr) {
		return 2
	}
	res, err := storedFeatures()
	if err != nil {
		return featureError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatFeatures(w, res) })
}

func runFeatureSwitch(ctx context.Context, on bool, args []string, asJSON bool, stdout, stderr io.Writer) int {
	dryRun, args := peelDryRun(args)
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, featureUsage)
		return 2
	}
	part, ok := feature.ByID(feature.ID(args[0]))
	if !ok {
		_, _ = fmt.Fprintf(stderr, "kaiki feature: %v: %q; kaiki feature list names them\n", feature.ErrUnknown, args[0])
		return 2
	}
	res, err := storedFeatures()
	if err != nil {
		return featureError(stderr, err)
	}
	i := slices.IndexFunc(res.Features, func(f featureView) bool { return f.ID == part.ID })
	was := res.Features[i].Enabled
	res.Features[i].Enabled = on
	if !dryRun {
		if err := switchFeature(ctx, part, on, &res, stderr); err != nil {
			return featureError(stderr, err)
		}
		for _, f := range res.Features {
			if f.ID == part.ID && f.Problem != "" {
				_, _ = fmt.Fprintf(stderr, "kaiki feature: %s\n", f.Problem)
			}
		}
	}
	away := ""
	if i := slices.IndexFunc(res.Features, func(f featureView) bool { return f.ID == part.ID }); i >= 0 {
		away = res.Features[i].Away
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatFeatureSwitch(w, part, away, was, on, dryRun) })
}

// switchFeature asks kaikid, which applies the choice before it answers.
// Without kaikid, or with one from before the update, the file is written
// here and read when kaikid starts.
func switchFeature(ctx context.Context, part feature.Part, on bool, res *featuresReply, stderr io.Writer) error {
	used, err := tryDaemonCall(ctx, protocol.MethodFeaturesSet, featureSetParams{ID: part.ID, Enabled: &on}, res)
	var rpcErr *protocol.RPCError
	old := errors.As(err, &rpcErr) && rpcErr.Code == protocol.CodeMethodNotFound
	if used && !old {
		return err
	}
	if _, err := featureStore().Set(part.ID, on); err != nil {
		return err
	}
	if err := settleWithoutKaikid(ctx, part.ID, on); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki feature: %v\n", err)
	}
	if err := syncFeatureBinds(ctx); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki feature: keybinds: %v\n", err)
	}
	if old {
		_, _ = fmt.Fprintln(stderr, "kaiki feature: the running kaikid is older; restart it to apply this: systemctl --user restart kaikid")
	}
	return nil
}

// settleWithoutKaikid does what cannot wait for kaikid to start: a timer would
// have less time left by then, and the clipboard would be recorded meanwhile.
func settleWithoutKaikid(ctx context.Context, id feature.ID, on bool) error {
	switch {
	case id == feature.Clipboard && on:
		return startClipRecorders(ctx)
	case id == feature.Clipboard:
		return stopClipRecorders()
	case id == feature.AppsHub:
		signalWaybar(waybarAppsSignal)
	case id == feature.Notifications:
		signalWaybar(waybarNotifySignal)
	case id == feature.Calendar && !on:
		if _, err := buildCalendarService(nil).PomodoroPause(); err != nil {
			return fmt.Errorf("pause the timer: %w", err)
		}
	}
	return nil
}

// storedFeatures reads the choices from the file.
func storedFeatures() (featuresReply, error) {
	off, err := featureStore().Disabled()
	if err != nil {
		return featuresReply{}, err
	}
	res := featuresReply{Features: []featureView{}}
	for _, part := range feature.All() {
		res.Features = append(res.Features, viewFeature(part, !slices.Contains(off, part.ID)))
	}
	return res, nil
}

func formatFeatures(w io.Writer, res featuresReply) {
	for _, f := range res.Features {
		_, _ = fmt.Fprintf(w, "%-13s  %-3s  %s: %s\n", f.ID, onOff(f.Enabled), f.Title, f.Summary)
	}
}

func formatFeatureSwitch(w io.Writer, part feature.Part, away string, was, on, dryRun bool) {
	if was == on {
		_, _ = fmt.Fprintf(w, "%s is already %s\n", part.Title, onOff(on))
		if away != "" {
			_, _ = fmt.Fprintln(w, away)
		}
		return
	}
	verb := "switched"
	if dryRun {
		verb = "would switch"
	}
	_, _ = fmt.Fprintf(w, "%s %s: %s\n", verb, onOff(on), part.Title)
	if !on {
		_, _ = fmt.Fprintf(w, "  goes:  %s\n  stays: %s\n", part.Off, part.Stays)
		for _, left := range barCallsTo(part) {
			_, _ = fmt.Fprintf(w, "  does nothing then: %s\n", left)
		}
	}
	if away != "" {
		_, _ = fmt.Fprintf(w, "  now:   %s\n", away)
	}
	if dryRun {
		_, _ = fmt.Fprintf(w, "  in %s\n", featureStore().Path)
	}
}

func featureError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki feature: %v\n", err)
	return 1
}
