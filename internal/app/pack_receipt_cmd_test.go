package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func appPack(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	mustWriteAppFile(t, filepath.Join(root, "pack.json"), `{"version": 2, "name": "`+name+`", "pack_version": "0.1.0"}`)
	for rel, body := range files {
		mustWriteAppFile(t, filepath.Join(root, filepath.FromSlash(rel)), body)
	}
	return root
}

func TestRunCLIPackListShowsInstalledPacks(t *testing.T) {
	repo := jpPackRepo(t)
	home := isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "list")
	if code != 0 || !strings.HasPrefix(out, "No installed packs are recorded") {
		t.Errorf("empty list = (%d, %q, %q)", code, out, stderr)
	}
	if code, out, _ = runPackCLI(t, "", false, "--json", "list"); code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("empty json list = (%d, %q)", code, out)
	}

	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", "--pack=jp", repo); code != 0 {
		t.Fatalf("apply: code=%d stderr=%q", code, stderr)
	}
	mustWriteAppFile(t, filepath.Join(home, ".local", "state", "kaiki", "packs", "bad.json"), "{")

	code, out, stderr = runPackCLI(t, "", false, "list")
	if code != 0 {
		t.Fatalf("list: code=%d stderr=%q", code, stderr)
	}
	assertContainsAll(t, "list", out,
		"  kaiki-jp  0.1.0  installed   3 files  jp from "+repo+"\n",
		"  bad       -      unreadable  unreadable pack receipt ",
	)

	code, out, _ = runPackCLI(t, "", false, "--json", "list")
	var packs []deploy.InstalledPack
	if err := json.Unmarshal([]byte(out), &packs); code != 0 || err != nil || len(packs) != 2 {
		t.Fatalf("json list = (%d, %q): %v", code, out, err)
	}
	if want := (deploy.InstalledPack{Name: "kaiki-jp", PackVersion: "0.1.0", Source: repo, Pack: "jp", Status: "installed", Enabled: true, Files: 3}); !reflect.DeepEqual(packs[1], want) {
		t.Errorf("json list = %+v, want %+v", packs[1], want)
	}

	if code, _, _ := runPackCLI(t, "", false, "list", "a", "b"); code != 2 {
		t.Errorf("list with two sources: code=%d, want 2", code)
	}
}

func TestRunCLIPackTakeOver(t *testing.T) {
	home := isolateThemeHome(t)
	style := filepath.Join(home, ".config", "waybar", "style.css")
	one := appPack(t, "one", map[string]string{"wm/waybar/style.css": "/* 1 */\n"})
	two := appPack(t, "two", map[string]string{"wm/waybar/style.css": "/* 2 */\n"})
	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", one); code != 0 {
		t.Fatalf("apply: code=%d stderr=%q", code, stderr)
	}
	for _, flag := range []string{"--dry-run", "--yes"} {
		if code, _, stderr := runPackCLI(t, "", false, "apply", flag, two); code != 1 || !strings.Contains(stderr, style+" (one)") {
			t.Errorf("apply %s = (%d, %q), want exit 1 naming the owner", flag, code, stderr)
		}
	}
	code, out, _ := runPackCLI(t, "", false, "apply", "--dry-run", "--take-over", two)
	if code != 0 || !strings.Contains(out, "Would take over "+style+" from pack one\n") {
		t.Errorf("plan = (%d, %q)", code, out)
	}
	code, out, _ = runPackCLI(t, "", false, "apply", "--yes", "--take-over", two)
	if code != 0 || !strings.Contains(out, "Took over "+style+" from pack one\n") {
		t.Errorf("apply = (%d, %q)", code, out)
	}
}

// fakeSession is a Hyprland socket in a runtime directory of the test's own;
// it returns the reload commands it has received.
func fakeSession(t *testing.T) func() int {
	t.Helper()
	runDir, err := os.MkdirTemp("", "kr") // a socket path must be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runDir) })
	dir := filepath.Join(runDir, "hypr", "t")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", filepath.Join(dir, ".socket.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	reloads := 0
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			raw, _ := io.ReadAll(conn)
			if strings.Contains(string(raw), "reload") {
				mu.Lock()
				reloads++
				mu.Unlock()
			}
			_, _ = io.WriteString(conn, "ok")
			_ = conn.Close()
		}
	}()
	t.Setenv("XDG_RUNTIME_DIR", runDir)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "t")
	return func() int {
		mu.Lock()
		defer mu.Unlock()
		return reloads
	}
}

func TestPackAndRollbackReloadHyprlandOnce(t *testing.T) {
	home := isolateThemeHome(t)
	reloads := fakeSession(t)
	run := func(want int, args ...string) {
		t.Helper()
		before := reloads()
		var out, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &out, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
		if got := reloads() - before; got != want {
			t.Errorf("%v reloaded Hyprland %d times, want %d", args, got, want)
		}
	}
	lua := appPack(t, "lua", map[string]string{"wm/hypr/user.d/a.lua": "-- a\n", "wm/hypr/user.d/b.lua": "-- b\n"})
	other := appPack(t, "other", map[string]string{"wm/anim.json": "{}\n", "wm/hypridle.conf": "general {}\n"})

	// Hyprland writes a config of its own when it reloads and finds none.
	run(0, "pack", "apply", "--yes", lua)
	run(0, "deploy", "rollback")

	mustWriteAppFile(t, filepath.Join(home, ".config", "hypr", "hyprland.lua"), "-- user.d\n")
	run(0, "pack", "apply", "--dry-run", lua)
	run(1, "pack", "apply", "--yes", lua)
	run(0, "pack", "apply", "--yes", other)
	run(0, "deploy", "rollback")
	run(0, "deploy", "rollback", "--dry-run")
	run(1, "deploy", "rollback")
	run(1, "pack", "apply", "--yes", lua)
	run(1, "deploy", "rollback", "--all", "--yes")
}

// A signature left over from a session that ended is not a session.
func TestPackApplyIsQuietWithoutASession(t *testing.T) {
	home := isolateThemeHome(t)
	mustWriteAppFile(t, filepath.Join(home, ".config", "hypr", "hyprland.lua"), "-- user.d\n")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "gone")
	pack := appPack(t, "lua", map[string]string{"wm/hypr/user.d/a.lua": "-- a\n"})
	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", pack); code != 0 || stderr != "" {
		t.Errorf("apply = (%d, %q), want success and no message", code, stderr)
	}
}

// A theme switch rewrites anim.json, overlay.json and the files of its
// targets. None of that is the user's edit, so undoing the pack restores what
// was there before it; an edit by hand is kept through any number of switches.
func TestRollbackAfterAThemeSwitch(t *testing.T) {
	for _, all := range []bool{false, true} {
		home := isolateThemeHome(t)
		addBaseThemes(t)
		cfg := filepath.Join(home, ".config")
		run := func(args ...string) string {
			t.Helper()
			var out, stderr bytes.Buffer
			if code := app.RunCLI(context.Background(), args, &out, &stderr); code != 0 {
				t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
			}
			return out.String()
		}
		anim := filepath.Join(cfg, "kaiki", "anim.json")
		clock := filepath.Join(cfg, "kaiki", "overlay.json")
		mustWriteAppFile(t, anim, `{"preset":"calm"}`)
		mustWriteAppFile(t, clock, `{"clock":{"enabled":false}}`)
		pack := appPack(t, "p", map[string]string{"wm/anim.json": `{"preset":"fast"}`, "wm/overlay.json": `{"clock":{"enabled":true}}`})
		run("pack", "apply", "--yes", pack)
		run("theme", "switch", "yomi")
		run("theme", "switch", "kage")
		if raw, _ := os.ReadFile(filepath.Clean(anim)); string(raw) == `{"preset":"fast"}` {
			t.Fatal("the switch did not rewrite anim.json; the test shows nothing")
		}
		args := []string{"deploy", "rollback"}
		if all {
			args = append(args, "--all", "--yes")
		}
		out := run(args...)
		for path, want := range map[string]string{anim: `{"preset":"calm"}`, clock: `{"clock":{"enabled":false}}`} {
			if raw, _ := os.ReadFile(filepath.Clean(path)); string(raw) != want {
				t.Errorf("all=%v: %s = %q, want %q\n%s", all, path, raw, want, out)
			}
		}

		run("pack", "apply", "--yes", pack)
		mustWriteAppFile(t, anim, `{"preset":"calm","by":"hand"}`)
		run("theme", "switch", "yomi")
		if out := run(args...); !strings.Contains(out, anim+" (changed since") {
			t.Errorf("all=%v: a hand edit was not kept after a switch:\n%s", all, out)
		}
	}
}

func TestRunCLIPackListNamesRenamedFiles(t *testing.T) {
	root := appPack(t, "one", map[string]string{"wm/hypr/user.d/a.lua": "a"})
	home := isolateThemeHome(t)
	if code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", root); code != 0 {
		t.Fatal(stderr)
	}
	lua := filepath.Join(home, ".config", "hypr", "user.d", "a.lua")
	if err := os.Rename(lua, lua+".off"); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := runPackCLI(t, "", false, "list"); !strings.Contains(out, "one is enabled, but switched off: ") || !strings.Contains(out, "kaiki pack enable one") {
		t.Errorf("list = %s", out)
	}
	if code, _, stderr := runPackCLI(t, "", false, "disable", "--yes", "one"); code != 0 {
		t.Fatal(stderr)
	}
	if err := os.Rename(lua+".off", lua); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := runPackCLI(t, "", false, "list"); !strings.Contains(out, "one is disabled, but in use all the same: ") || !strings.Contains(out, "kaiki pack disable one") {
		t.Errorf("list = %s", out)
	}
}
