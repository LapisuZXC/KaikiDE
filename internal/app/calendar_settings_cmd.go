package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

const calendarSettingsUsage = "Usage: kaiki calendar [--json] settings [--dry-run] [--reminder-lead=<0-120|default>]"

// rpcCalendarSettings is the settings hub's Calendar section: without a field
// it reads calendar.json, with one it writes that field. The vault and the
// pomodoro lengths keep their own calls.
func (d *daemonRuntime) rpcCalendarSettings(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p calendar.SettingsPatch
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if p.ReminderLeadMin == nil && len(p.Reset) == 0 {
		st, err := d.calSvc.Settings()
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return st, nil
	}
	st, err := d.calSvc.PatchSettings(p)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.publishEvent(protocol.TopicCalendar, "settings_changed", st)
	return st, nil
}

// runCalendarSettings shows calendar.json's settings, or changes the reminder
// lead: the command behind the settings hub's Calendar section.
func runCalendarSettings(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	patch, dryRun, ok := parseCalendarSettingsArgs(args)
	changes := patch.ReminderLeadMin != nil || len(patch.Reset) > 0
	if !ok || (dryRun && !changes) {
		_, _ = fmt.Fprintln(stderr, calendarSettingsUsage)
		return 2
	}
	if changes {
		// A bad value is refused before kaikid is asked, so the answer is the
		// same with and without it.
		if err := patch.Check(); err != nil {
			return calendarSettingsError(stderr, err)
		}
	}
	if dryRun {
		_, _ = fmt.Fprintf(stdout, "would set reminder_lead_min to %s in %s\n", describeReminderLead(patch), filepath.Join(kaikiConfigRoot(), "kaiki", "calendar.json"))
		return 0
	}
	st, err := callCalendarSettings(ctx, svc, patch, changes)
	if err != nil {
		return calendarSettingsError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatCalendarSettings(w, st) })
}

// callCalendarSettings reads the settings, or writes the patch, through
// kaikid when it runs and on the files when it does not.
func callCalendarSettings(ctx context.Context, svc *calendar.Service, patch calendar.SettingsPatch, changes bool) (calendar.SettingsStatus, error) {
	var st calendar.SettingsStatus
	var params any
	if changes {
		params = patch
	}
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarSettings, params, &st)
	switch {
	case used:
		return st, err
	case changes:
		return svc.PatchSettings(patch)
	default:
		return svc.Settings()
	}
}

func calendarSettingsError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki calendar: %v\n", err)
	if errors.Is(err, calendar.ErrInvalidSetting) {
		return 2
	}
	return 1
}

func describeReminderLead(patch calendar.SettingsPatch) string {
	if patch.ReminderLeadMin == nil {
		return "its default"
	}
	return strconv.Itoa(*patch.ReminderLeadMin)
}

func parseCalendarSettingsArgs(args []string) (patch calendar.SettingsPatch, dryRun, ok bool) {
	for _, arg := range args {
		value, isLead := strings.CutPrefix(arg, "--reminder-lead=")
		switch {
		case arg == "--dry-run":
			dryRun = true
		case isLead && value == "default":
			patch.Reset = []string{"reminder_lead_min"}
		case isLead:
			lead, err := strconv.Atoi(value)
			if err != nil {
				return patch, dryRun, false
			}
			patch.ReminderLeadMin = &lead
		default:
			return patch, dryRun, false
		}
	}
	return patch, dryRun, true
}

func formatCalendarSettings(w io.Writer, st calendar.SettingsStatus) {
	lead := "off (only at the start)"
	if st.ReminderLeadMin > 0 {
		lead = strconv.Itoa(st.ReminderLeadMin) + " min before an event"
	}
	_, _ = fmt.Fprintf(w, "source: %s\nreminder lead: %s\n", st.Source, lead)
	if st.Problem != "" {
		_, _ = fmt.Fprintf(w, "problem: %s\n", st.Problem)
	}
}
