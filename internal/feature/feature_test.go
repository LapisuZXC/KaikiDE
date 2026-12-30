package feature_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

func storeWith(t *testing.T, content string) feature.Store {
	t.Helper()
	s := feature.NewStore(filepath.Join(t.TempDir(), "kaiki"), t.TempDir())
	if content != "" {
		if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.Path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestNoSlotNameBelongsToTwoParts(t *testing.T) {
	t.Parallel()
	seen := map[string]feature.ID{}
	for _, p := range feature.Registry() {
		slots := map[string][]string{
			"command": p.Commands, "panel": p.PanelNames(), "tui": p.TUI, "overlay": p.Overlays,
			"section": p.SectionIDs(), "bar": p.BarCells, "method": p.Methods, "id": {string(p.ID)},
		}
		for slot, names := range slots {
			for _, name := range names {
				key := slot + " " + name
				if other, ok := seen[key]; ok {
					t.Errorf("%s is filled by %s and %s", key, other, p.ID)
				}
				seen[key] = p.ID
			}
		}
		if !p.Fixed && (p.Title == "" || p.Summary == "" || p.Off == "" || p.Stays == "") {
			t.Errorf("%s lacks a text people read", p.ID)
		}
	}
}

func TestPartsOfTheCoreCannotBeSwitched(t *testing.T) {
	t.Parallel()
	for _, p := range feature.All() {
		if p.Fixed {
			t.Errorf("%s belongs to the core and is offered for switching", p.ID)
		}
	}
	if _, ok := feature.ByPanel("settings"); ok {
		t.Error("the settings hub has a part that can take it away")
	}
	if p, ok := feature.BySection("calendar"); !ok || p.ID != feature.Calendar {
		t.Errorf("the calendar section belongs to %q, %v", p.ID, ok)
	}
}

func TestMethodsAreMatchedByWholePrefix(t *testing.T) {
	t.Parallel()
	if p, ok := feature.ByMethod("v1/calendar.day"); !ok || p.ID != feature.Calendar {
		t.Errorf("v1/calendar.day belongs to %q, %v", p.ID, ok)
	}
	if p, ok := feature.ByMethod("v1/calendars.list"); ok {
		t.Errorf("v1/calendars.list belongs to %q", p.ID)
	}
}

func TestSetKeepsWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	s := storeWith(t, `{"disabled": ["from-the-future"], "note": {"a": 1}}`)
	if changed, err := s.Set(feature.Calendar, false); err != nil || !changed {
		t.Fatalf("Set off = %v, %v", changed, err)
	}
	off, err := s.Disabled()
	if err != nil || !slices.Equal(off, []feature.ID{"calendar", "from-the-future"}) {
		t.Fatalf("Disabled = %v, %v", off, err)
	}
	if changed, err := s.Set(feature.Calendar, false); err != nil || changed {
		t.Errorf("a second off = %v, %v; want no change", changed, err)
	}
	if _, err := s.Set(feature.Calendar, true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if _, ok := file["note"]; !ok || len(file["disabled"].([]any)) != 1 {
		t.Errorf("the file lost something: %s", raw)
	}
}

func TestSetOnWithoutAFileWritesNone(t *testing.T) {
	t.Parallel()
	s := storeWith(t, "")
	if changed, err := s.Set(feature.Calendar, true); err != nil || changed {
		t.Fatalf("Set on = %v, %v", changed, err)
	}
	if _, err := os.Stat(s.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file appeared: %v", err)
	}
}

func TestABrokenFileIsNeverReadAsAllOnNorOverwritten(t *testing.T) {
	t.Parallel()
	for _, content := range []string{"null", "[]", " ", `{"disabled": null}`, `{"disabled": "calendar"}`, `{"disabled": [1]}`, `{"disabled": ["calendar"`} {
		s := storeWith(t, content)
		if _, err := s.Disabled(); !errors.Is(err, feature.ErrInvalidFile) {
			t.Errorf("%q: Disabled error = %v", content, err)
		}
		if _, err := s.Set(feature.Calendar, false); !errors.Is(err, feature.ErrInvalidFile) {
			t.Errorf("%q: Set error = %v", content, err)
		}
		if raw, _ := os.ReadFile(s.Path); string(raw) != content {
			t.Errorf("%q was overwritten with %q", content, raw)
		}
	}
}

func TestABrokenFileLeavesTheLastChoiceInForce(t *testing.T) {
	t.Parallel()
	s := storeWith(t, "")
	if _, err := s.Set(feature.Calendar, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if off, err := s.InForce(); !errors.Is(err, feature.ErrInvalidFile) || !slices.Equal(off, []feature.ID{feature.Calendar}) {
		t.Errorf("InForce = %v, %v", off, err)
	}
	// No file is a choice of its own: everything on.
	if err := os.Remove(s.Path); err != nil {
		t.Fatal(err)
	}
	if off, err := s.InForce(); err != nil || len(off) > 0 {
		t.Errorf("without a file: %v, %v", off, err)
	}
}

func TestSetRefusesAnUnknownPart(t *testing.T) {
	t.Parallel()
	s := storeWith(t, "")
	if _, err := s.Set("theme", false); !errors.Is(err, feature.ErrUnknown) {
		t.Errorf("Set(theme) error = %v", err)
	}
}

// Run with -race: each writer opens the directory itself, as two processes do.
func TestParallelSwitchesLeaveAReadableFile(t *testing.T) {
	t.Parallel()
	s := storeWith(t, `{"disabled": ["other"], "keep": true}`)
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			if _, err := s.Set(feature.Calendar, i%2 == 0); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	off, err := s.Disabled()
	if err != nil || !slices.Contains(off, "other") {
		t.Errorf("after the race: %v, %v", off, err)
	}
}
