package menu_test

import (
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func arrowBinds(modmask int, texts ...string) []hypripc.Bind {
	var binds []hypripc.Bind
	for i, key := range []string{"left", "right", "up", "down"} {
		if i < len(texts) && texts[i] != "" {
			binds = append(binds, described(luaBind(modmask, key, "move", 10*modmask+i), texts[i]))
		}
	}
	return binds
}

func TestKeybindsFourArrowsBecomeOneRow(t *testing.T) {
	t.Parallel()

	binds := slices.Concat(
		arrowBinds(64, "[Windows] Focus left", "[Windows] Focus right", "[Windows] Focus up", "[Windows] Focus down"),
		[]hypripc.Bind{described(luaBind(64, "Q", "close", 1), "[Windows] Close window")},
		arrowBinds(65, "[Windows|Move] Move window Left a bit", "[Windows|Move] Move window Right a bit",
			"[Windows|Move] Move window Up a bit", "[Windows|Move] Move window Down a bit"),
	)
	entries := listKeybinds(t, binds, "")
	wantRows(t, entries, "SUPER+Arrows Focus", "SUPER+Q Close window", "SUPER+SHIFT+Arrows Move window a bit")

	first := entries[0]
	if want := []string{"SUPER", "← → ↑ ↓"}; !slices.Equal(first.Caps, want) {
		t.Errorf("caps = %q, want %q", first.Caps, want)
	}
	if want := []string{"←", "→", "↑", "↓"}; !slices.Equal(first.FinalCaps, want) {
		t.Errorf("final caps = %q, want %q", first.FinalCaps, want)
	}
	if entries[1].FinalCaps != nil {
		t.Errorf("a single key has final caps %q", entries[1].FinalCaps)
	}
	for _, query := range []string{"left", "→", "super up", "arrows", "arrow", "focus"} {
		if got := listKeybinds(t, binds, query); len(got) == 0 || got[0].Keys != "SUPER+Arrows" {
			t.Errorf("query %q finds %q, want the focus row first", query, rowLabels(got))
		}
	}
}

func TestKeybindsArrowsStayApart(t *testing.T) {
	t.Parallel()

	second := described(luaBind(64, "left", "exec_cmd", 99), "[Pack] Also here")
	runnable := arrowBinds(64, "Focus left", "Focus right", "Focus up", "Focus down")
	for i := range runnable {
		runnable[i].Dispatcher, runnable[i].Arg = "exec", "focus.sh"
	}
	submap := arrowBinds(64, "Focus left", "Focus right", "Focus up", "Focus down")
	submap[3].Submap = "resize"
	for name, tc := range map[string]struct {
		binds []hypripc.Bind
		rows  int
	}{
		"one is missing":          {arrowBinds(64, "Focus left", "Focus right", "Focus up"), 3},
		"texts differ":            {arrowBinds(64, "Focus left", "Focus right", "Volume up", "Volume down"), 4},
		"text without direction":  {arrowBinds(64, "Mail", "Chat", "Music", "Notes"), 4},
		"text names another side": {arrowBinds(64, "Focus right", "Focus left", "Focus up", "Focus down"), 4},
		"a key has a second bind": {append(arrowBinds(64, "Focus left", "Focus right", "Focus up", "Focus down"), second), 5},
		"the picker can run them": {runnable, 4},
		"one is in a submap":      {submap, 4},
	} {
		if got := listKeybinds(t, tc.binds, ""); len(got) != tc.rows {
			t.Errorf("%s: rows = %q, want %d", name, rowLabels(got), tc.rows)
		}
	}
}

// The board places the full list once and finds the hits of a search on it.
func TestKeybindsSearchKeepsRowIDs(t *testing.T) {
	t.Parallel()

	binds := []hypripc.Bind{
		described(luaBind(64, "K", "exec_cmd", 1), "[Apps] Krita"),
		described(luaBind(64, "K", "exec_cmd", 2), "[Pack] Krita"),
		described(luaBind(0, "XF86AudioRaiseVolume", "exec_cmd", 3), "[Media] Volume up"),
	}
	all := listKeybinds(t, binds, "")
	if len(all) != 2 || all[0].ID == "" || all[0].ID == all[1].ID {
		t.Fatalf("rows = %+v, want two with their own ids", all)
	}
	found := listKeybinds(t, binds, "krita")
	if len(found) != 2 || found[0].ID != all[0].ID || found[1].ID != all[1].ID {
		t.Errorf("search ids = %+v, want those of %+v", found, all)
	}
	media := listKeybinds(t, binds, "volume")
	if len(media) != 1 || !media[0].SearchOnly || all[0].SearchOnly {
		t.Errorf("media rows = %+v, want one marked search only", media)
	}
}
