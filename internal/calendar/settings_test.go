package calendar_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

func intPtr(v int) *int { return &v }

// The status carries what a settings surface needs to draw a control without
// knowing the domain: the value in effect, and each number's range and default.
func TestSettingsWithoutAFileAreTheDefaultsWithTheirRanges(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	st, err := calendar.New(calendar.Deps{HomeDir: home}).Settings()
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if st.Source != "local" || st.ReminderLeadMin != 10 {
		t.Errorf("settings = %+v, want local and a 10 minute lead", st)
	}
	want := map[string]calendar.Range{
		"reminder_lead_min": {Min: 0, Max: 120, Default: 10},
		"focus_min":         {Min: 1, Max: 180, Default: 25},
		"break_min":         {Min: 1, Max: 180, Default: 5},
	}
	for key, r := range want {
		if st.Ranges[key] != r {
			t.Errorf("ranges[%s] = %+v, want %+v", key, st.Ranges[key], r)
		}
	}
	if _, err := os.Stat(settingsPath(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("reading the settings created %s (err=%v)", settingsPath(home), err)
	}
}

func TestPatchSettingsWritesOnlyTheReminderLead(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	seedFile(t, settingsPath(home), `{"source": "local", "future_key": [1, 2]}`+"\n")
	svc := calendar.New(calendar.Deps{HomeDir: home})

	st, err := svc.PatchSettings(calendar.SettingsPatch{ReminderLeadMin: intPtr(30)})
	if err != nil || st.ReminderLeadMin != 30 {
		t.Fatalf("PatchSettings = (%+v, %v), want a 30 minute lead", st, err)
	}
	got := mustReadFile(t, settingsPath(home))
	for _, want := range []string{`"reminder_lead_min": 30`, `"source": "local"`, `"future_key"`} {
		if !strings.Contains(got, want) {
			t.Errorf("calendar.json lacks %s:\n%s", want, got)
		}
	}

	// Reset drops the key, so a later change of the default reaches this user.
	st, err = svc.PatchSettings(calendar.SettingsPatch{Reset: []string{"reminder_lead_min"}})
	if err != nil || st.ReminderLeadMin != 10 {
		t.Fatalf("reset = (%+v, %v), want the default lead", st, err)
	}
	got = mustReadFile(t, settingsPath(home))
	if strings.Contains(got, "reminder_lead_min") || !strings.Contains(got, "future_key") {
		t.Errorf("after the reset calendar.json is:\n%s", got)
	}
}

func TestPatchSettingsThatChangesNothingWritesNothing(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := calendar.New(calendar.Deps{HomeDir: home})
	for _, p := range []calendar.SettingsPatch{
		{ReminderLeadMin: intPtr(10)},
		{Reset: []string{"reminder_lead_min"}},
	} {
		if _, err := svc.PatchSettings(p); err != nil {
			t.Fatalf("PatchSettings(%+v): %v", p, err)
		}
	}
	if _, err := os.Stat(settingsPath(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a patch to the value in effect created %s (err=%v)", settingsPath(home), err)
	}
}

func TestPatchSettingsRefusesBadValues(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := calendar.New(calendar.Deps{HomeDir: home})
	for name, p := range map[string]calendar.SettingsPatch{
		"empty":         {},
		"negative":      {ReminderLeadMin: intPtr(-1)},
		"too long":      {ReminderLeadMin: intPtr(121)},
		"unknown reset": {Reset: []string{"source"}},
		"set and reset": {ReminderLeadMin: intPtr(5), Reset: []string{"reminder_lead_min"}},
	} {
		if _, err := svc.PatchSettings(p); !errors.Is(err, calendar.ErrInvalidSetting) {
			t.Errorf("%s: err = %v, want ErrInvalidSetting", name, err)
		}
	}
	if _, err := os.Stat(settingsPath(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused patch created %s (err=%v)", settingsPath(home), err)
	}
}

// A bad reminder lead is a typo in one setting: it is reported, the default
// applies, and the notes and the other settings go on working. The file is
// the user's to repair, so no write replaces the value.
func TestBadReminderLeadIsReportedAndTheDefaultApplies(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"not a number": `{"reminder_lead_min": "soon"}`,
		"out of range": `{"reminder_lead_min": 500}`,
	} {
		home := t.TempDir()
		seedFile(t, settingsPath(home), content)
		svc := calendar.New(calendar.Deps{HomeDir: home})
		st, err := svc.Settings()
		if err != nil || st.ReminderLeadMin != 10 || !strings.Contains(st.Problem, "reminder_lead_min") || !strings.Contains(st.Problem, "calendar.json") {
			t.Errorf("%s: Settings = (%+v, %v), want the 10 minute default and a problem naming the key and the file", name, st, err)
		}
		for what, patch := range map[string]calendar.SettingsPatch{
			"set":   {ReminderLeadMin: intPtr(5)},
			"reset": {Reset: []string{"reminder_lead_min"}},
		} {
			if _, err := svc.PatchSettings(patch); !errors.Is(err, calendar.ErrInvalidState) {
				t.Errorf("%s: PatchSettings %s err = %v, want ErrInvalidState", name, what, err)
			}
		}
		if got := mustReadFile(t, settingsPath(home)); got != content {
			t.Errorf("%s: the file was rewritten: %q", name, got)
		}
	}
}

func TestSettingsWithoutAProblemReportNone(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	seedFile(t, settingsPath(home), `{"reminder_lead_min": 15}`)
	st, err := calendar.New(calendar.Deps{HomeDir: home}).Settings()
	if err != nil || st.ReminderLeadMin != 15 || st.Problem != "" {
		t.Errorf("Settings = (%+v, %v), want a 15 minute lead and no problem", st, err)
	}
}

// Only the key a write changes has to be sound: a bad reminder lead does not
// keep the vault from being picked, and the pick leaves the bad value alone.
func TestBadReminderLeadDoesNotBlockPickingAVault(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	seedFile(t, settingsPath(home), `{"reminder_lead_min": 500}`)
	svc := calendar.New(calendar.Deps{HomeDir: home})
	if _, err := svc.SetActiveVault("alpha-vault"); err != nil {
		t.Fatalf("SetActiveVault: %v", err)
	}
	got := mustReadFile(t, settingsPath(home))
	for _, want := range []string{`"reminder_lead_min": 500`, `"source": "obsidian"`} {
		if !strings.Contains(got, want) {
			t.Errorf("calendar.json lacks %s:\n%s", want, got)
		}
	}
}

// A file that is not JSON says nothing about where the notes live, so nothing
// is read or written until it is repaired.
func TestUnreadableSettingsFileIsAnErrorAndLeftAlone(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	content := `{"reminder_lead_min": `
	seedFile(t, settingsPath(home), content)
	svc := calendar.New(calendar.Deps{HomeDir: home})
	if _, err := svc.Settings(); !errors.Is(err, calendar.ErrInvalidState) {
		t.Errorf("Settings err = %v, want ErrInvalidState", err)
	}
	if _, err := svc.PatchSettings(calendar.SettingsPatch{ReminderLeadMin: intPtr(5)}); !errors.Is(err, calendar.ErrInvalidState) {
		t.Errorf("PatchSettings err = %v, want ErrInvalidState", err)
	}
	if _, err := svc.CheckReminders(context.Background()); !errors.Is(err, calendar.ErrInvalidState) {
		t.Errorf("CheckReminders err = %v, want ErrInvalidState", err)
	}
	if got := mustReadFile(t, settingsPath(home)); got != content {
		t.Errorf("the broken file was rewritten: %q", got)
	}
}

func TestReminderLeadMovesTheEarlyReminder(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 13, 30, 0, 0, time.UTC)
	notifier := &fakeNotifier{}
	home := t.TempDir()
	seedFile(t, settingsPath(home), `{"reminder_lead_min": 30}`)
	svc := calendar.New(calendar.Deps{HomeDir: home, Notifier: notifier, Now: func() time.Time { return now }})
	if _, err := svc.AddItem("2026-12-11", "ML sync", "14:00"); err != nil {
		t.Fatalf("AddItem: %v", err)
	}

	assertReminderFired(t, svc, "pre", "normal")
	if got := notifier.calls[0][0]; !strings.Contains(got, "Upcoming in 30 min") {
		t.Errorf("notification = %q, want the 30 minute lead in it", got)
	}
	// Ten minutes ahead is no longer a reminder of its own.
	now = time.Date(2026, 12, 11, 13, 50, 0, 0, time.UTC)
	assertNoReminders(t, svc, notifier, 1)
	now = time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	assertReminderFired(t, svc, "now", "critical")
}

func TestReminderLeadZeroLeavesOnlyTheStartReminder(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 13, 50, 0, 0, time.UTC)
	notifier := &fakeNotifier{}
	home := t.TempDir()
	svc := calendar.New(calendar.Deps{HomeDir: home, Notifier: notifier, Now: func() time.Time { return now }})
	if _, err := svc.PatchSettings(calendar.SettingsPatch{ReminderLeadMin: intPtr(0)}); err != nil {
		t.Fatalf("PatchSettings: %v", err)
	}
	if _, err := svc.AddItem("2026-12-11", "ML sync", "14:00"); err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	assertNoReminders(t, svc, notifier, 0)
	now = time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	assertReminderFired(t, svc, "now", "critical")
}

// A one minute lead must not run into the start reminder's own window.
func TestReminderLeadOfOneMinuteFiresOnceBeforeTheStart(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 13, 59, 0, 0, time.UTC)
	notifier := &fakeNotifier{}
	home := t.TempDir()
	seedFile(t, settingsPath(home), `{"reminder_lead_min": 1}`)
	svc := calendar.New(calendar.Deps{HomeDir: home, Notifier: notifier, Now: func() time.Time { return now }})
	if _, err := svc.AddItem("2026-12-11", "ML sync", "14:00"); err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	assertReminderFired(t, svc, "pre", "normal")
	now = time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	assertReminderFired(t, svc, "now", "critical")
	assertNoReminders(t, svc, notifier, 2)
}

// What kaikid writes to its log: nothing for a sound file, the stand-in for a
// bad value, the error for a file that stops the calendar.
func TestSettingsProblemNamesWhatIsWrongWithTheFile(t *testing.T) {
	t.Parallel()

	for content, want := range map[string]string{
		`{"reminder_lead_min": 15}`:  "",
		`{"reminder_lead_min": 500}`: "reminder_lead_min is 500 (want 0..120); using 10",
		`{"source": "dropbox"}`:      "source is",
		`[]`:                         "must contain a JSON object",
	} {
		home := t.TempDir()
		seedFile(t, settingsPath(home), content)
		got := calendar.New(calendar.Deps{HomeDir: home}).SettingsProblem()
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("SettingsProblem for %s = %q, want it to contain %q", content, got, want)
		}
	}
}

// A typo in the lead must not cost the user their reminders.
func TestBadReminderLeadStillRemindsAtTheDefault(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := calendar.New(calendar.Deps{HomeDir: home, Notifier: &fakeNotifier{}, Now: func() time.Time { return time.Date(2026, 12, 11, 13, 50, 0, 0, time.UTC) }})
	if _, err := svc.AddItem("2026-12-11", "ML sync", "14:00"); err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	seedFile(t, settingsPath(home), `{"reminder_lead_min": 500}`)
	assertReminderFired(t, svc, "pre", "normal")
}

// A read that settles the source of an earlier vault pick writes the file
// too; it must not undo a setting written at the same moment.
func TestSettingsWritesFromAReadAndAPatchDoNotLoseEachOther(t *testing.T) {
	t.Parallel()

	for range 50 {
		home := seedTwoObsidianVaults(t)
		seedFile(t, statePath(home), `{"active_vault": "alpha-vault"}`)
		svc := calendar.New(calendar.Deps{HomeDir: home})
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _, _ = svc.ActiveVault()
		}()
		if _, err := svc.PatchSettings(calendar.SettingsPatch{ReminderLeadMin: intPtr(30)}); err != nil {
			t.Fatalf("PatchSettings: %v", err)
		}
		<-done
		got := mustReadFile(t, settingsPath(home))
		for _, want := range []string{`"reminder_lead_min": 30`, `"source": "obsidian"`} {
			if !strings.Contains(got, want) {
				t.Fatalf("calendar.json lacks %s:\n%s", want, got)
			}
		}
	}
}

// The settings hub changes one length at a time, possibly while a timer runs:
// the interval in progress is the user's, and the new lengths start with the
// next one.
func TestPomodoroPatchPresetKeepsARunningTimer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	svc := calendar.New(calendar.Deps{HomeDir: t.TempDir(), Now: func() time.Time { return now }})

	idle, err := svc.PomodoroPatchPreset(calendar.PresetPatch{FocusMin: intPtr(40), KeepTimer: true})
	if err != nil || idle.FocusMin != 40 || idle.BreakMin != 5 || idle.Status != "idle" || idle.RemainingSec != 2400 {
		t.Fatalf("idle patch = (%+v, %v), want 40/5 and a 40 minute interval ready", idle, err)
	}
	if _, err := svc.PomodoroToggle(); err != nil {
		t.Fatalf("PomodoroToggle: %v", err)
	}
	now = now.Add(10 * time.Minute)
	running, err := svc.PomodoroPatchPreset(calendar.PresetPatch{BreakMin: intPtr(15), KeepTimer: true})
	if err != nil || running.Status != "running" || running.RemainingSec != 1800 || running.FocusMin != 40 || running.BreakMin != 15 {
		t.Fatalf("running patch = (%+v, %v), want the timer untouched at 30:00 and 40/15", running, err)
	}

	// Without KeepTimer a preset starts over, as the calendar panel's preset buttons expect.
	reset, err := svc.PomodoroPatchPreset(calendar.PresetPatch{FocusMin: intPtr(50)})
	if err != nil || reset.Status != "idle" || reset.RemainingSec != 3000 || reset.BreakMin != 15 {
		t.Fatalf("resetting patch = (%+v, %v), want idle at 50:00 with the break kept", reset, err)
	}

	for name, p := range map[string]calendar.PresetPatch{
		"empty":    {KeepTimer: true},
		"zero":     {FocusMin: intPtr(0)},
		"too long": {BreakMin: intPtr(181)},
	} {
		if _, err := svc.PomodoroPatchPreset(p); !errors.Is(err, calendar.ErrInvalidPreset) {
			t.Errorf("%s: err = %v, want ErrInvalidPreset", name, err)
		}
	}
}

// A vault picked before the source setting existed is a choice already made.
// The first write to calendar.json must record it, not bury it under a file
// that says nothing about the source.
func TestPatchSettingsKeepsAVaultPickedBeforeTheSettingExisted(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	seedFile(t, statePath(home), `{"active_vault": "alpha-vault"}`)
	svc := calendar.New(calendar.Deps{HomeDir: home})

	st, err := svc.PatchSettings(calendar.SettingsPatch{ReminderLeadMin: intPtr(5)})
	if err != nil || st.Source != "obsidian" || st.ReminderLeadMin != 5 {
		t.Fatalf("PatchSettings = (%+v, %v), want the obsidian source kept", st, err)
	}
	active, _, err := svc.ActiveVault()
	if err != nil || active.Name != "alpha-vault" {
		t.Errorf("ActiveVault = (%+v, %v), want alpha-vault still active", active, err)
	}
}
