package anim_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// raceHypr is Hyprland at login: animations.lua loads the plugin between
// kaiki's look at the list and kaiki's own load, which is then refused.
type raceHypr struct{ fakeHypr }

func (r *raceHypr) PluginLoad(ctx context.Context, path string) error {
	r.plugins = []hypripc.PluginInfo{{Name: "hyprimate"}}
	return r.fakeHypr.PluginLoad(ctx, path)
}

func TestApplyKeepsHyprimateLoadedBySomeoneElse(t *testing.T) {
	t.Parallel()

	hypr := &raceHypr{fakeHypr{
		version: hypripc.VersionInfo{Tag: "v0.57.2", Commit: "abc1234567890"},
		loadErr: errFakeHypr,
	}}
	notifier := &fakeNotifier{}
	svc := anim.New(anim.Deps{
		HomeDir:        t.TempDir(),
		WaylandDisplay: "wayland-1",
		Hypr:           hypr,
		Notifier:       notifier,
	})
	seedValidHyprimate(t, svc, []byte("elf-v057"))

	rep, err := svc.Apply(context.Background(), anim.ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if rep.Resolution.EffectiveEngine != anim.EngineHyprimate || rep.Resolution.Fallback || rep.Notified {
		t.Errorf("a plugin that is loaded was taken for a failed one: %+v", rep)
	}
	if got := strings.Join(hypr.ops, " "); got != "reload load reload" {
		t.Errorf("IPC order = %q; the reload after the load applies the plugin's settings", got)
	}
	lua, err := os.ReadFile(svc.OutputLuaPath())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lua), "hyprimate_loaded") {
		t.Error("animations.lua lost hyprimate's settings")
	}
}

// loginCommand is the shell command animations.lua runs at login, without the
// "sh -c" around it.
func loginCommand(t *testing.T) string {
	t.Helper()
	lua := anim.RenderAnimationsLua(anim.DefaultConfig(), anim.Resolution{
		EffectiveEngine: anim.EngineHyprimate, SOPath: "/x/hyprimate.so",
	})
	_, rest, ok := strings.Cut(lua, `hl.exec_cmd("sh -c '`)
	cmd, _, ok2 := strings.Cut(rest, `' _ '"`)
	if !ok || !ok2 {
		t.Fatalf("no login command in animations.lua:\n%s", lua)
	}
	return strings.ReplaceAll(cmd, `\"`, `"`)
}

func TestLoginLoaderAppliesSettingsWhenKaikiWasFirst(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, load, list, want string }{
		{"loads it itself", "ok", "Plugin hyprimate by :", "reload"},
		{"kaiki was first", "Cannot load a plugin twice!", "Plugin hyprimate by :", "reload"},
		{"a real failure", "version mismatch", "no plugins loaded", "notify"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			log := filepath.Join(dir, "log")
			script := func(name, body string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o700); err != nil { //nolint:gosec // G306: a fake program must be executable
					t.Fatal(err)
				}
			}
			script("hyprctl", `case "$1 $2" in
"plugin load") echo "`+tc.load+`" ;;
"plugin list") echo "`+tc.list+`" ;;
"reload "*) echo reload >>"`+log+`" ;;
esac
`)
			script("notify-send", `echo notify >>"`+log+`"`+"\n")

			cmd := exec.CommandContext(t.Context(), "sh", "-c", loginCommand(t), "_", "/x/hyprimate.so") //nolint:gosec // G204: the command KaikiDE itself generates
			cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin"}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("login command: %v\n%s", err, out)
			}
			got, err := os.ReadFile(log) //nolint:gosec // test-owned temp path
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(got)) != tc.want {
				t.Errorf("did %q, want %q", strings.TrimSpace(string(got)), tc.want)
			}
		})
	}
}
