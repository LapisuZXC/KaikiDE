package calendar_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

func settingsPath(home string) string {
	return filepath.Join(home, ".config", "kaiki", "calendar.json")
}

func statePath(home string) string {
	return filepath.Join(home, ".local", "state", "kaiki", "calendar.json")
}

func seedFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	writeFile(t, path, content)
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func vaultLabels(vaults []calendar.Vault) string {
	labels := make([]string, 0, len(vaults))
	for _, v := range vaults {
		labels = append(labels, v.Source+":"+v.Name)
	}
	return strings.Join(labels, " ")
}

// Obsidian vaults are offered, never used unasked: the notes stay in Local
// until one of them is picked.
func TestObsidianVaultsAreListedButLocalIsTheDefault(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	svc := calendar.New(calendar.Deps{HomeDir: home})
	active, vaults, err := svc.ActiveVault()
	if err != nil {
		t.Fatalf("ActiveVault: %v", err)
	}
	if got := vaultLabels(vaults); got != "local:Local obsidian:beta-vault obsidian:alpha-vault" {
		t.Errorf("vaults = %q, want Local first, then the open vault", got)
	}
	if active.Source != "local" || active.Name != "Local" || active.Path != filepath.Join(home, ".local", "share", "kaiki", "calendar") {
		t.Errorf("active = %+v, want the Local vault", active)
	}
	dir, err := svc.ActiveDailyDir()
	if err != nil || dir != filepath.Join(home, ".local", "share", "kaiki", "calendar", "daily_notes") {
		t.Errorf("ActiveDailyDir = (%q, %v), want the Local daily folder", dir, err)
	}
	if _, err := os.Stat(settingsPath(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("reading the vaults created %s (err=%v)", settingsPath(home), err)
	}
}

func TestPickingAnObsidianVaultIsTheConsent(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	svc := calendar.New(calendar.Deps{HomeDir: home})

	picked, err := svc.SetActiveVault("alpha-vault")
	if err != nil || picked.Name != "alpha-vault" || picked.Source != "obsidian" {
		t.Fatalf("SetActiveVault(alpha-vault) = (%+v, %v)", picked, err)
	}
	if got := mustReadFile(t, settingsPath(home)); got != "{\n  \"source\": \"obsidian\"\n}\n" {
		t.Errorf("calendar.json = %q", got)
	}
	// A new Service reads the choice back from disk.
	active, _, err := calendar.New(calendar.Deps{HomeDir: home}).ActiveVault()
	if err != nil || active.Name != "alpha-vault" || active.Source != "obsidian" {
		t.Errorf("persisted ActiveVault = (%+v, %v), want alpha-vault", active, err)
	}

	back, err := svc.SetActiveVault("Local")
	if err != nil || back.Source != "local" {
		t.Fatalf("SetActiveVault(Local) = (%+v, %v)", back, err)
	}
	if got := mustReadFile(t, settingsPath(home)); got != "{\n  \"source\": \"local\"\n}\n" {
		t.Errorf("calendar.json after Local = %q", got)
	}
	active, _, err = svc.ActiveVault()
	if err != nil || active.Source != "local" {
		t.Errorf("ActiveVault after Local = (%+v, %v)", active, err)
	}

	if _, err := svc.SetActiveVault("no-such-vault"); !errors.Is(err, calendar.ErrInvalidVault) {
		t.Errorf("SetActiveVault(no-such-vault) err = %v, want ErrInvalidVault", err)
	}
}

// A user who picked an Obsidian vault before the setting existed keeps it.
func TestVaultPickedBeforeTheSettingExistedIsKept(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	seedFile(t, statePath(home), `{"active_vault": "alpha-vault"}`)
	svc := calendar.New(calendar.Deps{HomeDir: home})

	active, _, err := svc.ActiveVault()
	if err != nil || active.Name != "alpha-vault" || active.Source != "obsidian" {
		t.Fatalf("ActiveVault = (%+v, %v), want the vault from the state file", active, err)
	}
	if got := mustReadFile(t, settingsPath(home)); got != "{\n  \"source\": \"obsidian\"\n}\n" {
		t.Errorf("calendar.json = %q, want the choice written through", got)
	}
}

func TestStateNamingNoObsidianVaultDoesNotOptIn(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"Local", "gone-vault", ""} {
		home := seedTwoObsidianVaults(t)
		seedFile(t, statePath(home), `{"active_vault": "`+name+`"}`)
		active, _, err := calendar.New(calendar.Deps{HomeDir: home}).ActiveVault()
		if err != nil || active.Source != "local" {
			t.Errorf("active_vault=%q: ActiveVault = (%+v, %v), want Local", name, active, err)
		}
		if _, err := os.Stat(settingsPath(home)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("active_vault=%q: calendar.json was written (err=%v)", name, err)
		}
	}
}

func TestSourceSettingDecidesOverTheStateFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, settings, state string
		wantSource, wantName  string
	}{
		{"local wins over a remembered vault", `{"source": "local"}`, `{"active_vault": "alpha-vault"}`, "local", "Local"},
		{"an empty object means local", `{}`, `{"active_vault": "alpha-vault"}`, "local", "Local"},
		{"obsidian uses the remembered vault", `{"source": "obsidian"}`, `{"active_vault": "alpha-vault"}`, "obsidian", "alpha-vault"},
		{"obsidian without a remembered vault takes the open one", `{"source": "obsidian"}`, ``, "obsidian", "beta-vault"},
		{"a vault that is gone falls back to Local", `{"source": "obsidian"}`, `{"active_vault": "gone-vault"}`, "local", "Local"},
		{"other keys are tolerated", `{"source": "obsidian", "future": 1}`, `{"active_vault": "beta-vault"}`, "obsidian", "beta-vault"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			home := seedTwoObsidianVaults(t)
			seedFile(t, settingsPath(home), tc.settings)
			if tc.state != "" {
				seedFile(t, statePath(home), tc.state)
			}
			active, _, err := calendar.New(calendar.Deps{HomeDir: home}).ActiveVault()
			if err != nil || active.Source != tc.wantSource || active.Name != tc.wantName {
				t.Errorf("ActiveVault = (%+v, %v), want %s:%s", active, err, tc.wantSource, tc.wantName)
			}
			if got := mustReadFile(t, settingsPath(home)); got != tc.settings {
				t.Errorf("calendar.json rewritten by a read: %q", got)
			}
		})
	}
}

func TestBrokenSourceSettingIsReportedAndLeftAlone(t *testing.T) {
	t.Parallel()

	for _, payload := range []string{"null\n", "{broken", `{"source": "notion"}`, `{"source": 1}`} {
		home := seedTwoObsidianVaults(t)
		seedFile(t, settingsPath(home), payload)
		svc := calendar.New(calendar.Deps{HomeDir: home})
		if _, _, err := svc.ActiveVault(); !errors.Is(err, calendar.ErrInvalidState) {
			t.Errorf("calendar.json=%q: ActiveVault err = %v, want ErrInvalidState", payload, err)
		}
		if _, err := svc.SetActiveVault("alpha-vault"); !errors.Is(err, calendar.ErrInvalidState) {
			t.Errorf("calendar.json=%q: SetActiveVault err = %v, want ErrInvalidState", payload, err)
		}
		if got := mustReadFile(t, settingsPath(home)); got != payload {
			t.Errorf("broken calendar.json was rewritten: %q", got)
		}
	}
}

func TestPickingAVaultKeepsOtherSettings(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	seedFile(t, settingsPath(home), `{"future": {"a": 1}, "source": "local"}`)
	if _, err := calendar.New(calendar.Deps{HomeDir: home}).SetActiveVault("beta-vault"); err != nil {
		t.Fatalf("SetActiveVault: %v", err)
	}
	want := "{\n  \"future\": {\n    \"a\": 1\n  },\n  \"source\": \"obsidian\"\n}\n"
	if got := mustReadFile(t, settingsPath(home)); got != want {
		t.Errorf("calendar.json = %q, want %q", got, want)
	}
}

// With the notes in Local, nothing is written into an Obsidian vault.
func TestLocalSourceWritesNothingIntoObsidianVaults(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	svc := calendar.New(calendar.Deps{HomeDir: home})
	if _, err := svc.AddItem("2026-12-11", "Water the plants", ""); err != nil {
		t.Fatalf("AddItem: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "kaiki", "calendar", "daily_notes", "2026-12-11.md")); err != nil {
		t.Errorf("the note is not in the Local vault: %v", err)
	}
	for _, vault := range []string{"alpha-vault", "beta-vault"} {
		entries, err := os.ReadDir(filepath.Join(home, vault))
		if err != nil || len(entries) != 1 || entries[0].Name() != ".obsidian" {
			t.Errorf("%s was written to: %v (err=%v)", vault, entries, err)
		}
	}
}

func TestBrokenSourceSettingStopsAPickBeforeTheStateChanges(t *testing.T) {
	t.Parallel()

	home := seedTwoObsidianVaults(t)
	seedFile(t, settingsPath(home), "{broken")
	if _, err := calendar.New(calendar.Deps{HomeDir: home}).SetActiveVault("alpha-vault"); !errors.Is(err, calendar.ErrInvalidState) {
		t.Fatalf("SetActiveVault err = %v, want ErrInvalidState", err)
	}
	if _, err := os.Stat(statePath(home)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the state file was written although the pick failed (err=%v)", err)
	}
}
