package menu_test

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func listKeybinds(t *testing.T, binds []hypripc.Bind, query string) []menu.KeybindEntry {
	t.Helper()
	entries, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "", query)
	if err != nil {
		t.Fatalf("Keybinds(%q): %v", query, err)
	}
	return entries
}

func rowLabels(entries []menu.KeybindEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Keys+" "+e.Action)
	}
	return out
}

func wantRows(t *testing.T, entries []menu.KeybindEntry, want ...string) {
	t.Helper()
	if got := rowLabels(entries); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestKeybindsSecondBindOnAKeyIsListed(t *testing.T) {
	t.Parallel()

	quit := described(luaBind(64, "Q", "close", 1), "[Windows] Close window")
	repeat := quit
	repeat.Arg = "9"
	hold := described(luaBind(64, "K", "exec_cmd", 4), "[Apps] Krita settings")
	hold.LongPress = true
	entries := listKeybinds(t, []hypripc.Bind{
		quit,
		repeat,
		described(luaBind(64, "K", "exec_cmd", 3), "[Apps] Krita"),
		hold,
		described(luaBind(64, "Q", "exec_cmd", 2), "[Pack] Also quits the bar"),
	}, "")
	wantRows(t, entries,
		"SUPER+Q Close window", "SUPER+K Krita", "SUPER+K Krita settings", "SUPER+Q Also quits the bar")
	for i, want := range []bool{true, false, false, true} {
		if entries[i].AlsoBound != want {
			t.Errorf("%s %s: also bound = %t, want %t", entries[i].Keys, entries[i].Action, entries[i].AlsoBound, want)
		}
	}
	if entries[2].Trigger != "hold" {
		t.Errorf("trigger = %q, want hold", entries[2].Trigger)
	}
}

func TestKeybindsHiddenCommandBorrowsNothingFromTheCatalog(t *testing.T) {
	t.Parallel()

	for _, e := range listKeybinds(t, []hypripc.Bind{
		luaBind(64, "E", "exec_cmd", 1),
		luaBind(64, "V", "exec_cmd", 2),
		described(luaBind(64, "RETURN", "exec_cmd", 3), "Second terminal"),
	}, "") {
		if e.Command != "" {
			t.Errorf("%s would run %q, which is not the user's command", e.Keys, e.Command)
		}
		want := "Runs a command (no description)"
		if e.Keys == "SUPER+RETURN" {
			want = "Second terminal"
		}
		if e.Action != want {
			t.Errorf("%s = %q, want %q", e.Keys, e.Action, want)
		}
	}
}

func searchBinds() []hypripc.Bind {
	return []hypripc.Bind{
		described(luaBind(64, "E", "exec_cmd", 1), "[Apps] Text editor"),
		described(luaBind(64, "N", "exec_cmd", 2), "[System] Notification center"),
		described(luaBind(64, "RETURN", "exec_cmd", 3), "[Apps] Terminal"),
		described(luaBind(65, "T", "exec_cmd", 4), "[Kaiki] Theme switcher"),
		described(luaBind(64, "slash", "exec_cmd", 5), "[Kaiki] Keybinds"),
		described(luaBind(64, "mouse:272", "drag", 6), "[Windows] Move window"),
		described(luaBind(64, "mouse_down", "focus", 7), "[Workspaces] Next workspace"),
		described(luaBind(64, "left", "focus", 8), "[Windows] Focus left"),
		described(luaBind(64, "P", "exec_cmd", 9), "[Screenshots] Screenshot of an area"),
		described(luaBind(0, "XF86AudioRaiseVolume", "exec_cmd", 10), "[Media] Volume up"),
		described(luaBind(64, "1", "focus", 11), "[Workspaces] Switch to workspace 1"),
		described(luaBind(64, "2", "focus", 12), "[Workspaces] Switch to workspace 2"),
	}
}

func TestKeybindsSearchFindsWhatPeopleType(t *testing.T) {
	t.Parallel()

	const theme = "SUPER+SHIFT+T Theme switcher"
	for query, want := range map[string][]string{
		"shift t":     {theme},
		"t+shift":     {theme},
		"SUPER+t":     {theme},
		"t":           {theme},
		"win t":       {theme},
		"еру":         {theme}, // "the" typed with the Russian layout on
		"super е":     {theme},
		"enter":       {"SUPER+RETURN Terminal", "SUPER+N Notification center"},
		"return":      {"SUPER+RETURN Terminal"},
		"/":           {"SUPER+SLASH Keybinds"},
		"super+/":     {"SUPER+SLASH Keybinds"},
		"lmb":         {"SUPER+MOUSE:272 Move window"},
		"wheel":       {"SUPER+MOUSE_DOWN Next workspace"},
		"←":           {"SUPER+LEFT Focus left"},
		"shot":        {"SUPER+P Screenshot of an area"},
		"screenshots": {"SUPER+P Screenshot of an area"},
		"2":           {"SUPER+1-2 Switch to workspace 1-2"},
		"volume":      {"XF86AUDIORAISEVOLUME Volume up"},
		"exec":        {},
		"zzz":         {},
	} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()
			wantRows(t, listKeybinds(t, searchBinds(), query), want...)
		})
	}
}

func TestKeybindsCapsAreDisplayNames(t *testing.T) {
	t.Parallel()

	release := described(luaBind(64, "SUPER_L", "exec_cmd", 1), "Launcher")
	release.Release = true
	anyKey := described(luaBind(0, "", "submap", 2), "Leave")
	anyKey.CatchAll, anyKey.Submap = true, "resize"
	entries := listKeybinds(t, []hypripc.Bind{
		described(luaBind(77, "Return", "exec_cmd", 3), "A"),
		described(luaBind(64, "mouse_down", "focus", 4), "B"),
		described(luaBind(32, "H", "exec_cmd", 5), "C"),
		described(luaBind(0, "H", "exec_cmd", 6), "D"),
		described(luaBind(65, "XF86AudioMute", "exec_cmd", 7), "E"),
		described(luaBind(64, "XF86Launch1", "exec_cmd", 8), "F"),
		release,
		anyKey,
	}, "")
	got := make(map[string]string)
	for _, e := range entries {
		got[e.Action] = fmt.Sprintf("%q %s", e.Caps, e.Trigger)
	}
	for action, want := range map[string]string{
		"A":        `["SUPER" "ALT" "CTRL" "SHIFT" "Enter"] `,
		"B":        `["SUPER" "Wheel ↓"] `,
		"C":        `["MOD3" "H"] `,
		"D":        `["H"] `,
		"E":        `["SUPER" "SHIFT" "Mute"] `,
		"F":        `["SUPER" "Launch 1"] `,
		"Launcher": `["SUPER"] release`,
		"Leave":    `["Any key"] `,
	} {
		if got[action] != want {
			t.Errorf("%s = %s, want %s", action, got[action], want)
		}
	}
}

func TestKeybindsSubmapHasItsOwnGroupAndKeepsTheGlobalBind(t *testing.T) {
	t.Parallel()

	inSubmap := described(luaBind(64, "Q", "resize", 2), "[Windows] Shrink")
	inSubmap.Submap = "resize"
	entries := listKeybinds(t, []hypripc.Bind{
		inSubmap,
		described(luaBind(64, "Q", "close", 1), "[Windows] Close window"),
	}, "")
	wantRows(t, entries, "SUPER+Q Shrink", "SUPER+Q Close window")
	if e := entries[0]; e.Group != "In resize mode" || e.Submap != "resize" || e.AlsoBound {
		t.Errorf("submap row = %+v", e)
	}
	if e := entries[1]; e.Group != "Windows" || e.AlsoBound {
		t.Errorf("global row = %+v", e)
	}
}

func TestKeybindsWithoutAKeyNameDoNotSwallowEachOther(t *testing.T) {
	t.Parallel()

	entries := listKeybinds(t, []hypripc.Bind{
		described(luaBind(64, "", "focus", 1), "First"),
		described(luaBind(64, "", "focus", 2), "Second"),
	}, "")
	wantRows(t, entries, "SUPER First", "SUPER Second")
	if entries[0].AlsoBound {
		t.Error("two unknown keys are reported as one key")
	}
}

func TestKeybindsDigitRowsKeepTheAuthorsText(t *testing.T) {
	t.Parallel()

	var binds []hypripc.Bind
	for i := 1; i <= 10; i++ {
		binds = append(binds, described(luaBind(68, strconv.Itoa(i%10), "focus", i), fmt.Sprintf("Switch to workspace %d", i+10)))
	}
	for i := 1; i <= 3; i++ {
		binds = append(binds, described(luaBind(72, strconv.Itoa(i), "focus", 20+i), fmt.Sprintf("[Monitors] Focus monitor %d", i)))
	}
	for _, i := range []int{1, 2, 3, 5} {
		binds = append(binds, luaBind(65, strconv.Itoa(i), "move", 30+i))
	}
	binds = append(binds,
		described(luaBind(64, "1", "focus", 40), "Mail"),
		described(luaBind(64, "2", "focus", 41), "Browser"),
		described(luaBind(72, "1", "exec_cmd", 42), "[Monitors] Pack bar"),
	)
	entries := listKeybinds(t, binds, "")
	wantRows(t, entries,
		"SUPER+CTRL+1-0 Switch to workspace 11-20",
		"SUPER+SHIFT+1-3 Move window to workspace (1-3)",
		"SUPER+SHIFT+5 Move window to workspace 5",
		"SUPER+1 Mail", "SUPER+2 Browser",
		"SUPER+ALT+1-3 Focus monitor 1-3",
		"SUPER+ALT+1 Pack bar")
	if entries[5].AlsoBound || !entries[6].AlsoBound {
		t.Errorf("also bound: range %t (want false), extra bind %t (want true)", entries[5].AlsoBound, entries[6].AlsoBound)
	}
}

func TestKeybindsGroupIsListedOnce(t *testing.T) {
	t.Parallel()

	entries := listKeybinds(t, []hypripc.Bind{
		described(luaBind(64, "A", "exec_cmd", 1), "[Apps] One"),
		described(luaBind(64, "B", "exec_cmd", 2), "[Windows] Two"),
		described(luaBind(64, "C", "exec_cmd", 3), "[apps] Three"),
	}, "")
	wantRows(t, entries, "SUPER+A One", "SUPER+C Three", "SUPER+B Two")
	if entries[1].Group != "Apps" {
		t.Errorf("group = %q, want the first spelling, Apps", entries[1].Group)
	}
}

func TestKeybindsPlainMediaKeysOnlyInSearch(t *testing.T) {
	t.Parallel()

	binds := []hypripc.Bind{
		described(luaBind(0, "XF86AudioMute", "exec_cmd", 1), "[Media] Mute"),
		described(luaBind(65, "XF86AudioMute", "exec_cmd", 2), "[Media] Mute microphone"),
	}
	wantRows(t, listKeybinds(t, binds, ""), "SUPER+SHIFT+XF86AUDIOMUTE Mute microphone")
	if got := listKeybinds(t, binds, "mute"); len(got) != 2 {
		t.Errorf("search = %q, want both", rowLabels(got))
	}
}
