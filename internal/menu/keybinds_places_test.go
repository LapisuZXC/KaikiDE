package menu_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestKeybindsNameTheFileOfTheirBinds(t *testing.T) {
	t.Parallel()
	focus := func(key, text string) hypripc.Bind {
		return hypripc.Bind{Modmask: 64, Key: key, Dispatcher: "HL.Dispatcher(focus)", Description: text}
	}
	svc := menu.NewService(menu.Deps{
		Hypr: &fakeHypr{binds: []hypripc.Bind{
			{Modmask: 65, Key: "T", Dispatcher: "HL.Dispatcher(exec_cmd)", Description: "[Kaiki] Themes"},
			{Modmask: 64, Key: "Z", Dispatcher: "HL.Dispatcher(exec_cmd)", Description: "[Apps] Unknown"},
			focus("1", "[Workspaces] Switch to workspace 1"), focus("2", "[Workspaces] Switch to workspace 2"),
			focus("left", "[Windows] Focus left"), focus("right", "[Windows] Focus right"),
			focus("up", "[Windows] Focus up"), focus("down", "[Windows] Focus down"),
			{Modmask: 65, Key: "left", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move left"},
			{Modmask: 65, Key: "right", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move right"},
			{Modmask: 65, Key: "up", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move up"},
			{Modmask: 65, Key: "down", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move down"},
		}},
		BindPlaces: func() menu.BindPlaceFunc {
			return func(combo, text string) (string, int) {
				switch {
				case combo == "SUPER+SHIFT+T" && text == "[Kaiki] Themes":
					return "hypr/keybinds/kaiki.lua", 7
				case strings.Contains(text, "workspace 1"):
					return "hypr/keybinds/workspaces.lua", 5
				case strings.Contains(text, "workspace 2"):
					return "hypr/keybinds/workspaces.lua", 6
				case strings.Contains(text, "Focus"):
					return "hypr/keybinds/windows.lua", 9
				case text == "[Windows] Move left":
					return "hypr/user.lua", 3
				case strings.Contains(text, "Move"):
					return "hypr/keybinds/windows.lua", 12
				}
				return "", 0
			}
		},
	})
	entries, err := svc.Keybinds(context.Background(), menu.CategoryAll, "")
	if err != nil {
		t.Fatal(err)
	}
	type place struct {
		file string
		line int
	}
	want := map[string]place{
		"Themes":                  {"hypr/keybinds/kaiki.lua", 7},
		"Unknown":                 {},
		"Switch to workspace 1-2": {"hypr/keybinds/workspaces.lua", 0},
		"Focus":                   {"hypr/keybinds/windows.lua", 9},
		"Move":                    {},
	}
	if len(entries) != len(want) {
		t.Fatalf("%d rows, want %d: %+v", len(entries), len(want), entries)
	}
	for _, e := range entries {
		if got := (place{e.File, e.Line}); got != want[e.Action] {
			t.Errorf("%s: %+v, want %+v", e.Action, got, want[e.Action])
		}
	}
}
