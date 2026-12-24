package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestPackSwitchCommands(t *testing.T) {
	home := isolateThemeHome(t)
	hypr := filepath.Join(home, ".config", "hypr")
	pack := appPack(t, "jp", map[string]string{
		"wm/hypr/user.d/jp.lua": `hl.bind("SUPER + F9", "x")` + "\n",
		"wm/hypr/user.lua":      "-- jp\n",
	})
	run := func(want int, args ...string) (string, string) {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &out, &stderr); code != want {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
		return out.String(), stderr.String()
	}
	run(0, "pack", "apply", "--yes", pack)
	if _, stderr := run(2, "pack", "disable", "nope"); !strings.Contains(stderr, "installed: jp") {
		t.Errorf("stderr = %q", stderr)
	}
	if _, stderr := run(2, "pack", "disable", "jp"); !strings.Contains(stderr, "pass --yes") {
		t.Errorf("without a terminal: %q", stderr)
	}
	run(2, "pack", "disable")
	run(2, "pack", "enable", "jp", "two", "--yes")
	plan, _ := run(0, "pack", "disable", "jp", "--dry-run")
	for _, want := range []string{"would be disabled", "[would-disable] wm", "jp.lua.off", "What a disabled pack still does:", filepath.Join(hypr, "user.lua") + ": Hyprland runs it", "until your next login"} {
		if !strings.Contains(plan, want) {
			t.Errorf("the plan lacks %q:\n%s", want, plan)
		}
	}
	if _, err := os.Stat(filepath.Join(hypr, "user.d", "jp.lua")); err != nil {
		t.Fatalf("the dry run switched a file: %v", err)
	}
	out, _ := run(0, "pack", "--json", "disable", "--yes", "jp")
	var rep deploy.SwitchReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil || rep.Enabled || rep.SnapshotID == "" || len(rep.InForce) != 1 {
		t.Errorf("report = %+v (%v)", rep, err)
	}
	if out, _ := run(0, "pack", "disable", "jp"); !strings.Contains(out, "is disabled already") {
		t.Errorf("disabled twice = %q", out)
	}
	if out, _ := run(0, "pack", "list"); !strings.Contains(out, "disabled") {
		t.Errorf("list = %q", out)
	}
	// Meanwhile the user bound the key themselves.
	mustWriteAppFile(t, filepath.Join(hypr, "user.lua"), `hl.bind("SUPER + F9", "y")`+"\n")
	if out, _ := run(0, "pack", "enable", "--yes", "jp"); !strings.Contains(out, "is enabled (snapshot=") || !strings.Contains(out, "SUPER+F9 is already bound in user.lua") {
		t.Errorf("enable = %q", out)
	}
	if _, err := os.Stat(filepath.Join(hypr, "user.d", "jp.lua")); err != nil {
		t.Error(err)
	}
}
