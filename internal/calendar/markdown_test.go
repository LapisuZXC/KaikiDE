package calendar_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

func TestVaultDiscoveryFallbackAndPrivatePathProtection(t *testing.T) {
	t.Parallel()

	// On clean Arch without obsidian.json, return local fallback "Local".
	cleanHome := t.TempDir()
	cleanSvc := calendar.New(calendar.Deps{HomeDir: cleanHome})
	active, vaults, err := cleanSvc.ActiveVault()
	if err != nil || len(vaults) != 1 || active.Name != "Local" || active.DailyFolder != "daily_notes" {
		t.Fatalf("clean Arch ActiveVault = (%+v, %+v, %v), want Local fallback", active, vaults, err)
	}

	// Reject _private and path traversal in DailyFolderPath and DailyNotePath.
	for _, badFolder := range []string{"_private", "notes/_private/daily", "../escape", "/etc"} {
		if _, err := calendar.DailyFolderPath(calendar.Vault{Path: cleanHome, DailyFolder: badFolder}); !errors.Is(err, calendar.ErrUnsafePath) {
			t.Errorf("DailyFolderPath(%q) err = %v, want ErrUnsafePath", badFolder, err)
		}
	}
	for _, badDay := range []string{"", "2026-13-01", "../2026-12-11", "2026-12-1"} {
		if _, err := calendar.DailyNotePath(active, badDay); !errors.Is(err, calendar.ErrInvalidDate) {
			t.Errorf("DailyNotePath(%q) err = %v, want ErrInvalidDate", badDay, err)
		}
	}
}

func TestObsidianVaultDiscoveryAndActiveSelection(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	svc := calendar.New(calendar.Deps{HomeDir: home})
	active, vaults, err := svc.ActiveVault()
	if err != nil {
		t.Fatalf("ActiveVault: %v", err)
	}
	if len(vaults) != 2 || active.Name != "beta-vault" || active.DailyFolder != "journal/daily" {
		t.Fatalf("ActiveVault = (%+v, len=%d), want open beta-vault", active, len(vaults))
	}

	switched, err := svc.SetActiveVault("alpha-vault")
	if err != nil || switched.Name != "alpha-vault" {
		t.Fatalf("SetActiveVault = (%+v, %v)", switched, err)
	}
	active2, _, err := svc.ActiveVault()
	if err != nil || active2.Name != "alpha-vault" {
		t.Errorf("persisted ActiveVault = (%+v, %v), want alpha-vault", active2, err)
	}
}

func seedTwoObsidianVaults(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	vaultA := filepath.Join(home, "alpha-vault")
	vaultB := filepath.Join(home, "beta-vault")
	for _, vp := range []string{vaultA, vaultB} {
		if err := os.MkdirAll(filepath.Join(vp, ".obsidian"), 0o750); err != nil {
			t.Fatalf("mkdir vault: %v", err)
		}
	}
	writeFile(t, filepath.Join(vaultB, ".obsidian", "daily-notes.json"), `{"folder":"journal/daily"}`)
	if err := os.MkdirAll(filepath.Join(home, ".config", "obsidian"), 0o750); err != nil {
		t.Fatalf("mkdir obsidian cfg: %v", err)
	}
	obsJSON, _ := json.Marshal(map[string]any{
		"vaults": map[string]any{
			"1": map[string]any{"path": vaultA, "open": false},
			"2": map[string]any{"path": vaultB, "open": true},
		},
	})
	writeFile(t, filepath.Join(home, ".config", "obsidian", "obsidian.json"), string(obsJSON))
	return home
}

func TestNonDestructiveMarkdownCRUDPreservesUTF8FrontmatterAndFences(t *testing.T) {
	t.Parallel()

	svc, notePath, original := seedRichDailyNote(t)

	items, err := svc.LoadDayItems("2026-12-11")
	if err != nil || len(items) != 2 {
		t.Fatalf("LoadDayItems = (%+v, %v), want 2 items", items, err)
	}
	if items[0].Kind != "event" || items[0].TimeStr != "14:00–15:30" {
		t.Errorf("items[0] = %+v, want event 14:00–15:30", items[0])
	}

	added := mustAddAndToggleItem(t, svc, "2026-12-11", "Учить кандзи 漢字", "9:30")
	assertRejectsNonCheckboxMutations(t, svc)

	if err := svc.DeleteItem("2026-12-11", added.LineIdx); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	afterRaw, err := os.ReadFile(filepath.Clean(notePath))
	if err != nil || string(afterRaw) != original {
		t.Errorf("non-destructive roundtrip err=%v diff:\ngot:\n%s\nwant:\n%s", err, string(afterRaw), original)
	}
}

func mustAddAndToggleItem(t *testing.T, svc *calendar.Service, day, title, rawTime string) calendar.DayItem {
	t.Helper()
	added, err := svc.AddItem(day, title, rawTime)
	if err != nil || added.Kind != "event" || added.TimeStr != "09:30" {
		t.Fatalf("AddItem = (%+v, %v)", added, err)
	}
	toggled, err := svc.ToggleItem(day, added.LineIdx)
	if err != nil || !toggled.Done {
		t.Fatalf("ToggleItem = (%+v, %v), want Done=true", toggled, err)
	}
	return added
}

func seedRichDailyNote(t *testing.T) (*calendar.Service, string, string) {
	t.Helper()
	svc := calendar.New(calendar.Deps{HomeDir: t.TempDir()})
	active, _, err := svc.ActiveVault()
	if err != nil {
		t.Fatalf("ActiveVault: %v", err)
	}
	notePath, err := calendar.DailyNotePath(active, "2026-12-11")
	if err != nil {
		t.Fatalf("DailyNotePath: %v", err)
	}
	original := strings.Join([]string{
		"---",
		"tags: [daily, 日本語]",
		"---",
		"# 2026-12-11 (Пт)",
		"",
		"## План дня",
		"- [ ] 14:00-15:30 Ревью [[Projects/notes/_index]]",
		"- [x] Прочитать главу ранобэ",
		"",
		"## Заметки",
		"```markdown",
		"- [ ] Чекбокс внутри блока кода не трогать",
		"```",
		"Обычный текст 日本語のメモ должен остаться нетронутым.",
		"",
	}, "\n")
	if err := os.MkdirAll(filepath.Dir(notePath), 0o750); err != nil {
		t.Fatalf("mkdir daily_notes: %v", err)
	}
	writeFile(t, notePath, original)
	return svc, notePath, original
}

func assertRejectsNonCheckboxMutations(t *testing.T, svc *calendar.Service) {
	t.Helper()
	if _, err := svc.ToggleItem("2026-12-11", 0); !errors.Is(err, calendar.ErrInvalidLine) {
		t.Errorf("ToggleItem frontmatter err = %v, want ErrInvalidLine", err)
	}
	if err := svc.DeleteItem("2026-12-11", 12); !errors.Is(err, calendar.ErrInvalidLine) {
		t.Errorf("DeleteItem inside code fence err = %v, want ErrInvalidLine", err)
	}
}

func TestNormalizeTimeInput(t *testing.T) {
	t.Parallel()

	got, err := calendar.NormalizeTimeInput("9:05-10:30")
	if err != nil || got != "09:05-10:30" {
		t.Errorf("NormalizeTimeInput valid = (%q, %v)", got, err)
	}
	for _, bad := range []string{"25:00", "14:00-13:00", "not-a-time", "10:60"} {
		if _, err := calendar.NormalizeTimeInput(bad); !errors.Is(err, calendar.ErrInvalidTime) {
			t.Errorf("NormalizeTimeInput(%q) err = %v, want ErrInvalidTime", bad, err)
		}
	}
}

func TestMonthMarkers(t *testing.T) {
	t.Parallel()

	svc := calendar.New(calendar.Deps{HomeDir: t.TempDir()})
	if _, err := svc.AddItem("2026-12-11", "Standup", "10:00"); err != nil {
		t.Fatalf("AddItem event: %v", err)
	}
	if _, err := svc.AddItem("2026-12-11", "Read manga", ""); err != nil {
		t.Fatalf("AddItem task: %v", err)
	}
	markers, err := svc.MonthMarkers(2026, 12)
	if err != nil {
		t.Fatalf("MonthMarkers: %v", err)
	}
	m := markers[11]
	if m.Events != 1 || m.Tasks != 1 || m.Pending != 2 {
		t.Errorf("markers[11] = %+v, want {1, 1, 2}", m)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
