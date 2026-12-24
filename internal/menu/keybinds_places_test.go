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
			{Modmask: 64, Key: "Y", Dispatcher: "HL.Dispatcher(exec_cmd)", Description: "[Apps] Computed"},
			focus("7", "[Desk] Desk 7"), focus("8", "[Desk] Desk 8"),
			focus("1", "[Workspaces] Switch to workspace 1"), focus("2", "[Workspaces] Switch to workspace 2"),
			focus("left", "[Windows] Focus left"), focus("right", "[Windows] Focus right"),
			focus("up", "[Windows] Focus up"), focus("down", "[Windows] Focus down"),
			{Modmask: 65, Key: "left", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move left"},
			{Modmask: 65, Key: "right", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move right"},
			{Modmask: 65, Key: "up", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move up"},
			{Modmask: 65, Key: "down", Dispatcher: "HL.Dispatcher(move)", Description: "[Windows] Move down"},
		}},
		BindPlaces: func() menu.BindPlaceFunc {
			return func(combo, text string) menu.BindPlace {
				switch {
				case combo == "SUPER+SHIFT+T" && text == "[Kaiki] Themes":
					return menu.BindPlace{File: "hypr/keybinds/kaiki.lua", Line: 7}
				case strings.Contains(text, "workspace 1"):
					return menu.BindPlace{File: "hypr/keybinds/workspaces.lua", Line: 5}
				case strings.Contains(text, "workspace 2"):
					return menu.BindPlace{File: "hypr/keybinds/workspaces.lua", Line: 6}
				case strings.Contains(text, "Focus"):
					return menu.BindPlace{File: "hypr/keybinds/windows.lua", Line: 9}
				case strings.Contains(text, "Computed"), strings.Contains(text, "Desk 8"):
					return menu.BindPlace{GroupFile: "hypr/keybinds/apps.lua"}
				case strings.Contains(text, "Desk 7"):
					return menu.BindPlace{File: "hypr/keybinds/apps.lua", Line: 2}
				case text == "[Windows] Move left":
					return menu.BindPlace{File: "hypr/user.lua", Line: 3}
				case strings.Contains(text, "Move"):
					return menu.BindPlace{File: "hypr/keybinds/windows.lua", Line: 12}
				}
				return menu.BindPlace{}
			}
		},
	})
	entries, err := svc.Keybinds(context.Background(), menu.CategoryAll, "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]menu.BindPlace{
		"Themes":                  {File: "hypr/keybinds/kaiki.lua", Line: 7},
		"Unknown":                 {},
		"Computed":                {GroupFile: "hypr/keybinds/apps.lua"},
		"Desk 7-8":                {GroupFile: "hypr/keybinds/apps.lua"},
		"Switch to workspace 1-2": {File: "hypr/keybinds/workspaces.lua"},
		"Focus":                   {File: "hypr/keybinds/windows.lua", Line: 9},
		"Move":                    {},
	}
	if len(entries) != len(want) {
		t.Fatalf("%d rows, want %d: %+v", len(entries), len(want), entries)
	}
	for _, e := range entries {
		if got := e.BindPlace; got != want[e.Action] {
			t.Errorf("%s: %+v, want %+v", e.Action, got, want[e.Action])
		}
	}
}
