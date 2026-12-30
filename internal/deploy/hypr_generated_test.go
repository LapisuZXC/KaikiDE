package deploy_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

// calendarCommands says which commands of a config file only call the
// calendar. feature.Part.Runs and the generated Lua are both held to it.
func calendarCommands() map[string]bool {
	return map[string]bool{
		"kaiki ui calendar":                       true,
		"~/.local/bin/kaiki ui calendar":          true,
		"$HOME/.local/bin/kaiki ui calendar":      true,
		"kaiki  ui --mode=pretty calendar":        true,
		"kaiki ui settings calendar":              true,
		"kaiki pomodoro toggle":                   true,
		"kaiki calendar open":                     true,
		"kaiki tui pomodoro":                      true,
		"uwsm app -- kaiki ui calendar":           true,
		"uwsm-app -- kaiki ui calendar":           true,
		"kaiki ui settings":                       false,
		"kaiki ui settings clock":                 false,
		"kaiki ui theme":                          false,
		"kaiki":                                   false,
		"kaiki ui":                                false,
		"kaiki ui calendars":                      false,
		"kaiki waybar pomodoro":                   false,
		"notify-send kaiki ui calendar":           false,
		"kaiki-extra ui calendar":                 false,
		"kitty -e kaiki tui calendar":             false,
		"kaiki pomodoro toggle && notify-send hi": false,
		"kaiki pomodoro toggle; playerctl pause":  false,
		"sh -c 'kaiki ui calendar'":               false,
		"notify-send \"$(kaiki calendar day)\"":   false,
		"":                                        false,
	}
}

func TestRunsFollowsTheCommandTable(t *testing.T) {
	t.Parallel()
	part, _ := feature.ByID(feature.Calendar)
	for command, want := range calendarCommands() {
		if got := part.Runs(command); got != want {
			t.Errorf("Runs(%q) = %v, want %v", command, got, want)
		}
	}
}

// fakeHL stands in for Hyprland: it records the commands that got a key.
const fakeHL = `
bound = {}
hl = { dsp = {}, on = function() end, config = function() end }
hl.dsp.exec_cmd = function(command, rules) return { command = command, rules = rules } end
hl.dsp.window = function() return { command = "window" } end
hl.bind = function(keys, d, opts)
	bound[#bound + 1] = keys .. "=" .. (d.command or "fn") .. (opts and opts.description or "")
	return { remove = function() return "real" end }
end
`

func runLua(t *testing.T, script string) string {
	t.Helper()
	bin, err := exec.LookPath("lua")
	if err != nil {
		t.Skip("lua is not installed")
	}
	cmd := exec.CommandContext(t.Context(), bin, "-") // #nosec G204 -- lua from PATH, in a test
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("lua: %v\n%s", err, out)
	}
	return string(out)
}

// hyprFor deploys into an empty home with these parts off and returns the
// service, the choices and the generated Hyprland file.
func hyprFor(t *testing.T, off ...feature.ID) (*deploy.Service, feature.Store, string) {
	t.Helper()
	home := t.TempDir()
	cfg, state := filepath.Join(home, ".config"), filepath.Join(home, ".local", "state", "kaiki")
	store := feature.NewStore(filepath.Join(cfg, "kaiki"), state)
	for _, id := range off {
		if _, err := store.Set(id, false); err != nil {
			t.Fatal(err)
		}
	}
	svc := deploy.New(deploy.Deps{HomeDir: home, ConfigDir: cfg, StateDir: state, DataDir: filepath.Join(home, ".local", "share", "kaiki")})
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	return svc, store, filepath.Join(cfg, "kaiki", "generated", "hypr-kaiki.lua")
}

func TestBindsOfAnOffPartAreSkippedByCommand(t *testing.T) {
	t.Parallel()
	_, _, path := hyprFor(t, feature.Calendar)
	var script strings.Builder
	script.WriteString(fakeHL + readStr(t, path))
	for command := range calendarCommands() {
		fmt.Fprintf(&script, "hl.bind(%q, hl.dsp.exec_cmd(%q))\n", "K", command)
	}
	script.WriteString(`
local kept = hl.bind("W", hl.dsp.window(), { description = "[x]" })
assert(kept.remove() == "real", "a bind that stays is not the real one")
assert(hl.dsp.exec_cmd("kaiki ui theme", { float = true }).rules.float, "the rules of a command got lost")
local skipped = hl.bind("S", hl.dsp.exec_cmd("kaiki ui calendar"))
skipped:set_enabled(false); skipped:remove()
for _, b in ipairs(bound) do print(b) end
`)
	out := runLua(t, script.String())
	for command, off := range calendarCommands() {
		if got := strings.Contains(out, "K="+command+"\n"); got == off {
			t.Errorf("bind to %q: bound = %v while it is off = %v", command, got, off)
		}
	}
	if !strings.Contains(out, "W=window[x]") || strings.Contains(out, "S=") {
		t.Errorf("bound:\n%s", out)
	}
}

// A Lua state that outlives a reload runs the file again, first with the part
// still off and then with it on.
func TestLoadingTheFileAgainNeitherStacksNorSticks(t *testing.T) {
	t.Parallel()
	svc, store, path := hyprFor(t, feature.Calendar)
	off := readStr(t, path)
	if _, err := store.Set(feature.Calendar, true); err != nil {
		t.Fatal(err)
	}
	if changed, err := svc.SyncHypr(); err != nil || !changed {
		t.Fatalf("SyncHypr = %v, %v", changed, err)
	}
	if changed, err := svc.SyncHypr(); err != nil || changed {
		t.Errorf("a second SyncHypr = %v, %v", changed, err)
	}
	wrap := func(lua string) string { return "do\n" + lua + "\nend\n" }
	out := runLua(t, fakeHL+"local bind = hl.bind\n"+wrap(off)+wrap(off)+wrap(readStr(t, path))+`
assert(hl.bind == bind, "hl.bind is still wrapped")
hl.bind("C", hl.dsp.exec_cmd("kaiki ui calendar"))
print(#bound, bound[1])`)
	if !strings.Contains(out, "C=kaiki ui calendar") {
		t.Errorf("after on: %s", out)
	}
}

func TestRollbackKeepsTheChoiceInTheHyprlandFile(t *testing.T) {
	t.Parallel()
	svc, store, path := hyprFor(t)
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Set(feature.Calendar, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncHypr(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readStr(t, path), `{ "ui", "calendar" }`) {
		t.Error("the rollback brought the binds of an off part back")
	}
	// Undoing every run takes the file away, though it was written since.
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{All: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("rollback --all left the file: %v", err)
	}
	if changed, err := svc.SyncHypr(); err != nil || changed {
		t.Errorf("SyncHypr without a deploy = %v, %v", changed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("SyncHypr made the file: %v", err)
	}
}

// The real functions of the installed Hyprland take the filter: it can wrap
// them, tell the dispatchers apart and hand real binds through.
func TestHyprlandAcceptsTheBindFilter(t *testing.T) {
	t.Parallel()
	bin, err := exec.LookPath("Hyprland")
	if err != nil {
		t.Skip("Hyprland is not installed")
	}
	_, _, path := hyprFor(t, feature.Calendar, feature.Clipboard)
	conf := filepath.Join(t.TempDir(), "hyprland.lua")
	script := readStr(t, path) + `
local off = hl.bind("SUPER + F1", hl.dsp.exec_cmd("~/.local/bin/kaiki ui calendar"), { description = "x" })
local on = hl.bind("SUPER + F2", hl.dsp.exec_cmd("kaiki ui theme"), { description = "x" })
hl.bind("SUPER + F3", function() end)
hl.bind("SUPER + F4", hl.dsp.window.close())
hl.on("hyprland.start", function() hl.exec_cmd("wl-paste --watch cliphist store") end)
if type(off) ~= "table" then error("the bind of an off part was made") end
if on == nil or type(on) == "table" then error("the bind of the rest was not") end
`
	if err := os.WriteFile(conf, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), bin, "--verify-config", "-c", conf) // #nosec G204 -- Hyprland from PATH, in a test
	run := t.TempDir()
	cmd.Env = []string{"PATH=/usr/bin", "HOME=" + run, "XDG_RUNTIME_DIR=" + run}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "config ok") {
		t.Errorf("Hyprland --verify-config: %v\n%s", err, out)
	}
}

// A pack may put the click of its plugin on a key too. The key is free while
// the plugin is off, and other plugins keep theirs.
func TestBindsOfAnOffPluginAreSkipped(t *testing.T) {
	t.Parallel()
	svc, _, path := hyprFor(t)
	plugins := plugin.NewStore(filepath.Dir(filepath.Dir(path)))
	binds := `
hl.bind("A", hl.dsp.exec_cmd("kaiki plugin run ocr last"))
hl.bind("B", hl.dsp.exec_cmd("kaiki plugin run ocr-two last"))
hl.bind("C", hl.dsp.exec_cmd("kaiki ui plugin:ocr"))
hl.bind("D", hl.dsp.exec_cmd("kaiki ui plugin:ocr-two"))
for _, b in ipairs(bound) do print(b) end
`
	if err := plugins.Switch(nil, []string{"ocr"}); err != nil {
		t.Fatal(err)
	}
	if changed, err := svc.SyncHypr(); err != nil || !changed {
		t.Fatalf("SyncHypr = %v, %v", changed, err)
	}
	if out := runLua(t, fakeHL+readStr(t, path)+binds); strings.Contains(out, "A=") || !strings.Contains(out, "B=") || strings.Contains(out, "C=") || !strings.Contains(out, "D=") {
		t.Errorf("off: bound\n%s", out)
	}
	if err := plugins.Switch([]string{"ocr"}, nil); err != nil {
		t.Fatal(err)
	}
	if changed, err := svc.SyncHypr(); err != nil || !changed {
		t.Fatalf("SyncHypr = %v, %v", changed, err)
	}
	if out := runLua(t, fakeHL+readStr(t, path)+binds); !strings.Contains(out, "A=") {
		t.Errorf("on again: bound\n%s", out)
	}
}

// The recorders stand in the user's own hyprland.lua, which no deploy rewrites.
func TestTheSessionStartsNoRecorderOfAnOffClipboard(t *testing.T) {
	t.Parallel()
	commands := map[string]bool{ // whether it starts while the clipboard is off
		"wl-paste --type text --watch cliphist store":      false,
		"/usr/bin/wl-paste -w cliphist -max-items 9 store": false,
		"uwsm app -- wl-paste --watch cliphist store":      false,
		"wl-paste --watch my-recorder store":               true,
		"wl-paste --watch sh -c 'cliphist store'":          false,
		"wl-paste --watch cliphist list":                   true,
		"waybar":                                           true,
		"kaiki menu clip":                                  true,
		"sleep 1; waybar":                                  true,
	}
	const starts = `
started = {}
hl.exec_cmd = function(command) started[#started + 1] = command end
`
	svc, store, path := hyprFor(t, feature.Clipboard)
	var use strings.Builder
	for command := range commands {
		fmt.Fprintf(&use, "hl.exec_cmd(%q)\n", command)
	}
	use.WriteString("for _, c in ipairs(started) do print('=' .. c .. '=') end\nstarted = {}\nprint('--')\n")
	off := readStr(t, path)
	if _, err := store.Set(feature.Clipboard, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncHypr(); err != nil {
		t.Fatal(err)
	}
	on := readStr(t, path)
	// Off twice, as after a reload, then on in the same Lua state.
	out := strings.Split(runLua(t, fakeHL+starts+off+off+use.String()+"do\n"+on+"end\n"+use.String()), "--\n")
	for command, stays := range commands {
		line := "=" + command + "=\n"
		if strings.Contains(out[0], line) != stays {
			t.Errorf("%q while off: started = %v", command, !stays)
		}
		if !strings.Contains(out[1], line) {
			t.Errorf("%q does not start once the clipboard is on", command)
		}
	}
}
