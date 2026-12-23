package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

func setupIsolatedEnv(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "run"))
	// A bus that is not there: no test may reach the desktop's session bus
	// (kaikid would try to take org.freedesktop.Notifications on it).
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(tmp, "no-bus"))
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	return tmp
}

func TestRunCLICalendarFallbackCRUDAndMonth(t *testing.T) {
	setupIsolatedEnv(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"calendar", "vaults"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "Local") {
		t.Fatalf("calendar vaults code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"calendar", "--json", "add", "--day=2026-12-11", "--time=14:00-15:00", "ML", "sync"}, &stdout, &stderr); code != 0 {
		t.Fatalf("calendar add code=%d err=%q", code, stderr.String())
	}
	var added calendar.DayItem
	if err := json.Unmarshal(stdout.Bytes(), &added); err != nil || added.Title != "ML sync" || added.Kind != "event" {
		t.Fatalf("added = (%+v, %v)", added, err)
	}

	assertCalendarDayAndMonth(t, added)
	assertCalendarRefusesAStaleLine(t, added)
	assertCalendarToggleAndDelete(t, added.LineIdx)
}

func assertCalendarRefusesAStaleLine(t *testing.T, added calendar.DayItem) {
	t.Helper()
	idx := strconv.Itoa(added.LineIdx)
	for _, sub := range []string{"toggle", "delete"} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), []string{"calendar", sub, "--line=- [ ] other", "2026-12-11", idx}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "the note changed since it was shown") {
			t.Errorf("calendar %s of a stale line: code=%d err=%q", sub, code, stderr.String())
		}
		if code := app.RunCLI(context.Background(), []string{"calendar", sub, "--line=", "2026-12-11", idx}, &stdout, &stderr); code != 2 {
			t.Errorf("calendar %s with an empty --line: code=%d, want 2", sub, code)
		}
	}
	var stdout, stderr bytes.Buffer
	for _, line := range []string{"- [ ] 14:00-15:00 ML sync", "- [x] 14:00-15:00 ML sync"} {
		if code := app.RunCLI(context.Background(), []string{"calendar", "toggle", "--line=" + line, "2026-12-11", idx}, &stdout, &stderr); code != 0 {
			t.Errorf("calendar toggle --line=%q: code=%d err=%q", line, code, stderr.String())
		}
	}
}

func assertCalendarDayAndMonth(t *testing.T, added calendar.DayItem) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"calendar", "day", "2026-12-11"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), added.Title) {
		t.Fatalf("calendar day code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"calendar", "month", "2026-12"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "events=1") {
		t.Fatalf("calendar month code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
}

func assertCalendarToggleAndDelete(t *testing.T, lineIdx int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	idxStr := "2"
	if lineIdx != 2 {
		b, _ := json.Marshal(lineIdx)
		idxStr = string(b)
	}
	if code := app.RunCLI(context.Background(), []string{"calendar", "--json", "toggle", "2026-12-11", idxStr}, &stdout, &stderr); code != 0 {
		t.Fatalf("calendar toggle code=%d err=%q", code, stderr.String())
	}
	var toggled calendar.DayItem
	if err := json.Unmarshal(stdout.Bytes(), &toggled); err != nil || !toggled.Done {
		t.Fatalf("toggled = (%+v, %v), want Done=true", toggled, err)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"calendar", "delete", "2026-12-11", idxStr}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "deleted") {
		t.Fatalf("calendar delete code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunCLIPomodoroFallbackLifecycle(t *testing.T) {
	setupIsolatedEnv(t)

	st := mustRunPomodoroJSON(t, "toggle")
	if st.Status != "running" {
		t.Fatalf("toggle state = %+v, want running", st)
	}
	st = mustRunPomodoroJSON(t, "preset", "50", "10")
	if st.FocusMin != 50 || st.BreakMin != 10 {
		t.Fatalf("preset state = %+v, want 50/10", st)
	}
	assertPomodoroTextContains(t, "skip", "break")
	assertPomodoroTextContains(t, "reset", "idle")
}

func mustRunPomodoroJSON(t *testing.T, subArgs ...string) calendar.PomodoroState {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"pomodoro", "--json"}, subArgs...)
	if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("pomodoro %v code=%d err=%q", subArgs, code, stderr.String())
	}
	var st calendar.PomodoroState
	if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
		t.Fatalf("decode pomodoro %v: %v", subArgs, err)
	}
	return st
}

func assertPomodoroTextContains(t *testing.T, subcmd, want string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"pomodoro", subcmd}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), want) {
		t.Fatalf("pomodoro %s code=%d out=%q err=%q, want %q", subcmd, code, stdout.String(), stderr.String(), want)
	}
}

func TestRunCLICalendarPomodoroWaybarRejectsBadArgs(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"calendar", "bogus"},
		{"calendar", "vaults", "extra"},
		{"calendar", "set-vault"},
		{"calendar", "day", "a", "b"},
		{"calendar", "month", "not-a-month"},
		{"calendar", "add", "--bad=1", "Task"},
		{"calendar", "add"},
		{"calendar", "toggle", "2026-12-11", "-1"},
		{"calendar", "delete", "2026-12-11"},
		{"pomodoro", "bogus"},
		{"pomodoro", "status", "extra"},
		{"pomodoro", "preset", "0", "5"},
		{"pomodoro", "preset", "25"},
		{"waybar", "unknown"},
		{"waybar", "pomodoro", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}

	var out, errBuf bytes.Buffer
	if code := app.RunDaemon(context.Background(), []string{"--bogus"}, &out, &errBuf, app.Hardware{}); code != 2 {
		t.Errorf("RunDaemon(--bogus) code = %d, want 2", code)
	}
}

func TestWaybarOfflineEmitsLocalFallback(t *testing.T) {
	setupIsolatedEnv(t)

	for _, tc := range []struct {
		module   string
		wantSub  string
		wantName string
	}{
		{module: "pomodoro", wantSub: "Pomodoro idle (25/5 min", wantName: "pomodoro fallback"},
		{module: "theme", wantSub: "kage", wantName: "theme fallback"},
	} {
		lines, cancelWB, wbDone := startTestWaybar(t, tc.module)
		got := nextWaybarPayload(t, lines)
		if !strings.Contains(got.Text+got.Tooltip, tc.wantSub) {
			t.Errorf("%s payload = %+v, want substring %q", tc.wantName, got, tc.wantSub)
		}
		cancelWB()
		if code := <-wbDone; code != 0 {
			t.Errorf("%s exit code = %d, want 0", tc.wantName, code)
		}
	}
}
