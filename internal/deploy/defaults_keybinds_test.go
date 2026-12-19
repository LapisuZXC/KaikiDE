package deploy_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func newDefaultsService(t *testing.T) (*deploy.Service, string) {
	t.Helper()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	return deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	}), cfgDir
}

func TestApplyDefaultKeybindModulesShipWithHyprland(t *testing.T) {
	t.Parallel()

	svc, cfgDir := newDefaultsService(t)
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	// The module list is read from the deployed hyprland.lua, so a module added
	// there but missing from the deploy bundle fails here.
	modules := keybindModulesLoadedBy(t, readStr(t, filepath.Join(cfgDir, "hypr", "hyprland.lua")))
	if len(modules) < 7 {
		t.Fatalf("hyprland.lua loads %d keybind modules, want at least 7: %v", len(modules), modules)
	}
	for _, m := range modules {
		got := readStr(t, filepath.Join(cfgDir, "hypr", "keybinds", m+".lua"))
		if !strings.Contains(got, "hl.bind(") {
			t.Errorf("module %s.lua has no binds:\n%s", m, got)
		}
	}

	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "hypr", "keybinds", "apps.lua")); !os.IsNotExist(err) {
		t.Errorf("keybind module survived rollback: %v", err)
	}
}

func TestApplyDefaultKeybindModulesSkippedForUserHyprland(t *testing.T) {
	t.Parallel()

	svc, cfgDir := newDefaultsService(t)
	mustWriteFile(t, filepath.Join(cfgDir, "hypr", "hyprland.lua"), "-- user config\n")
	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipOMB: true, SkipSystemd: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "hypr", "keybinds")); !os.IsNotExist(err) {
		t.Errorf("keybinds/ created next to a user hyprland.lua that never loads it: %v", err)
	}
	var found bool
	for _, a := range rep.Actions {
		if a.Name == "default-keybinds-apps" {
			found = true
			if a.Status != "skipped" {
				t.Errorf("default-keybinds-apps = %+v, want skipped", a)
			}
		}
	}
	if !found {
		t.Error("default-keybinds-apps action missing from report")
	}
}

// keybindModulesLoadedBy extracts the names in the `for _, name in ipairs({...})`
// loop that loads keybinds/<name>.lua.
func keybindModulesLoadedBy(t *testing.T, hyprland string) []string {
	t.Helper()
	m := regexp.MustCompile(`for _, name in ipairs\(\{([^}]*)\}\)`).FindStringSubmatch(hyprland)
	if m == nil {
		t.Fatalf("hyprland.lua has no keybind module loop")
	}
	var names []string
	for _, q := range regexp.MustCompile(`"([a-z]+)"`).FindAllStringSubmatch(m[1], -1) {
		names = append(names, q[1])
	}
	return names
}
