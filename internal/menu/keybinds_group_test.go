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
