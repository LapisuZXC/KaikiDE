package app

import (
	"context"
	"fmt"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func runPomodoro(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printPomodoroUsage(stdout)
		return 0
	}
	svc := buildCalendarService(nil)
	switch args[0] {
	case "status":
		return runPomodoroSimple(ctx, protocol.MethodPomodoroStatus, "status", args[1:], asJSON, svc.PomodoroStatus, stdout, stderr)
	case "toggle":
		return runPomodoroSimple(ctx, protocol.MethodPomodoroToggle, "toggle", args[1:], asJSON, svc.PomodoroToggle, stdout, stderr)
	case "reset":
		return runPomodoroSimple(ctx, protocol.MethodPomodoroReset, "reset", args[1:], asJSON, svc.PomodoroReset, stdout, stderr)
	case "skip":
		return runPomodoroSimple(ctx, protocol.MethodPomodoroSkip, "skip", args[1:], asJSON, svc.PomodoroSkip, stdout, stderr)
	case "preset":
		return runPomodoroPreset(ctx, svc, args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki pomodoro: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runPomodoroSimple(
	ctx context.Context,
	method, subcmd string,
	args []string,
	asJSON bool,
	localFn func() (calendar.PomodoroState, error),
	stdout, stderr io.Writer,
) int {
	if !requireNoArgs(args, fmt.Sprintf("Usage: kaiki pomodoro [--json] %s", subcmd), stderr) {
		return 2
	}
	var st calendar.PomodoroState
	used, err := tryDaemonCall(ctx, method, nil, &st)
	if !used {
		st, err = localFn()
	}
	if err != nil {
		return pomodoroError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatPomodoroStatus(w, st) })
}

func runPomodoroPreset(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	// --keep-timer changes the lengths under a running timer, as the settings
	// hub does; without it a preset starts the timer over.
	keepTimer := len(args) > 0 && args[0] == "--keep-timer"
	if keepTimer {
		args = args[1:]
	}
	if len(args) != 2 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki pomodoro [--json] preset [--keep-timer] <focus-min> <break-min>")
		return 2
	}
	focusMin, okF := parsePositiveInt(args[0])
	breakMin, okB := parsePositiveInt(args[1])
	if !okF || !okB {
		_, _ = fmt.Fprintln(stderr, "kaiki pomodoro preset: focus-min and break-min must be positive integers")
		return 2
	}
	var st calendar.PomodoroState
	used, err := tryDaemonCall(ctx, protocol.MethodPomodoroPreset, pomodoroPresetParams{
		FocusMin: &focusMin, BreakMin: &breakMin, KeepTimer: keepTimer,
	}, &st)
	if !used {
		st, err = svc.PomodoroPatchPreset(calendar.PresetPatch{FocusMin: &focusMin, BreakMin: &breakMin, KeepTimer: keepTimer})
	}
	if err != nil {
		return pomodoroError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatPomodoroStatus(w, st) })
}

func formatPomodoroStatus(w io.Writer, st calendar.PomodoroState) {
	mins := st.RemainingSec / 60
	secs := st.RemainingSec % 60
	_, _ = fmt.Fprintf(
		w,
		"pomodoro: %s · %s · %02d:%02d (preset %d/%d, sessions today: %d)\n",
		st.Status, st.Phase, mins, secs, st.FocusMin, st.BreakMin, st.SessionsToday,
	)
}

func printPomodoroUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki pomodoro [--json] <status|toggle|reset|skip|preset [--keep-timer] <focus-min> <break-min>>")
}

func pomodoroError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki pomodoro: %v\n", err)
	return 1
}
