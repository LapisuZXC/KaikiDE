package calendar_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

func TestDailyPathRejectsSymlinkEscapesAndDanglingLinks(t *testing.T) {
	t.Parallel()

	vaultRoot := t.TempDir()
	outside := t.TempDir()
	privateDir := filepath.Join(vaultRoot, "_private")
	safeDir := filepath.Join(vaultRoot, "safe_notes")
	for _, dir := range []string{privateDir, safeDir} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	writeFile(t, filepath.Join(privateDir, "secret.md"), "- [ ] secret\n")
	writeFile(t, filepath.Join(outside, "leak.md"), "- [ ] outside\n")

	mustSymlink(t, privateDir, filepath.Join(vaultRoot, "link_priv"))
	mustSymlink(t, outside, filepath.Join(vaultRoot, "link_out"))
	mustSymlink(t, safeDir, filepath.Join(vaultRoot, "link_safe"))

	for _, badFolder := range []string{"link_priv", "link_out"} {
		if _, err := calendar.DailyFolderPath(calendar.Vault{Path: vaultRoot, DailyFolder: badFolder}); !errors.Is(err, calendar.ErrUnsafePath) {
			t.Errorf("DailyFolderPath(%q) err = %v, want ErrUnsafePath", badFolder, err)
		}
	}
	if _, err := calendar.DailyFolderPath(calendar.Vault{Path: vaultRoot, DailyFolder: "link_safe"}); err != nil {
		t.Errorf("DailyFolderPath(link_safe) unexpected err = %v", err)
	}

	v := calendar.Vault{Path: vaultRoot, DailyFolder: "safe_notes"}
	mustSymlink(t, filepath.Join(privateDir, "secret.md"), filepath.Join(safeDir, "2026-12-11.md"))
	mustSymlink(t, filepath.Join(outside, "leak.md"), filepath.Join(safeDir, "2026-12-12.md"))
	mustSymlink(t, filepath.Join(privateDir, "future.md"), filepath.Join(safeDir, "2026-12-13.md"))

	for _, day := range []string{"2026-12-11", "2026-12-12", "2026-12-13"} {
		if _, err := calendar.DailyNotePath(v, day); !errors.Is(err, calendar.ErrUnsafePath) {
			t.Errorf("DailyNotePath(%q) err = %v, want ErrUnsafePath", day, err)
		}
	}
}

func TestMarkdownEdgeCasesFencesCRLFCustomHeadingAndWhitespace(t *testing.T) {
	t.Parallel()

	svc, notePath := seedCRLFEdgeNote(t)

	items, err := svc.LoadDayItems("2026-12-11")
	if err != nil || len(items) != 1 {
		t.Fatalf("LoadDayItems = (%+v, %v), want 1 item", items, err)
	}
	assertLateEventBounds(t, items[0])

	if _, err := svc.ToggleItem("2026-12-11", items[0].LineIdx, items[0].Line); err != nil {
		t.Fatalf("ToggleItem: %v", err)
	}
	if _, err := svc.AddItem("2026-12-11", "Second agenda item", ""); err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	updated, err := os.ReadFile(filepath.Clean(notePath))
	if err != nil {
		t.Fatalf("read updated note: %v", err)
	}
	text := string(updated)
	if !strings.Contains(text, "\r\n- [x]   23:58 Late task\r\n") {
		t.Errorf("CRLF or spacing lost:\n%q", text)
	}
	if strings.Count(text, "## Agenda") != 1 {
		t.Errorf("custom heading duplicated:\n%s", text)
	}
}

func seedCRLFEdgeNote(t *testing.T) (*calendar.Service, string) {
	t.Helper()
	svc := calendar.New(calendar.Deps{HomeDir: t.TempDir(), DefaultHeading: "## Agenda"})
	active, _, err := svc.ActiveVault()
	if err != nil {
		t.Fatalf("ActiveVault: %v", err)
	}
	notePath, err := calendar.DailyNotePath(active, "2026-12-11")
	if err != nil {
		t.Fatalf("DailyNotePath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(notePath), 0o750); err != nil {
		t.Fatalf("mkdir daily: %v", err)
	}
	rawCRLF := strings.Join([]string{
		"# 2026-12-11",
		"Inline ```code``` must not open a fence",
		"~~~md",
		"```",
		"- [ ] Hidden inside tilde fence",
		"~~~",
		"## Agenda",
		"- [ ]   23:58 Late task",
		"",
	}, "\r\n")
	writeFile(t, notePath, rawCRLF)
	return svc, notePath
}

func assertLateEventBounds(t *testing.T, item calendar.DayItem) {
	t.Helper()
	if item.StartMin == nil || item.EndMin == nil {
		t.Fatalf("late event bounds nil: %+v", item)
	}
	if *item.StartMin != 23*60+58 || *item.EndMin != 23*60+59 {
		t.Errorf("late event bounds = (%d, %d), want (1438, 1439)", *item.StartMin, *item.EndMin)
	}
}

func TestServiceConcurrentAccessRaceSafe(t *testing.T) {
	t.Parallel()

	svc := calendar.New(calendar.Deps{
		HomeDir: t.TempDir(),
		Now:     func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) },
	})
	const workers = 8
	var wg sync.WaitGroup
	errCh := make(chan error, workers*2)
	for i := range workers {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			if _, err := svc.AddItem("2026-12-11", fmt.Sprintf("Task %d", idx), ""); err != nil {
				errCh <- err
			}
		}(i)
		go func() {
			defer wg.Done()
			if _, err := svc.PomodoroToggle(); err != nil {
				errCh <- err
			}
			if _, _, err := svc.PomodoroTick(); err != nil {
				errCh <- err
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent op failed: %v", err)
	}
	items, err := svc.LoadDayItems("2026-12-11")
	if err != nil || len(items) != workers {
		t.Fatalf("concurrent AddItem result = (len=%d, err=%v), want %d", len(items), err, workers)
	}
}

func TestCorruptStateFilesRejected(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := calendar.New(calendar.Deps{HomeDir: home})
	stateDir := filepath.Join(home, ".local", "state", "kaiki")
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatalf("mkdir stateDir: %v", err)
	}

	calFile := filepath.Join(stateDir, "calendar.json")
	for _, payload := range []string{"null\n", "{broken"} {
		writeFile(t, calFile, payload)
		if _, _, err := svc.ActiveVault(); !errors.Is(err, calendar.ErrInvalidState) {
			t.Errorf("calendar.json=%q err = %v, want ErrInvalidState", payload, err)
		}
	}

	pomoFile := filepath.Join(stateDir, "pomodoro.json")
	for _, payload := range []string{
		`{"status":"bogus","phase":"focus","focus_min":25,"break_min":5}`,
		`{"status":"idle","phase":"nap","focus_min":25,"break_min":5}`,
	} {
		writeFile(t, pomoFile, payload)
		if _, err := svc.PomodoroStatus(); !errors.Is(err, calendar.ErrInvalidState) {
			t.Errorf("pomodoro.json=%q err = %v, want ErrInvalidState", payload, err)
		}
	}
}

func TestRemindersBoundariesDayRolloverDoneAndCanceledCtx(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 13, 49, 0, 0, time.UTC)
	notifier := &fakeNotifier{}
	svc := calendar.New(calendar.Deps{
		HomeDir:  t.TempDir(),
		Notifier: notifier,
		Now:      func() time.Time { return now },
	})
	if _, err := svc.AddItem("2026-12-11", "Task without time", ""); err != nil {
		t.Fatalf("AddItem task: %v", err)
	}
	doneEv, err := svc.AddItem("2026-12-11", "Done meeting", "14:00")
	if err != nil {
		t.Fatalf("AddItem doneEv: %v", err)
	}
	if _, err := svc.ToggleItem("2026-12-11", doneEv.LineIdx, doneEv.Line); err != nil {
		t.Fatalf("ToggleItem doneEv: %v", err)
	}
	if _, err := svc.AddItem("2026-12-11", "Standup", "14:00"); err != nil {
		t.Fatalf("AddItem standup: %v", err)
	}

	// diff=11 (13:49) -> outside the early window [8..10].
	assertNoReminders(t, svc, notifier, 0)

	// diff=8 (13:52) with canceled ctx -> error returned and reminder NOT marked sent.
	now = time.Date(2026, 12, 11, 13, 52, 0, 0, time.UTC)
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.CheckReminders(cctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled CheckReminders err = %v, want context.Canceled", err)
	}
	assertReminderFired(t, svc, "pre", "normal")

	// diff=7 (13:53) and diff=-2 (14:02) -> outside windows; diff=-1 (14:01) -> in now window [-1..0].
	now = time.Date(2026, 12, 11, 13, 53, 0, 0, time.UTC)
	assertNoReminders(t, svc, notifier, 1)
	now = time.Date(2026, 12, 11, 14, 2, 0, 0, time.UTC)
	assertNoReminders(t, svc, notifier, 1)
	now = time.Date(2026, 12, 11, 14, 1, 0, 0, time.UTC)
	assertReminderFired(t, svc, "now", "critical")

	// Day rollover clears reminder deduplication so next day triggers fire again.
	if _, err := svc.AddItem("2026-12-12", "Standup", "14:00"); err != nil {
		t.Fatalf("AddItem next day: %v", err)
	}
	now = time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC)
	assertReminderFired(t, svc, "now", "critical")
}

func mustSymlink(t *testing.T, target, linkPath string) {
	t.Helper()
	if err := os.Symlink(target, linkPath); err != nil {
		t.Fatalf("symlink %s -> %s: %v", linkPath, target, err)
	}
}
