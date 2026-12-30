package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"syscall"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// pomodoro and theme stream updates from kaikid, lang streams on its own; battery,
// notify and apps print one line per run.
const waybarUsage = "Usage: kaiki waybar <pomodoro|theme|lang|battery|notify|apps>"

const (
	waybarInitialBackoff = 500 * time.Millisecond
	waybarMaxBackoff     = 5 * time.Second
	waybarCallTimeout    = 2 * time.Second
)

func runWaybar(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, waybarUsage)
		return 0
	}
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, waybarUsage)
		return 2
	}
	switch args[0] {
	case "battery":
		return runWaybarBattery(stdout, stderr)
	case "notify":
		return runWaybarNotify(ctx, stdout, stderr)
	case "apps":
		return runWaybarApps(stdout, stderr)
	case "lang":
		return runWaybarLang(ctx, stdout, stderr)
	case "pomodoro", "theme":
		return streamWaybar(ctx, args[0], stdout, stderr)
	default:
		_, _ = fmt.Fprintln(stderr, waybarUsage)
		return 2
	}
}

// waybarAppsSignal is the "signal" of custom/apps in the Waybar config: the
// button comes and goes when the apps hub is switched.
const waybarAppsSignal = 12

// runWaybarApps prints the button of the apps hub, or an empty line that hides
// it while the hub is off. It needs no kaikid: only the choice counts.
func runWaybarApps(stdout, stderr io.Writer) int {
	payload := protocol.WaybarPayload{Text: "󰀻", Tooltip: "Apps: background apps and open windows (SUPER + Tab)"}
	if part, ok := feature.ByBarCell("apps"); ok && partOff(part, stderr) {
		payload = offWaybarPayload()
	}
	if err := writeWaybarLine(stdout, payload); err != nil {
		return 1
	}
	return 0
}

func streamWaybar(ctx context.Context, module string, stdout, stderr io.Writer) int {
	backoff := waybarInitialBackoff
	emittedFallback := false

	for {
		if ctx.Err() != nil {
			return 0
		}
		connected, err := runWaybarSession(ctx, module, stdout)
		if isWaybarStopErr(ctx, err) {
			return 0
		}
		if connected {
			backoff = waybarInitialBackoff
			emittedFallback = false
		} else if !emittedFallback {
			emittedFallback = true
			if isWaybarStopErr(ctx, emitLocalWaybarFallback(module, stdout, stderr)) {
				return 0
			}
		}
		logWaybarReconnect(stderr, module, err, backoff)
		if !sleepWithContext(ctx, backoff) {
			return 0
		}
		backoff = nextBackoff(backoff)
	}
}

func logWaybarReconnect(stderr io.Writer, module string, err error, backoff time.Duration) {
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki waybar %s: %v (reconnecting in %s)\n", module, err, backoff)
	}
}

func runWaybarSession(ctx context.Context, module string, stdout io.Writer) (bool, error) {
	sockPath, err := daemonSocketPath()
	if err != nil {
		return false, err
	}
	dialCtx, cancelDial := context.WithTimeout(ctx, daemonDialTimeout)
	client, err := ipc.Dial(dialCtx, sockPath)
	cancelDial()
	if err != nil {
		return false, err
	}
	defer func() { _ = client.Close() }()

	topic := protocol.TopicPomodoro
	if module == "theme" {
		topic = protocol.TopicTheme
	}
	subCtx, cancelSub := context.WithTimeout(ctx, waybarCallTimeout)
	sub, err := client.Subscribe(subCtx, []protocol.Topic{topic})
	cancelSub()
	if err != nil {
		return false, err
	}
	if err := emitInitialWaybarState(ctx, client, module, stdout); err != nil {
		return false, err
	}
	return true, pumpWaybarEvents(ctx, sub, topic, stdout)
}

func pumpWaybarEvents(ctx context.Context, sub *ipc.Subscription, topic protocol.Topic, stdout io.Writer) error {
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			return err
		}
		if ev.Topic != topic || len(ev.Data) == 0 {
			continue
		}
		var payload protocol.WaybarPayload
		if json.Unmarshal(ev.Data, &payload) != nil || (payload.Text == "" && payload.Class == "") {
			continue
		}
		if err := writeWaybarLine(stdout, payload); err != nil {
			return err
		}
	}
}

func emitInitialWaybarState(ctx context.Context, client *ipc.Client, module string, stdout io.Writer) error {
	callCtx, cancel := context.WithTimeout(ctx, waybarCallTimeout)
	defer cancel()

	if module == "theme" {
		var cur theme.ResolvedTheme
		if err := client.Call(callCtx, protocol.MethodThemeCurrent, nil, &cur); err != nil {
			return err
		}
		return writeWaybarLine(stdout, themeWaybarPayload(cur))
	}
	var st calendar.PomodoroState
	err := client.Call(callCtx, protocol.MethodPomodoroStatus, nil, &st)
	var rpcErr *protocol.RPCError
	if errors.As(err, &rpcErr) && rpcErr.Code == protocol.CodeUnavailable {
		// Switched off. The cell stays connected: kaikid says when it is back.
		return writeWaybarLine(stdout, offWaybarPayload())
	}
	if err != nil {
		return err
	}
	return writeWaybarLine(stdout, pomodoroWaybarPayload(st))
}

func emitLocalWaybarFallback(module string, stdout, stderr io.Writer) error {
	if module == "theme" {
		svc := buildThemeService()
		if id, err := svc.CurrentID(); err == nil {
			if cur, err := svc.Load(id); err == nil {
				return writeWaybarLine(stdout, themeWaybarPayload(cur))
			}
		}
		return writeWaybarLine(stdout, protocol.WaybarPayload{Text: "kaiki", Class: "offline"})
	}
	if part, ok := feature.ByBarCell(module); ok && partOff(part, stderr) {
		return writeWaybarLine(stdout, offWaybarPayload())
	}
	svc := buildCalendarService(nil)
	if st, err := svc.PomodoroStatus(); err == nil {
		return writeWaybarLine(stdout, pomodoroWaybarPayload(st))
	}
	return writeWaybarLine(stdout, protocol.WaybarPayload{Text: "󱎫 --:--", Class: "offline"})
}

// offWaybarPayload hides a cell: Waybar draws nothing for an empty text.
func offWaybarPayload() protocol.WaybarPayload {
	return protocol.WaybarPayload{Class: "off"}
}

func writeWaybarLine(w io.Writer, payload protocol.WaybarPayload) error {
	return writeJSONLine(w, payload)
}

func writeJSONLine(w io.Writer, v any) error {
	line, err := protocol.EncodeLine(v)
	if err != nil {
		return err
	}
	_, err = w.Write(line)
	return err
}

func nextBackoff(cur time.Duration) time.Duration {
	next := cur * 2
	if next > waybarMaxBackoff {
		return waybarMaxBackoff
	}
	return next
}

func isWaybarStopErr(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, syscall.EPIPE)
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
