package menu_test

import (
	"context"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func described(b hypripc.Bind, desc string) hypripc.Bind {
	b.Description = desc
	return b
}

func TestKeybindsGroupsFromDescriptionPrefix(t *testing.T) {
	t.Parallel()

	binds := []hypripc.Bind{
		described(luaBind(64, "T", "exec_cmd", 10), "[Apps] Terminal (kitty)"),
		described(luaBind(64, "N", "exec_cmd", 67), "[System|Notifications] Notification center"),
		described(luaBind(65, "T", "exec_cmd", 46), "  [ Kaiki ]   Theme switcher"),
		described(luaBind(64, "K", "exec_cmd", 40), "[Apps Krita"),
		described(luaBind(64, "Q", "close", 13), "Close active window"),
		luaBind(64, "V", "float", 25),
		described(luaBind(64, "O", "exec_cmd", 43), "[Hidden] Obsidian"),
		described(luaBind(64, "B", "exec_cmd", 44), "[] Browser"),
	}
	for i := range 10 {
		key := string(rune('0' + (i+1)%10))
		binds = append(binds, described(luaBind(64, key, "focus", 82+i*6), "[Workspaces] Switch workspace"))
	}

	entries, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "all", "")
	if err != nil {
		t.Fatalf("Keybinds(all): %v", err)
	}
	type row struct{ keys, group, subgroup, action, category string }
	want := []row{
		{"SUPER+T", "Apps", "", "Terminal (kitty)", "apps"},
		{"SUPER+K", "Apps", "", "[Apps Krita", "apps"},
		{"SUPER+B", "Apps", "", "Browser", "apps"},
		{"SUPER+N", "System", "Notifications", "Notification center", "apps"},
		{"SUPER+SHIFT+T", "Kaiki", "", "Theme switcher", "configuration"},
		{"SUPER+Q", "Windows", "", "Close active window", "windows"},
		{"SUPER+V", "Windows", "", "Toggle floating window", "windows"},
		{"SUPER+1-0", "Workspaces", "", "Switch workspace (1-10)", "windows"},
	}
	if len(entries) != len(want) {
		t.Fatalf("got %d entries %+v, want %d", len(entries), entries, len(want))
	}
	for i, w := range want {
		e := entries[i]
		got := row{e.Keys, e.Group, e.Subgroup, e.Action, e.Category}
		if got != w {
			t.Errorf("entry %d = %+v, want %+v", i, got, w)
		}
	}
}

func TestKeybindsSearchIgnoresGroupPrefixButMatchesGroup(t *testing.T) {
	t.Parallel()

	svc := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: []hypripc.Bind{
		described(luaBind(64, "T", "exec_cmd", 10), "[Apps] Terminal"),
		described(luaBind(64, "N", "exec_cmd", 67), "[System] Notification center"),
	}}})
	got, err := svc.Keybinds(context.Background(), "", "system")
	if err != nil || len(got) != 1 || got[0].Keys != "SUPER+N" {
		t.Fatalf("query system = (%+v, %v), want SUPER+N by group", got, err)
	}
}

func TestKeybindsHiddenWorkspaceBindDoesNotNameTheRange(t *testing.T) {
	t.Parallel()

	binds := []hypripc.Bind{described(luaBind(64, "1", "focus", 82), "[Hidden] Switch to workspace 1")}
	for i := 2; i <= 4; i++ {
		binds = append(binds, described(luaBind(64, string(rune('0'+i)), "focus", 80+i*6), "[Workspaces] Switch"))
	}
	entries, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "all", "")
	if err != nil {
		t.Fatalf("Keybinds: %v", err)
	}
	if len(entries) != 1 || entries[0].Keys != "SUPER+2-4" || entries[0].Group != "Workspaces" {
		t.Fatalf("entries = %+v, want one SUPER+2-4 row in Workspaces", entries)
	}
}

// A mark is a Japanese word of up to eight characters, so "[Layer:1]" and a
// colon inside a name stay what they were before there were marks.
func TestKeybindGroupMarks(t *testing.T) {
	t.Parallel()
	type row struct{ group, mark, subgroup, action string }
	for _, tc := range []struct {
		desc string
		want row
	}{
		{"[Apps] Terminal", row{"Apps", "アプリ", "", "Terminal"}},
		{"[apps|Web] Browser", row{"apps", "アプリ", "Web", "Browser"}},
		{"[Kaiki] Theme", row{"Kaiki", "怪奇", "", "Theme"}},
		{"[Screenshots] Area", row{"Screenshots", "スクショ", "", "Area"}},
		{"[Media] Play", row{"Media", "メディア", "", "Play"}},
		{"[System] Lock", row{"System", "本体", "", "Lock"}},
		{"[Windows] Close", row{"Windows", "窓", "", "Close"}},
		{"[Workspaces] Next", row{"Workspaces", "作業場", "", "Next"}},
		{"[Tools] Colors", row{"Tools", "道具", "", "Colors"}},
		{"[Notes] Today", row{"Notes", "", "", "Today"}},
		{"[Games:遊|Steam] Library", row{"Games", "遊", "Steam", "Library"}},
		{"[ Games : 遊 ] Library", row{"Games", "遊", "", "Library"}},
		{"[Apps:武] Editor", row{"Apps", "武", "", "Editor"}},
		{"[Name:か\u3099] Combining", row{"Name", "か\u3099", "", "Combining"}},
		{"[Japanese:日本] Two characters", row{"Japanese", "日本", "", "Two characters"}},
		{"[Games:あそび] Hiragana", row{"Games", "あそび", "", "Hiragana"}},
		{"[Notes:覚え書き] Mixed", row{"Notes", "覚え書き", "", "Mixed"}},
		{"[Games:ゲーム] A long vowel", row{"Games", "ゲーム", "", "A long vowel"}},
		{"[Music:ロック・ジャズ] A middle dot", row{"Music", "ロック・ジャズ", "", "A middle dot"}},
		{"[Garden:木の実] The particle", row{"Garden", "木の実", "", "The particle"}},
		{"[People:人々] A repeated kanji", row{"People", "人々", "", "A repeated kanji"}},
		{"[Apps:アプリケーション] Eight", row{"Apps", "アプリケーション", "", "Eight"}},
		{"[Name:か\u3099き\u3099く\u3099け\u3099こ\u3099さ\u3099し\u3099す\u3099] Eight combining", row{"Name", "か\u3099き\u3099く\u3099け\u3099こ\u3099さ\u3099し\u3099す\u3099", "", "Eight combining"}},
		{"[Shots:スクリーンショット] Nine", row{"Shots:スクリーンショット", "", "", "Nine"}},
		{"[Games:ー遊] A long vowel first", row{"Games:ー遊", "", "", "A long vowel first"}},
		{"[Games:・遊] A dot first", row{"Games:・遊", "", "", "A dot first"}},
		{"[Games:遊 戯] A space", row{"Games:遊 戯", "", "", "A space"}},
		{"[Games:遊1] Half ASCII", row{"Games:遊1", "", "", "Half ASCII"}},
		{"[Layer:1] One", row{"Layer:1", "", "", "One"}},
		{"[Работа:дом] Another alphabet", row{"Работа:дом", "", "", "Another alphabet"}},
		{"[Music:♪] A symbol", row{"Music:♪", "", "", "A symbol"}},
		{"[Games:] None", row{"Games:", "", "", "None"}},
		{"[Games:—] A dash", row{"Games:—", "", "", "A dash"}},
		{"[:遊] No name", row{":遊", "", "", "No name"}},
	} {
		svc := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: []hypripc.Bind{described(luaBind(64, "T", "exec_cmd", 10), tc.desc)}}})
		entries, err := svc.Keybinds(context.Background(), "all", "")
		if err != nil || len(entries) != 1 {
			t.Fatalf("%s: %+v, %v", tc.desc, entries, err)
		}
		e := entries[0]
		if got := (row{e.Group, e.GroupMark, e.Subgroup, e.Action}); got != tc.want {
			t.Errorf("%s = %+v, want %+v", tc.desc, got, tc.want)
		}
	}
}

// One bind names the mark for its whole group, wherever it stands; the first
// of two marks wins.
func TestKeybindGroupMarkCoversTheGroup(t *testing.T) {
	t.Parallel()
	binds := []hypripc.Bind{
		described(luaBind(64, "A", "exec_cmd", 10), "[Games] Lutris"),
		described(luaBind(64, "B", "exec_cmd", 11), "[games:遊] Steam"),
		described(luaBind(64, "C", "exec_cmd", 12), "[Games:戯|Old] DOSBox"),
	}
	entries, err := menu.NewService(menu.Deps{Hypr: &fakeHypr{binds: binds}}).Keybinds(context.Background(), "all", "")
	if err != nil || len(entries) != 3 {
		t.Fatalf("Keybinds = %+v, %v", entries, err)
	}
	for _, e := range entries {
		if e.Group != "Games" || e.GroupMark != "遊" {
			t.Errorf("%s is in %q with the mark %q, want Games and 遊", e.Action, e.Group, e.GroupMark)
		}
	}
}
