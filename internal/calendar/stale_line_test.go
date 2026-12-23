package calendar_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

const staleDay = "2026-12-11"

// seedStaleNote writes a Local note and returns the service and the note's path.
func seedStaleNote(t *testing.T, content string) (*calendar.Service, string) {
	t.Helper()
	svc := calendar.New(calendar.Deps{HomeDir: t.TempDir()})
	active, _, err := svc.ActiveVault()
	if err != nil {
		t.Fatalf("ActiveVault: %v", err)
	}
	path, err := calendar.DailyNotePath(active, staleDay)
	if err != nil {
		t.Fatalf("DailyNotePath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeFile(t, path, content)
	return svc, path
}

func assertNote(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Clean(path))
	if err != nil || string(got) != want {
		t.Errorf("note = (%q, %v), want %q", got, err, want)
	}
}

func TestStaleLineIsRefusedAndTheNoteStays(t *testing.T) {
	t.Parallel()

	for name, changed := range map[string]string{
		"another task moved onto the line": "- [ ] buy milk\n- [ ] call mum\n- [ ] pay rent\n",
		"the task was checked elsewhere":   "- [ ] buy milk\n- [x] pay rent\n",
		"the task was reworded":            "- [ ] buy milk\n- [ ] pay rent today\n",
		"the line is prose now":            "- [ ] buy milk\nprose\n",
		"the line is in a code block now":  "```\n- [ ] pay rent\n```\n",
		"the note got shorter":             "- [ ] buy milk\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, path := seedStaleNote(t, "- [ ] buy milk\n- [ ] pay rent\n")
			items, err := svc.LoadDayItems(staleDay)
			if err != nil || len(items) != 2 || items[1].Line != "- [ ] pay rent" {
				t.Fatalf("LoadDayItems = (%+v, %v)", items, err)
			}
			seen := items[1]
			writeFile(t, path, changed)

			if err := svc.DeleteItem(staleDay, seen.LineIdx, seen.Line); !errors.Is(err, calendar.ErrNoteChanged) {
				t.Errorf("DeleteItem err = %v, want ErrNoteChanged", err)
			}
			if _, err := svc.ToggleItem(staleDay, seen.LineIdx, seen.Line); !errors.Is(err, calendar.ErrNoteChanged) {
				t.Errorf("ToggleItem err = %v, want ErrNoteChanged", err)
			}
			assertNote(t, path, changed)
		})
	}
}

func TestSeenLineIsToggledAndDeleted(t *testing.T) {
	t.Parallel()

	// An indented CRLF line, and one with a byte that is not UTF-8: JSON cannot
	// carry that byte, and the task must stay reachable all the same.
	svc, path := seedStaleNote(t, "  - [ ]  9:30  漢字 \r\n- [ ] caf\xe9\xe9\r\n")
	for i := range 2 {
		items, err := svc.LoadDayItems(staleDay)
		if err != nil || len(items) != 2 {
			t.Fatalf("LoadDayItems = (%+v, %v)", items, err)
		}
		toggled, err := svc.ToggleItem(staleDay, items[i].LineIdx, items[i].Line)
		if err != nil || !toggled.Done {
			t.Fatalf("ToggleItem(%d) = (%+v, %v)", i, toggled, err)
		}
		// The reply carries the line as it is now, so it can be sent back.
		if _, err := svc.ToggleItem(staleDay, toggled.LineIdx, toggled.Line); err != nil {
			t.Fatalf("ToggleItem back(%d): %v", i, err)
		}
	}
	assertNote(t, path, "  - [ ]  9:30  漢字 \r\n- [ ] caf\xe9\xe9\r\n")

	if err := svc.DeleteItem(staleDay, 0, "  - [ ]  9:30  漢字 "); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	assertNote(t, path, "- [ ] caf\xe9\xe9\r\n")
}
