package menu_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// Hyprland's Lua config reports every bind as `HL.Dispatcher(<name>)` with an opaque
// Lua reference id as the arg, exactly as captured from `hyprctl -j binds` on 0.57.
func luaBind(modmask int, key, name string, ref int) hypripc.Bind {
	return hypripc.Bind{Modmask: modmask, Key: key, Dispatcher: "HL.Dispatcher(" + name + ")", Arg: strconv.Itoa(ref)}
}

func keybindsByKeys(t *testing.T, binds []hypripc.Bind) map[string]menu.KeybindEntry {
	t.Helper()
	all, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "all", "")
	if err != nil {
		t.Fatalf("Keybinds(all): %v", err)
	}
	byKeys := make(map[string]menu.KeybindEntry, len(all))
	for _, entry := range all {
		if strings.Contains(entry.Action, "HL.Dispatcher") {
			t.Errorf("%s action leaks raw Lua dispatcher: %+v", entry.Keys, entry)
		}
		if _, err := strconv.Atoi(entry.Command); err == nil {
			t.Errorf("%s command is an opaque Lua ref: %+v", entry.Keys, entry)
		}
		byKeys[entry.Keys] = entry
	}
	return byKeys
}

func TestKeybindsLuaBindsWithoutDescription(t *testing.T) {
	t.Parallel()

	binds := []hypripc.Bind{
		luaBind(64, "Q", "close", 13),
		luaBind(64, "V", "float", 25),
		luaBind(64, "E", "exec_cmd", 22),
		luaBind(65, "T", "exec_cmd", 46),
		luaBind(64, "T", "exec_cmd", 10),
		luaBind(64, "left", "focus", 70),
		luaBind(64, "mouse_down", "focus", 148),
		luaBind(64, "mouse_up", "focus", 151),
		luaBind(64, "S", "toggle_special", 142),
		luaBind(64, "Z", "drag", 154),
		luaBind(64, "X", "resize", 157),
		luaBind(0, "XF86AudioMute", "exec_cmd", 172),
	}
	for i := range 10 {
		key := strconv.Itoa((i + 1) % 10)
		binds = append(binds, luaBind(64, key, "focus", 82+i*6), luaBind(65, key, "move", 85+i*6))
	}
	byKeys := keybindsByKeys(t, binds)

	want := []struct{ keys, action, category, source string }{
		{"SUPER+Q", "Close active window", "windows", "merged"},
		{"SUPER+V", "Toggle floating window", "windows", "merged"},
		{"SUPER+E", "File manager (thunar)", "apps", "merged"},
		{"SUPER+SHIFT+T", "Theme switcher", "configuration", "merged"},
		{"SUPER+T", "Run command", "apps", "live"},
		{"SUPER+LEFT", "Focus left", "windows", "live"},
		{"SUPER+MOUSE_DOWN", "Next workspace", "windows", "live"},
		{"SUPER+MOUSE_UP", "Previous workspace", "windows", "live"},
		{"SUPER+S", "Toggle scratchpad", "windows", "live"},
		{"SUPER+Z", "Move window", "windows", "live"},
		{"SUPER+X", "Resize window", "windows", "live"},
		{"SUPER+1-0", "Switch workspace (1-10)", "windows", "live"},
		{"SUPER+SHIFT+1-0", "Move window to workspace (1-10)", "windows", "live"},
	}
	for _, w := range want {
		e, ok := byKeys[w.keys]
		if !ok {
			t.Errorf("%s missing", w.keys)
			continue
		}
		if e.Action != w.action || e.Category != w.category || e.Source != w.source {
			t.Errorf("%s = %+v, want action %q category %q source %q", w.keys, e, w.action, w.category, w.source)
		}
	}
	if e := byKeys["SUPER+T"]; e.Command != "" {
		t.Errorf("SUPER+T command = %q, want empty (Lua hides it)", e.Command)
	}
	for _, absent := range []string{"XF86AUDIOMUTE", "SUPER+1", "SUPER+SHIFT+0"} {
		if e, ok := byKeys[absent]; ok {
			t.Errorf("unexpected %s: %+v", absent, e)
		}
	}
}

func TestKeybindsDescriptionWins(t *testing.T) {
	t.Parallel()

	withDesc := func(b hypripc.Bind, desc string) hypripc.Bind {
		b.Description = desc
		return b
	}
	byKeys := keybindsByKeys(t, []hypripc.Bind{
		withDesc(luaBind(64, "K", "exec_cmd", 40), "Krita"),
		withDesc(luaBind(65, "T", "exec_cmd", 46), "Pick a theme"),
		withDesc(luaBind(64, "E", "exec_cmd", 22), "Files (thunar)"),
		withDesc(luaBind(64, "M", "exec_cmd", 16), "Power menu"),
		withDesc(luaBind(64, "Q", "close", 13), "Kill window"),
		{Modmask: 64, Key: "b", Dispatcher: "exec", Arg: "firefox", Description: "Web browser"},
	})

	want := []struct{ keys, action, category string }{
		{"SUPER+K", "Krita", "apps"},
		{"SUPER+SHIFT+T", "Pick a theme", "configuration"},
		{"SUPER+E", "Files (thunar)", "apps"},
		{"SUPER+Q", "Kill window", "windows"},
		{"SUPER+B", "Web browser", "apps"},
	}
	for _, w := range want {
		if e := byKeys[w.keys]; e.Action != w.action || e.Category != w.category {
			t.Errorf("%s = %+v, want action %q category %q", w.keys, e, w.action, w.category)
		}
	}
	if e := byKeys["SUPER+B"]; e.Command != "firefox" {
		t.Errorf("SUPER+B command = %q, want firefox", e.Command)
	}
	if e, ok := byKeys["SUPER+M"]; ok {
		t.Errorf("power bind must stay excluded by its description: %+v", e)
	}
}

func TestKeybindsHideCatalogCombosNotBoundLive(t *testing.T) {
	t.Parallel()

	byKeys := keybindsByKeys(t, []hypripc.Bind{
		luaBind(64, "T", "exec_cmd", 10),
		luaBind(64, "E", "exec_cmd", 22),
	})
	for _, absent := range []string{"SUPER+RETURN", "SUPER+D", "SUPER+SHIFT+C"} {
		if e, ok := byKeys[absent]; ok {
			t.Errorf("catalog combo %s is not bound live but shown: %+v", absent, e)
		}
	}
	if e := byKeys["SUPER+E"]; e.Action != "File manager (thunar)" {
		t.Errorf("SUPER+E = %+v, want catalog label kept for a bound combo", e)
	}
}

func TestKeybindsFollowConfigOrder(t *testing.T) {
	t.Parallel()

	binds := []hypripc.Bind{
		luaBind(64, "T", "exec_cmd", 10),
		luaBind(64, "E", "exec_cmd", 22),
		luaBind(64, "Q", "close", 13),
		luaBind(65, "T", "exec_cmd", 46),
	}
	for i := range 10 {
		key := strconv.Itoa((i + 1) % 10)
		binds = append(binds, luaBind(64, key, "focus", 82+i*6), luaBind(65, key, "move", 85+i*6))
	}
	binds = append(binds, luaBind(64, "left", "focus", 70))

	entries, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "all", "")
	if err != nil {
		t.Fatalf("Keybinds(all): %v", err)
	}
	got := make([]string, 0, len(entries))
	for _, e := range entries {
		got = append(got, e.Keys)
	}
	want := []string{"SUPER+T", "SUPER+E", "SUPER+Q", "SUPER+SHIFT+T", "SUPER+1-0", "SUPER+SHIFT+1-0", "SUPER+LEFT"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("order = %v, want config order %v", got, want)
	}
}
