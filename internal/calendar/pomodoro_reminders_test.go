package calendar_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

var errNotifyFailed = errors.New("swaync offline")

type fakeNotifier struct {
	calls [][3]string
	err   error
}

func (n *fakeNotifier) Notify(_ context.Context, summary, body, urgency string) error {
	if n.err != nil {
		return n.err
	}
	n.calls = append(n.calls, [3]string{summary, body, urgency})
	return nil
}

func TestPomodoroFullLifecycleAndDayRollover(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	svc := calendar.New(calendar.Deps{
		HomeDir: t.TempDir(),
		Now:     func() time.Time { return now },
	})

	runFocusPauseResume(t, svc, &now)
	assertTickPhase(t, svc, "break", 1)

	if _, err := svc.PomodoroToggle(); err != nil {
		t.Fatalf("start break: %v", err)
	}
	now = now.Add(5 * time.Minute)
	assertTickPhase(t, svc, "focus", 1)

	now = now.Add(24 * time.Hour)
	nextDay, err := svc.PomodoroStatus()
	if err != nil || nextDay.SessionsToday != 0 || nextDay.Day != "2026-12-12" {
		t.Errorf("next day status = (%+v, %v), want sessions_today=0", nextDay, err)
	}
}

func assertTickPhase(t *testing.T, svc *calendar.Service, wantPhase string, wantSessions int) {
	t.Helper()
	st, tr, err := svc.PomodoroTick()
	if err != nil || tr == nil {
		t.Fatalf("Tick = (%+v, %+v, %v), want transition", st, tr, err)
	}
	if st.Phase != wantPhase || st.Status != "idle" || st.SessionsToday != wantSessions {
		t.Errorf("after tick: st=%+v want phase=%s sessions=%d", st, wantPhase, wantSessions)
	}
}

func runFocusPauseResume(t *testing.T, svc *calendar.Service, now *time.Time) {
	t.Helper()
	st, err := svc.PomodoroToggle()
	if err != nil || st.Status != "running" || st.RemainingSec != 1500 {
		t.Fatalf("start toggle = (%+v, %v)", st, err)
	}
	*now = now.Add(10 * time.Minute)
	st, err = svc.PomodoroToggle()
	if err != nil || st.Status != "paused" || st.RemainingSec != 900 {
		t.Fatalf("pause toggle = (%+v, %v)", st, err)
	}
	if wb := calendar.FormatPomodoroWaybar(st); wb.Class != "paused" || !strings.Contains(wb.Text, "15:00") {
		t.Errorf("paused WaybarView = %+v", wb)
	}
	if _, err := svc.PomodoroToggle(); err != nil {
		t.Fatalf("resume toggle: %v", err)
	}
	*now = now.Add(15 * time.Minute)
}

func TestPomodoroPresetSkipReset(t *testing.T) {
	t.Parallel()

	svc := calendar.New(calendar.Deps{
		HomeDir: t.TempDir(),
		Now:     func() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) },
	})
	if _, err := svc.PomodoroSetPreset(0, 5); !errors.Is(err, calendar.ErrInvalidPreset) {
		t.Errorf("bad preset err = %v, want ErrInvalidPreset", err)
	}
	st, err := svc.PomodoroSetPreset(50, 10)
	if err != nil || st.RemainingSec != 3000 {
		t.Fatalf("SetPreset(50,10) = (%+v, %v)", st, err)
	}
	skipped, err := svc.PomodoroSkip()
	if err != nil || skipped.Phase != "break" {
		t.Fatalf("Skip = (%+v, %v)", skipped, err)
	}
	reset, err := svc.PomodoroReset()
	if err != nil || reset.Phase != "focus" || calendar.FormatPomodoroWaybar(reset).Class != "idle" {
		t.Fatalf("Reset = (%+v, %v)", reset, err)
	}
}

func TestPomodoroRejectsNullState(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := calendar.New(calendar.Deps{HomeDir: home})
	pomoFile := filepath.Join(home, ".local", "state", "kaiki", "pomodoro.json")
	if err := os.MkdirAll(filepath.Dir(pomoFile), 0o750); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}
	if err := os.WriteFile(pomoFile, []byte("null\n"), 0o600); err != nil {
		t.Fatalf("write null pomodoro.json: %v", err)
	}
	if _, err := svc.PomodoroStatus(); !errors.Is(err, calendar.ErrInvalidState) {
		t.Errorf("null pomodoro.json err = %v, want ErrInvalidState", err)
	}
}

func TestRemindersDedupRetryAndUrgencyWindows(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 13, 50, 0, 0, time.UTC)
	notifier := &fakeNotifier{}
	svc := calendar.New(calendar.Deps{
		HomeDir:  t.TempDir(),
		Notifier: notifier,
		Now:      func() time.Time { return now },
	})
	if _, err := svc.AddItem("2026-12-11", "ML sync", "14:00-14:30"); err != nil {
		t.Fatalf("AddItem: %v", err)
	}

	assertReminderFired(t, svc, "pre", "normal")
	assertNoReminders(t, svc, notifier, 1)

	now = time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	notifier.err = errNotifyFailed
	assertNoReminders(t, svc, notifier, 1)

	notifier.err = nil
	assertReminderFired(t, svc, "now", "critical")
}

func assertReminderFired(t *testing.T, svc *calendar.Service, wantStage, wantUrgency string) {
	t.Helper()
	fired, err := svc.CheckReminders(context.Background())
	if err != nil || len(fired) != 1 || fired[0].Stage != wantStage || fired[0].Urgency != wantUrgency {
		t.Fatalf("CheckReminders = (%+v, %v), want stage=%s urgency=%s", fired, err, wantStage, wantUrgency)
	}
}

func assertNoReminders(t *testing.T, svc *calendar.Service, notifier *fakeNotifier, wantCalls int) {
	t.Helper()
	fired, err := svc.CheckReminders(context.Background())
	if err != nil || len(fired) != 0 || len(notifier.calls) != wantCalls {
		t.Fatalf("CheckReminders = (%+v, %v), calls=%d want %d", fired, err, len(notifier.calls), wantCalls)
	}
}

func TestPomodoroPauseOnlyStopsARunningTimer(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	svc := calendar.New(calendar.Deps{HomeDir: t.TempDir(), StateDir: t.TempDir(), Now: func() time.Time { return now }})
	if st, err := svc.PomodoroPause(); err != nil || st.Status != calendar.PomoStatusIdle {
		t.Fatalf("pause of an idle timer = %+v, %v", st, err)
	}
	if _, err := svc.PomodoroToggle(); err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Minute)
	for range 2 {
		st, err := svc.PomodoroPause()
		if err != nil || st.Status != calendar.PomoStatusPaused || st.RemainingSec != 20*60 {
			t.Fatalf("pause = %+v, %v", st, err)
		}
		now = now.Add(time.Hour)
	}
}
