package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// installApps puts desktop entries, by id, where XDG_DATA_HOME looks.
func installApps(t *testing.T, apps map[string]string) {
	t.Helper()
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", filepath.Join(data, "none"))
	dir := filepath.Join(data, "applications")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for id, body := range apps {
		if err := os.WriteFile(filepath.Join(dir, id+".desktop"), []byte("[Desktop Entry]\nType=Application\n"+body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// noOpenRofi puts a rofi and a pkill that finds none on the PATH and returns
// their log.
func noOpenRofi(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	fakeBin(t, bin, "qs", log, "")
	fakeBin(t, bin, "rofi", log, "")
	script := "#!/bin/sh\necho \"pkill $*\" >> '" + log + "'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "pkill"), []byte(script), 0o700); err != nil { //nolint:gosec // G306: a program must be executable.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return log
}

// The setting decides, and the mode overrides it.
func TestRunCLIUILauncher(t *testing.T) {
	_, cfgDir := settingsDaemon(t)
	log := noOpenRofi(t)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicShell)
	run := func(args ...string) string {
		t.Helper()
		mustRunCLIOK(t, slices.Concat([]string{"ui"}, args, []string{"launcher"})...)
		raw, err := os.ReadFile(log) //nolint:gosec // G304: the path is the test's own temp file.
		if err == nil {
			_ = os.Remove(log)
			return string(raw)
		}
		ev, err := sub.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		if err := json.Compact(&got, ev.Data); err != nil {
			t.Fatal(err)
		}
		return got.String()
	}
	const eyes, rofi = `{"target":"launcher","function":"toggle"}`, "pkill -x rofi\nrofi -show drun\n"
	if got := run(); got != rofi {
		t.Errorf("by default: %q, want rofi", got)
	}
	if got := run("--mode=pretty"); got != eyes {
		t.Errorf("pretty: %q, want the eyes", got)
	}
	mustRunCLIOK(t, "theme", "ui", "set", "--launcher=eyes")
	if got := run(); got != eyes {
		t.Errorf("with the setting: %q, want the eyes", got)
	}
	if got := run("--mode=fast"); got != rofi {
		t.Errorf("fast: %q, want rofi", got)
	}
}

// Without kaikid, or without a shell, rofi stands in for the eyes.
func TestRunCLIUILauncherFallsBackToRofi(t *testing.T) {
	for name, withDaemon := range map[string]bool{"no kaikid": false, "no shell": true} {
		t.Run(name, func(t *testing.T) {
			if withDaemon {
				settingsDaemon(t)
			} else {
				setupIsolatedEnv(t)
			}
			mustRunCLIOK(t, "theme", "ui", "set", "--launcher=eyes")
			log := noOpenRofi(t)
			mustRunCLIOK(t, "ui", "launcher")
			if raw, _ := os.ReadFile(log); string(raw) != "pkill -x rofi\nrofi -show drun\n" { //nolint:gosec // G304: the path is the test's own temp file.
				t.Errorf("calls = %q, want rofi", raw)
			}
			if code, _, errOut := kaikiExit("ui", "--mode=pretty", "launcher"); code != 1 || !strings.Contains(errOut, "not running") {
				t.Errorf("pretty: code %d, %q, want the reason", code, errOut)
			}
		})
	}
}

func TestRunCLIUILauncherClosesAnOpenRofi(t *testing.T) {
	setupIsolatedEnv(t)
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	fakeBin(t, bin, "pkill", log, "")
	fakeBin(t, bin, "rofi", log, "")
	t.Setenv("PATH", bin)
	mustRunCLIOK(t, "ui", "launcher")
	if raw, _ := os.ReadFile(log); string(raw) != "pkill -x rofi\n" { //nolint:gosec // G304: the path is the test's own temp file.
		t.Errorf("calls = %q, want only pkill", raw)
	}
}

func TestRunCLILauncherList(t *testing.T) {
	cfg := filepath.Join(setupIsolatedEnv(t), "config", "kaiki")
	installApps(t, map[string]string{"zed": "Name=Zed\nExec=zed\n", "browser": "Name=Browser\nExec=browser\nCategories=WebBrowser;\n"})

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"launcher", "list"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
	if f := strings.Fields(stdout.String()); !slices.Equal(f, []string{"browser", "Browser", "zed", "Zed"}) {
		t.Errorf("list = %q", stdout.String())
	}

	if err := os.MkdirAll(cfg, 0o750); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(cfg, "launcher.json")
	if err := os.WriteFile(file, []byte(`{"first": ["zed"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"launcher", "--json", "list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
	var list struct {
		Apps []struct {
			ID   string `json:"id"`
			Mark []int  `json:"mark"`
		} `json:"apps"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &list); err != nil || len(list.Apps) != 2 || list.Apps[0].ID != "zed" || len(list.Apps[0].Mark) != 11 {
		t.Errorf("list = %q, %v", stdout.String(), err)
	}

	if err := os.WriteFile(file, []byte(`{"first": `), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"launcher", "list"}, &stdout, &stderr); code != 0 || !strings.Contains(stderr.String(), file) {
		t.Errorf("a broken launcher.json: code = %d, stderr = %q, want it named", code, stderr.String())
	}
	if code := app.RunCLI(context.Background(), []string{"launcher", "nope"}, &stdout, &stderr); code != 2 {
		t.Errorf("an unknown subcommand: code = %d, want 2", code)
	}
}

func TestDaemonLauncher(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	installApps(t, map[string]string{"browser": "Name=Browser\nExec=browser %U\nCategories=WebBrowser;\n"})
	sent := startAppsFakeHypr(t, filepath.Dir(sockPath))
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()

	var list struct {
		Apps []struct {
			ID string `json:"id"`
		} `json:"apps"`
	}
	mustCall(t, c, protocol.MethodLauncherList, nil, &list)
	if len(list.Apps) != 1 || list.Apps[0].ID != "browser" {
		t.Fatalf("apps = %+v", list.Apps)
	}
	mustCall(t, c, protocol.MethodLauncherLaunch, map[string]string{"id": "browser"}, nil)
	if cmds := sent(); len(cmds) != 1 || !strings.Contains(cmds[0], "exec browser") {
		t.Errorf("sent to Hyprland: %q", cmds)
	}

	// A request cannot bring a command of its own.
	var rpcErr *protocol.RPCError
	for method, params := range map[string]any{
		protocol.MethodLauncherLaunch: map[string]string{"id": "rm -rf /", "exec": "rm -rf /"},
		protocol.MethodLauncherWindow: map[string]string{"address": "0xdead"},
	} {
		if err := c.Call(context.Background(), method, params, nil); !errors.As(err, &rpcErr) || (rpcErr.Code != protocol.CodeNotFound && rpcErr.Code != protocol.CodeInvalidParams) {
			t.Errorf("%s: err = %v, want a refusal", method, err)
		}
	}
	if cmds := sent(); len(cmds) != 1 {
		t.Errorf("sent to Hyprland after refusals: %q", cmds)
	}
}

// A kaikid that takes the call and says nothing must not hold rofi up for good.
func TestRunCLIUILauncherDoesNotWaitForAHungDaemon(t *testing.T) {
	setupIsolatedEnv(t)
	mustRunCLIOK(t, "theme", "ui", "set", "--launcher=eyes")
	log := noOpenRofi(t)
	run := os.Getenv("XDG_RUNTIME_DIR")
	if err := os.MkdirAll(run, 0o700); err != nil { //nolint:gosec // G703: the path is the test's own temp directory.
		t.Fatal(err)
	}
	var lc net.ListenConfig
	silent, err := lc.Listen(t.Context(), "unix", filepath.Join(run, "kaiki.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	mustRunCLIOK(t, "ui", "launcher")
	if raw, _ := os.ReadFile(log); string(raw) != "pkill -x rofi\nrofi -show drun\n" { //nolint:gosec // G304: the path is the test's own temp file.
		t.Errorf("calls = %q, want rofi", raw)
	}
}

// The key and the button of a new install open whichever launcher was chosen.
func TestShippedFilesOpenTheChosenLauncher(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{
		"hypr/hyprland.lua":      `local launcher = "kaiki ui launcher"`,
		"hypr/keybinds/apps.lua": `hl.bind(k.mod .. " + A", hl.dsp.exec_cmd(k.launcher)`,
		"waybar/config.jsonc":    `"on-click": "kaiki ui launcher"`,
	} {
		raw, err := os.ReadFile(filepath.Join("../../configs/defaults", file)) //nolint:gosec // G304: files of this repository.
		if err != nil || !strings.Contains(string(raw), want) {
			t.Errorf("%s (%v) lacks %s", file, err, want)
		}
	}
}

// Files from before the eyes open rofi themselves, and only their owner may change them.
func TestDesktopNamesTheFilesThatStillOpenRofi(t *testing.T) {
	setupIsolatedEnv(t)
	root := os.Getenv("XDG_CONFIG_HOME")
	for file, text := range map[string]string{
		"hypr/hyprland.lua":   "local launcher = \"pkill rofi || rofi -show drun\"\n",
		"hypr/user.lua":       "  -- rofi -show drun\n",
		"waybar/config.jsonc": "  // \"on-click\": \"rofi -show drun\"\n  \"on-click\": \"kaiki ui launcher\"\n",
	} {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil { //nolint:gosec // G703: the path is the test's own temp directory.
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil { //nolint:gosec // G703: the path is the test's own temp directory.
			t.Fatal(err)
		}
	}
	if _, out, _ := kaikiExit("desktop", "status"); strings.Contains(out, "Still opens rofi") {
		t.Errorf("with rofi chosen: %s", out)
	}
	want := "Still opens rofi: " + filepath.Join(root, "hypr/hyprland.lua") + ". "
	if _, out, _ := kaikiExit("theme", "ui", "set", "--launcher=eyes"); !strings.Contains(out, want) {
		t.Errorf("output = %s, want %q", out, want)
	}
}

// An animations.lua from before the launcher's windows has no rules for them, and Hyprland
// would tile them. kaikid renews it as it starts, without waiting for a theme switch.
func TestKaikidRenewsTheWindowRulesOfTheLauncher(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	lua := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "kaiki", "animations.lua")
	if err := os.MkdirAll(filepath.Dir(lua), 0o750); err != nil { //nolint:gosec // G703: the path is the test's own temp directory.
		t.Fatal(err)
	}
	if err := os.WriteFile(lua, []byte("-- old\n"), 0o600); err != nil { //nolint:gosec // G703: the path is the test's own temp file.
		t.Fatal(err)
	}
	cancel, done := startTestDaemon(t, sockPath)
	defer func() { cancel(); <-done }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		raw, err := os.ReadFile(lua) //nolint:gosec // G304: the path is the test's own temp file.
		if err == nil && strings.Contains(string(raw), `"kaiki-launcher-veil"`) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("animations.lua (%v) was not renewed: %.80s", err, raw)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
