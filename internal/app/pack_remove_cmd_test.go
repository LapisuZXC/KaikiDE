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
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func TestPackRemoveCommand(t *testing.T) {
	home := isolateThemeHome(t)
	lua := filepath.Join(home, ".config", "hypr", "user.d", "jp.lua")
	pack := appPack(t, "jp", map[string]string{
		"wm/hypr/user.d/jp.lua": "-- jp\n",
		"config/foo/a":          "a\n",
		"packages/pkg_user.lst": "foliate\nkitty\n",
		"themes/yomi.json":      "{}",
	})
	run := func(want int, args ...string) (string, string) {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &out, &stderr); code != want {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
		return out.String(), stderr.String()
	}
	run(0, "theme", "switch", "yomi", "--no-notify")
	run(0, "pack", "apply", "--yes", pack)
	if _, stderr := run(2, "pack", "remove", "nope"); !strings.Contains(stderr, "installed: jp") {
		t.Errorf("stderr = %q", stderr)
	}
	if _, stderr := run(2, "pack", "remove", "jp"); !strings.Contains(stderr, "pass --yes") {
		t.Errorf("without a terminal: %q", stderr)
	}
	run(2, "pack", "remove")
	run(2, "pack", "remove", "jp", "two", "--yes")
	mustWriteAppFile(t, filepath.Join(home, ".config", "foo", "a"), "mine\n")
	plan, _ := run(0, "pack", "remove", "jp", "--dry-run")
	if _, err := os.Stat(lua); err != nil {
		t.Fatalf("the dry run removed a file: %v", err)
	}
	for _, want := range []string{"[would-remove ] wm", "What would stay:", filepath.Join(home, ".config", "foo") + ", the whole directory: a: changed", "pacman -Rs --print foliate\n", "until your next login", "the active theme yomi came with this pack"} {
		if !strings.Contains(plan, want) {
			t.Errorf("the plan lacks %q:\n%s", want, plan)
		}
	}
	out, _ := run(0, "pack", "--json", "remove", "--yes", "jp")
	var rep deploy.RemoveReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil || rep.Removed != 2 || len(rep.KeptDirs) != 1 || rep.SnapshotID == "" {
		t.Errorf("report = %+v (%v)", rep, err)
	}
	if _, err := os.Stat(lua); !os.IsNotExist(err) {
		t.Errorf("jp.lua: %v", err)
	}
	if out, _ := run(0, "pack", "list"); strings.Contains(out, "jp") {
		t.Errorf("list = %q", out)
	}
}

// The shell hears of a pack that came or went, so an open keybind board reads
// the binds again.
func TestPackChangesReachTheShell(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicPacks)
	mustCall(t, client, protocol.MethodPacksChanged, nil, nil)
	assertNextEvent(t, sub, protocol.TopicPacks, "changed")

	pack := appPack(t, "jp", map[string]string{"wm/anim.json": "{}\n"})
	for _, args := range [][]string{
		{"pack", "apply", "--yes", pack},
		{"pack", "remove", "--yes", "jp"},
		{"deploy", "rollback"},
	} {
		var out, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &out, &stderr); code != 0 {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
		assertNextEvent(t, sub, protocol.TopicPacks, "changed")
	}
}

// A target that cannot be written stops the removal, which says how to go on.
func TestPackRemoveThatFailsSaysHowToFinish(t *testing.T) {
	home := isolateThemeHome(t)
	dir := filepath.Join(home, ".config", "foo")
	pack := appPack(t, "jp", map[string]string{"config/foo/a": "a\n"})
	run := func(args ...string) (int, string) {
		var out, stderr bytes.Buffer
		code := app.RunCLI(context.Background(), args, &out, &stderr)
		return code, out.String() + stderr.String()
	}
	if code, out := run("pack", "apply", "--yes", pack); code != 0 {
		t.Fatal(out)
	}
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // G302: a directory needs its x bit
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // G302: as above
	if code, out := run("pack", "remove", "--yes", "jp"); code != 1 || !strings.Contains(out, "run kaiki pack remove jp again") {
		t.Errorf("code=%d: %s", code, out)
	}
	if _, out := run("pack", "list"); !strings.Contains(out, "finish it with: kaiki pack remove jp") {
		t.Errorf("list: %s", out)
	}
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // G302: as above
		t.Fatal(err)
	}
	if code, out := run("pack", "remove", "--yes", "jp"); code != 0 {
		t.Errorf("code=%d: %s", code, out)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("foo: %v", err)
	}
}
