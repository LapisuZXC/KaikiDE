package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func readCalendarSettingsFile(t *testing.T, cfgDir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(cfgDir, "calendar.json")) //nolint:gosec // G304: the test's own temp file.
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(raw)
}

// The settings hub's Calendar section: one call reads, the same call with a
// field writes that field and nothing else.
func TestDaemonCalendarSettingsReadsAndPatches(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicCalendar)

	var st calendar.SettingsStatus
	mustCall(t, client, protocol.MethodCalendarSettings, nil, &st)
	if st.Source != "local" || st.ReminderLeadMin != 10 || st.Ranges["reminder_lead_min"] != (calendar.Range{Min: 0, Max: 120, Default: 10}) {
		t.Errorf("settings = %+v, want the defaults with their range", st)
	}
	mustCall(t, client, protocol.MethodCalendarSettings, map[string]any{}, &st)
	if got := readCalendarSettingsFile(t, cfgDir); got != "" {
		t.Errorf("reading the settings wrote calendar.json:\n%s", got)
	}

	mustCall(t, client, protocol.MethodCalendarSettings, map[string]any{"reminder_lead_min": 20}, &st)
	if st.ReminderLeadMin != 20 || !strings.Contains(readCalendarSettingsFile(t, cfgDir), `"reminder_lead_min": 20`) {
		t.Errorf("after the patch: status %+v, file:\n%s", st, readCalendarSettingsFile(t, cfgDir))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ev, err := sub.Next(ctx)
	var announced calendar.SettingsStatus
	if err != nil || ev.Type != "settings_changed" || json.Unmarshal(ev.Data, &announced) != nil || announced.ReminderLeadMin != 20 {
		t.Errorf("event = (%+v, %v), want calendar/settings_changed carrying the 20 minute lead", ev, err)
	}

	mustCall(t, client, protocol.MethodCalendarSettings, map[string]any{"reset": []string{"reminder_lead_min"}}, &st)
	if st.ReminderLeadMin != 10 || strings.Contains(readCalendarSettingsFile(t, cfgDir), "reminder_lead_min") {
		t.Errorf("after the reset: status %+v, file:\n%s", st, readCalendarSettingsFile(t, cfgDir))
	}

	for _, bad := range []map[string]any{
		{"reminder_lead_min": 121},
		{"reminder_lead_min": "soon"},
		{"reset": []string{"source"}},
	} {
		err := client.Call(context.Background(), protocol.MethodCalendarSettings, bad, nil)
		var rpcErr *protocol.RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
			t.Errorf("calendar.settings %v err = %v, want invalid_params", bad, err)
		}
	}
}

func TestDaemonCalendarSettingsNeverOverwritesABrokenFile(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	broken := `{"reminder_lead_min": 5, "note": `
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "calendar.json"), []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, params := range []any{nil, map[string]any{"reminder_lead_min": 5}} {
		err := client.Call(context.Background(), protocol.MethodCalendarSettings, params, nil)
		var rpcErr *protocol.RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeValidationFailed || !strings.Contains(rpcErr.Message, "calendar.json") {
			t.Errorf("calendar.settings %v err = %v, want validation_failed naming calendar.json", params, err)
		}
	}
	if got := readCalendarSettingsFile(t, cfgDir); got != broken {
		t.Errorf("the broken calendar.json was rewritten:\n%s", got)
	}
}

// A bad reminder lead is read as the default with the problem beside it, as a
// bad value in sounds.json is; a write to it is refused until it is repaired.
func TestDaemonCalendarSettingsReportsABadReminderLead(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	bad := `{"reminder_lead_min": 500, "note": "mine"}`
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "calendar.json"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	var st calendar.SettingsStatus
	if err := client.Call(context.Background(), protocol.MethodCalendarSettings, nil, &st); err != nil {
		t.Fatalf("calendar.settings: %v", err)
	}
	if st.ReminderLeadMin != 10 || !strings.Contains(st.Problem, "reminder_lead_min") {
		t.Errorf("settings = %+v, want the 10 minute default and the problem", st)
	}
	err := client.Call(context.Background(), protocol.MethodCalendarSettings, map[string]any{"reminder_lead_min": 5}, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeValidationFailed {
		t.Errorf("calendar.settings set err = %v, want validation_failed", err)
	}
	if got := readCalendarSettingsFile(t, cfgDir); got != bad {
		t.Errorf("calendar.json was rewritten:\n%s", got)
	}
}

// The hub changes one pomodoro length per step and must not stop a timer.
func TestDaemonPomodoroPresetTakesOneLengthAndKeepsTheTimer(t *testing.T) {
	client, _ := settingsDaemon(t)

	var st calendar.PomodoroState
	mustCall(t, client, protocol.MethodPomodoroToggle, nil, &st)
	mustCall(t, client, protocol.MethodPomodoroPreset, map[string]any{"break_min": 12, "keep_timer": true}, &st)
	if st.Status != "running" || st.FocusMin != 25 || st.BreakMin != 12 {
		t.Errorf("preset with keep_timer = %+v, want the timer still running with 25/12", st)
	}
	mustCall(t, client, protocol.MethodPomodoroPreset, map[string]any{"focus_min": 50, "break_min": 10}, &st)
	if st.Status != "idle" || st.FocusMin != 50 || st.BreakMin != 10 || st.RemainingSec != 3000 {
		t.Errorf("plain preset = %+v, want idle at 50/10", st)
	}
	for _, bad := range []map[string]any{{}, {"keep_timer": true}, {"focus_min": 0}} {
		err := client.Call(context.Background(), protocol.MethodPomodoroPreset, bad, nil)
		var rpcErr *protocol.RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
			t.Errorf("pomodoro.preset %v err = %v, want invalid_params", bad, err)
		}
	}
}

// Fast mode has no settings panel, so every field the Calendar section writes
// has a command; without kaikid the command writes the same file.
func TestRunCLICalendarSettingsCoversTheHubsFields(t *testing.T) {
	tmp := setupIsolatedEnv(t)
	cfgDir := filepath.Join(tmp, "config", "kaiki")
	run := func(wantCode int, args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != wantCode {
			t.Fatalf("kaiki %v code=%d, want %d (out=%q err=%q)", args, code, wantCode, stdout.String(), stderr.String())
		}
		return stdout.String() + stderr.String()
	}

	if out := run(0, "calendar", "settings"); !strings.Contains(out, "reminder lead: 10 min") || !strings.Contains(out, "source: local") {
		t.Errorf("calendar settings output:\n%s", out)
	}
	if out := run(0, "calendar", "settings", "--dry-run", "--reminder-lead=20"); !strings.Contains(out, "would set reminder_lead_min to 20") || !strings.Contains(out, "calendar.json") {
		t.Errorf("dry run output:\n%s", out)
	}
	if got := readCalendarSettingsFile(t, cfgDir); got != "" {
		t.Errorf("--dry-run wrote calendar.json:\n%s", got)
	}

	var st calendar.SettingsStatus
	if err := json.Unmarshal([]byte(run(0, "calendar", "--json", "settings", "--reminder-lead=20")), &st); err != nil || st.ReminderLeadMin != 20 {
		t.Errorf("--json settings = (%+v, %v), want a 20 minute lead", st, err)
	}
	if got := readCalendarSettingsFile(t, cfgDir); !strings.Contains(got, `"reminder_lead_min": 20`) {
		t.Errorf("calendar.json after the set:\n%s", got)
	}
	if out := run(0, "calendar", "settings", "--reminder-lead=0"); !strings.Contains(out, "reminder lead: off") {
		t.Errorf("a lead of 0 output:\n%s", out)
	}
	run(0, "calendar", "settings", "--reminder-lead=default")
	if got := readCalendarSettingsFile(t, cfgDir); strings.Contains(got, "reminder_lead_min") {
		t.Errorf("calendar.json after the reset:\n%s", got)
	}

	for _, bad := range [][]string{
		{"calendar", "settings", "--reminder-lead=121"},
		{"calendar", "settings", "--reminder-lead=soon"},
		{"calendar", "settings", "--dry-run"},
		{"calendar", "settings", "extra"},
		{"calendar", "settings", "--dry-run", "--reminder-lead=-1"},
	} {
		run(2, bad...)
	}

	if out := run(0, "pomodoro", "preset", "--keep-timer", "40", "8"); !strings.Contains(out, "preset 40/8") {
		t.Errorf("pomodoro preset --keep-timer output:\n%s", out)
	}

	// A typo in the file is said beside the default that stands in for it,
	// and the command does not write over it.
	bad := `{"reminder_lead_min": 500}`
	if err := os.WriteFile(filepath.Join(cfgDir, "calendar.json"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := run(0, "calendar", "settings"); !strings.Contains(out, "reminder lead: 10 min") || !strings.Contains(out, "problem: ") || !strings.Contains(out, "reminder_lead_min is 500") {
		t.Errorf("calendar settings output for a bad lead:\n%s", out)
	}
	run(1, "calendar", "settings", "--reminder-lead=20")
	if got := readCalendarSettingsFile(t, cfgDir); got != bad {
		t.Errorf("calendar.json was rewritten:\n%s", got)
	}
}

func TestRunCLICalendarSettingsGoesThroughKaikid(t *testing.T) {
	client, cfgDir := settingsDaemon(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"calendar", "settings", "--reminder-lead=45"}, &stdout, &stderr); code != 0 {
		t.Fatalf("calendar settings code=%d err=%q", code, stderr.String())
	}
	var st calendar.SettingsStatus
	mustCall(t, client, protocol.MethodCalendarSettings, nil, &st)
	if st.ReminderLeadMin != 45 || !strings.Contains(readCalendarSettingsFile(t, cfgDir), `"reminder_lead_min": 45`) {
		t.Errorf("status %+v, file:\n%s", st, readCalendarSettingsFile(t, cfgDir))
	}
}
