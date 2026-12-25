package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDryRunNamesTheBarLinesThatStay(t *testing.T) {
	home := setupIsolatedEnv(t)
	raw, err := os.ReadFile("../../configs/defaults/waybar/config.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	mustWriteAppFile(t, filepath.Join(home, "config", "waybar", "config.jsonc"), string(raw))
	_, out, _ := kaikiExit("feature", "off", "--dry-run", "calendar")
	if strings.Count(out, "does nothing then:") != 2 || !strings.Contains(out, `on-click of "clock" in `) || !strings.Contains(out, "config.jsonc:58") {
		t.Errorf("dry run:\n%s", out)
	}
	if strings.Contains(out, "custom/pomodoro") {
		t.Errorf("the part's own cell hides itself and is no leftover:\n%s", out)
	}
}

func TestSwitchingWritesTheHyprlandFile(t *testing.T) {
	client, cfg := settingsDaemon(t)
	path := filepath.Join(cfg, "generated", "hypr-kaiki.lua")
	mustWriteAppFile(t, path, "-- from an older deploy\n")
	filtered := func() bool {
		got, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(string(got), `{ "ui", "calendar" }`)
	}
	setFeature(t, client, false)
	if !filtered() {
		t.Error("after off the binds are still made")
	}
	setFeature(t, client, true)
	if filtered() {
		t.Error("after on the binds are still skipped")
	}
}
