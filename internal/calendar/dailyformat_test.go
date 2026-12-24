package calendar_test

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

// obsidianVaultWith returns a service on a temporary Obsidian vault whose Daily
// Notes plugin has the given settings, and the vault's path.
func obsidianVaultWith(t *testing.T, dailyNotes map[string]any) (*calendar.Service, string) {
	t.Helper()
	home := t.TempDir()
	vault := filepath.Join(home, "notes")
	for _, dir := range []string{filepath.Join(vault, ".obsidian"), filepath.Join(home, ".config", "obsidian")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	raw, _ := json.Marshal(dailyNotes)
	writeFile(t, filepath.Join(vault, ".obsidian", "daily-notes.json"), string(raw))
	raw, _ = json.Marshal(map[string]any{"vaults": map[string]any{"1": map[string]any{"path": vault, "open": true}}})
	writeFile(t, filepath.Join(home, ".config", "obsidian", "obsidian.json"), string(raw))
	svc := calendar.New(calendar.Deps{HomeDir: home})
	if _, err := svc.SetActiveVault("notes"); err != nil {
		t.Fatalf("SetActiveVault: %v", err)
	}
	return svc, vault
}

func TestNotesFollowObsidiansDailyNoteFormat(t *testing.T) {
	t.Parallel()

	for format, want := range map[string]string{
		"":                         "2026-01-02.md",
		"YYYY-MM-DD":               "2026-01-02.md",
		"DD.MM.YYYY":               "02.01.2026.md",
		"YYYY/MM/YYYY-MM-DD":       "2026/01/2026-01-02.md",
		"/YYYY/MMMM/D dddd/":       "2026/January/2 Friday.md",
		"YYYY-MM-DD-ddd":           "2026-01-02-Fri.md",
		"MMM Do, YY":               "Jan 2nd, 26.md",
		"[Daily note] YYYY-MM-DD":  "Daily note 2026-01-02.md",
		"YYYY-[Q]Q/GGGG-[W]WW/M-D": "2026-Q1/2026-W01/1-2.md",
		"GGGG-[W]W-E":              "2026-W1-5.md",
		"YYYY-DDDD":                "2026-002.md",
		"YYYY_MM_DD (журнал) 日記":   "2026_01_02 (журнал) 日記.md",
		// What kaiki cannot name the way Obsidian does stays YYYY-MM-DD: a time
		// of day, a week that depends on the language, a backslash, and formats
		// that give several days one note.
		"YYYY-MM-DD HH:mm":   "2026-01-02.md",
		"gggg-[W]ww-E":       "2026-01-02.md",
		`YYYY-MM-DD\T`:       "2026-01-02.md",
		"YYYY-MM":            "2026-01-02.md",
		"DD.MM":              "2026-01-02.md",
		"YYYY-[W]WW-E":       "2026-01-02.md",
		"Daily YYYY-MM-DD":   "2026-01-02.md",
		"[../../]YYYY-MM-DD": "2026-01-02.md",
	} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			svc, vault := obsidianVaultWith(t, map[string]any{"folder": "journal", "format": format})
			added, err := svc.AddItem("2026-01-02", "Read", "")
			if err != nil {
				t.Fatalf("AddItem: %v", err)
			}
			if _, err := os.Stat(filepath.Join(vault, "journal", filepath.FromSlash(want))); err != nil {
				t.Errorf("note not at %s: %v", want, err)
			}
			if items, err := svc.LoadDayItems("2026-01-02"); err != nil || len(items) != 1 || items[0].Line != added.Line {
				t.Errorf("LoadDayItems = (%+v, %v)", items, err)
			}
			if items, err := svc.LoadDayItems("2026-01-03"); err != nil || len(items) != 0 {
				t.Errorf("another day shows the note: (%+v, %v)", items, err)
			}
			markers, err := svc.MonthMarkers(t.Context(), 2026, 1)
			if err != nil || len(markers) != 1 || markers[2].Tasks != 1 {
				t.Errorf("MonthMarkers = (%+v, %v), want one task on day 2", markers, err)
			}
		})
	}
}

func TestOrdinalDaysAreNamedAsMomentDoes(t *testing.T) {
	t.Parallel()

	v := calendar.Vault{Path: t.TempDir(), DailyFormat: "YYYY-MM Do"}
	for day, want := range map[string]string{
		"2026-12-01": "1st", "2026-12-03": "3rd", "2026-12-04": "4th", "2026-12-11": "11th",
		"2026-12-12": "12th", "2026-12-13": "13th", "2026-12-21": "21st", "2026-12-22": "22nd",
	} {
		path, err := calendar.DailyNotePath(v, day)
		if err != nil || filepath.Base(path) != "2026-12 "+want+".md" {
			t.Errorf("DailyNotePath(%s) = (%q, %v), want %s", day, path, err, want)
		}
	}
}

// kaiki named its notes YYYY-MM-DD whatever the vault's format was. Such a day
// keeps its note, also when Obsidian has made one of its own beside it.
func TestNotesKaikiMadeBeforeAreStillFound(t *testing.T) {
	t.Parallel()

	svc, vault := obsidianVaultWith(t, map[string]any{"format": "DD.MM.YYYY"})
	writeFile(t, filepath.Join(vault, "2026-12-11.md"), "- [ ] from kaiki\n")
	writeFile(t, filepath.Join(vault, "11.12.2026.md"), "- [ ] from Obsidian\n")
	writeFile(t, filepath.Join(vault, "12.12.2026.md"), "- [ ] tomorrow\n- [ ] too\n")

	if items, err := svc.LoadDayItems("2026-12-11"); err != nil || len(items) != 1 || items[0].Title != "from kaiki" {
		t.Errorf("day 11 = (%+v, %v), want kaiki's note", items, err)
	}
	markers, err := svc.MonthMarkers(t.Context(), 2026, 12)
	if err != nil || len(markers) != 2 || markers[11].Tasks != 1 || markers[12].Tasks != 2 {
		t.Errorf("MonthMarkers = (%+v, %v)", markers, err)
	}
}

func TestDailyNoteFormatStaysInsideTheVault(t *testing.T) {
	t.Parallel()

	svc, vault := obsidianVaultWith(t, map[string]any{"format": "YYYY/MM-DD"})
	outside := t.TempDir()
	mustSymlink(t, outside, filepath.Join(vault, "2026"))
	if _, err := svc.AddItem("2026-12-11", "Read", ""); !errors.Is(err, calendar.ErrUnsafePath) {
		t.Errorf("AddItem through a link out of the vault: %v, want ErrUnsafePath", err)
	}
	if left, err := os.ReadDir(outside); err != nil || len(left) != 0 {
		t.Errorf("written outside the vault: (%v, %v)", left, err)
	}
}

// A value of the wrong type in one key does not cost the other.
func TestDailyNoteFolderSurvivesABadFormat(t *testing.T) {
	t.Parallel()

	svc, vault := obsidianVaultWith(t, map[string]any{"folder": "journal", "format": 7})
	if dir, err := svc.ActiveDailyDir(); err != nil || dir != filepath.Join(vault, "journal") {
		t.Errorf("ActiveDailyDir = (%q, %v)", dir, err)
	}
}

// A month looks a folder up once for all its notes. That must neither lead out
// of the vault nor remember the folder for the next month asked for.
func TestMonthMarkersCheckEveryNote(t *testing.T) {
	t.Parallel()

	svc, vault := obsidianVaultWith(t, map[string]any{"format": "YYYY/MM/DD"})
	month, outside := filepath.Join(vault, "2026", "12"), t.TempDir()
	if err := os.MkdirAll(month, 0o700); err != nil {
		t.Fatal(err)
	}
	const note = "- [ ] Read\n"
	writeFile(t, filepath.Join(month, "01.md"), note)
	writeFile(t, filepath.Join(vault, "elsewhere.md"), note)
	mustSymlink(t, filepath.Join(vault, "elsewhere.md"), filepath.Join(month, "02.md"))
	writeFile(t, filepath.Join(outside, "03.md"), note)
	mustSymlink(t, filepath.Join(outside, "03.md"), filepath.Join(month, "03.md"))
	mustSymlink(t, filepath.Join(outside, "missing.md"), filepath.Join(month, "04.md"))
	days := func() []int {
		t.Helper()
		markers, err := svc.MonthMarkers(t.Context(), 2026, 12)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(maps.Keys(markers))
	}
	if got := days(); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("days with notes = %v, want the note and the link inside the vault", got)
	}

	if err := os.Rename(month, filepath.Join(outside, "12")); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, filepath.Join(outside, "12"), month)
	// The second day's link still ends inside the vault.
	if got := days(); !slices.Equal(got, []int{2}) {
		t.Errorf("days with notes = %v through a folder that became a link out of the vault, want only the link back in", got)
	}
}
