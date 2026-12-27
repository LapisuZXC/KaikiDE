package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func newAllAppsService(t *testing.T, home string) *theme.Service {
	t.Helper()
	return newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		ProcDir:        filepath.Join(home, "proc"),
		WaylandDisplay: "wayland-1",
		Hypr:           &fakeHypr{},
		Kitty:          &fakeKitty{},
		Runner:         &fakeRunner{},
		Signaler:       &fakeSignaler{},
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
}

func resultByName(t *testing.T, rep theme.ApplyReport, name string) theme.TargetResult {
	t.Helper()
	for _, r := range rep.Results {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no result for target %q in %+v", name, rep.Results)
	return theme.TargetResult{}
}

func TestOptInAppTargetsAreOffWithoutTargetsFile(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	vaultDir := filepath.Join(home, "vault")
	seedInstalledAppDirs(t, home, vaultDir)
	if err := os.Remove(filepath.Join(home, ".config", "kaiki", "targets.json")); err != nil {
		t.Fatalf("remove seeded targets.json: %v", err)
	}
	const appearance = `{"baseFontSize":15}`
	apPath := filepath.Join(vaultDir, ".obsidian", "appearance.json")
	writeJSONFile(t, apPath, appearance)

	rep, err := newAllAppsService(t, home).Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if rep.Failed != 0 || rep.Skipped != 6 || rep.Applied != 15 {
		t.Fatalf("ApplyReport = %+v, want 15 applied, 6 skipped, 0 failed", rep)
	}
	for _, name := range []string{"obsidian", "telegram", "chromium"} {
		if r := resultByName(t, rep, name); r.Status != "skipped" || r.Detail != "off in targets.json" {
			t.Errorf("%s = %+v, want skipped with detail %q", name, r, "off in targets.json")
		}
	}
	if r := resultByName(t, rep, "firefox"); r.Status != "applied" || r.Detail != "" {
		t.Errorf("firefox = %+v, want applied: it is not an opt-in target", r)
	}

	if got := readFileStr(t, apPath); got != appearance {
		t.Errorf("appearance.json was edited by a target that is off: %q", got)
	}
	for _, p := range []string{
		filepath.Join(vaultDir, ".obsidian", "snippets"),
		filepath.Join(home, ".cache", "kaiki", "telegram"),
		filepath.Join(home, ".cache", "kaiki", "chromium-theme"),
	} {
		if pathExistsForTest(p) {
			t.Errorf("%s was written by a target that is off", p)
		}
	}
}

func TestBuiltinSwitchesTurnTargetsOnAndOff(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	vaultDir := filepath.Join(home, "vault")
	seedInstalledAppDirs(t, home, vaultDir)
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"),
		`{"builtin": {"telegram": true, "obsidian": false, "waybar": false, "kitty": true}}`)

	rep, err := newAllAppsService(t, home).Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if rep.Failed != 0 || rep.Skipped != 6 || rep.Applied != 15 {
		t.Fatalf("ApplyReport = %+v, want 15 applied, 6 skipped, 0 failed", rep)
	}
	want := map[string]string{
		"telegram": "applied",
		"kitty":    "applied",
		"obsidian": "skipped",
		"chromium": "skipped",
		"waybar":   "skipped",
	}
	for name, status := range want {
		if r := resultByName(t, rep, name); r.Status != status {
			t.Errorf("%s = %+v, want %s", name, r, status)
		}
	}
	if pathExistsForTest(filepath.Join(home, ".config", "waybar", "theme.css")) {
		t.Errorf("waybar theme.css written although waybar is off")
	}
	if !pathExistsForTest(filepath.Join(home, ".cache", "kaiki", "telegram", "kaiki.tdesktop-theme")) {
		t.Errorf("telegram theme missing although telegram is on")
	}
}

func TestBuiltinSwitchOnStillSkipsAbsentApp(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config", "kaiki"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"), `{"builtin": {"obsidian": true}}`)
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	})
	rep, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{DryRun: true, NoNotify: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if r := resultByName(t, rep, "obsidian"); r.Status != "skipped" || r.Detail != "" {
		t.Errorf("obsidian = %+v, want plain skipped: switched on but not installed", r)
	}
}

func TestBuiltinSwitchUnknownNameIsReported(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	seedInstalledAppDirs(t, home, filepath.Join(home, "vault"))
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"),
		`{"builtin": {"obsidan": true, "telegram": true, "zed": false}}`)

	rep, err := newAllAppsService(t, home).Apply(context.Background(), "yomi", theme.ApplyOptions{DryRun: true, NoNotify: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if rep.Failed != 1 {
		t.Fatalf("rep.Failed = %d, want 1; results=%+v", rep.Failed, rep.Results)
	}
	r := resultByName(t, rep, "targets.json")
	if r.Status != "failed" || !strings.Contains(r.Error, `"obsidan", "zed"`) {
		t.Errorf("targets.json = %+v, want a failure naming both unknown targets", r)
	}
	// One mistyped name must not undo the switches that are spelled right.
	if got := resultByName(t, rep, "telegram"); got.Status != "dry-run" {
		t.Errorf("telegram = %+v, want dry-run", got)
	}
	if got := resultByName(t, rep, "obsidian"); got.Status != "skipped" {
		t.Errorf("obsidian = %+v, want skipped", got)
	}
}

func TestApplyFontsLeavesObsidianAloneWhileItIsOff(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	vaultDir := filepath.Join(home, "vault")
	seedInstalledAppDirs(t, home, vaultDir)
	if err := os.Remove(filepath.Join(home, ".config", "kaiki", "targets.json")); err != nil {
		t.Fatalf("remove seeded targets.json: %v", err)
	}
	svc := newAllAppsService(t, home)
	if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if _, err := svc.ApplyFonts(context.Background(), "yomi", theme.FontConfig{Mono: "Iosevka Nerd Font"}, theme.FontsReset{}); err != nil {
		t.Fatalf("ApplyFonts failed: %v", err)
	}
	if pathExistsForTest(filepath.Join(vaultDir, ".obsidian", "snippets")) {
		t.Errorf("a font change wrote the Obsidian snippet although obsidian is off")
	}
}

func TestExampleTargetsFileLoads(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "examples", "targets.json"))
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	home := t.TempDir()
	vaultDir := filepath.Join(home, "vault")
	seedInstalledAppDirs(t, home, vaultDir)
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"), string(raw))
	for _, d := range []string{"btop", filepath.Join("kaiki", "templates")} {
		if err := os.MkdirAll(filepath.Join(home, ".config", d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "templates", "btop.theme.tmpl"), "theme[main_bg]=\"{{ .Colors.BG0 }}\"\n")

	rep, err := newAllAppsService(t, home).Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if rep.Failed != 0 || rep.Skipped != 2 || rep.Applied != 20 {
		t.Fatalf("ApplyReport = %+v, want 19 built-in and 1 declared target applied, login and learnharness skipped", rep)
	}
	if got := readFileStr(t, filepath.Join(home, ".config", "btop", "themes", "kaiki.theme")); got != "theme[main_bg]=\"#0e0d12\"\n" {
		t.Errorf("btop theme = %q", got)
	}
}
