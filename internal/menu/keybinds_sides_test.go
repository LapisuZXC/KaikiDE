package menu_test

import (
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

const shiftAlt = 9

// Shift + Alt takes four binds, one per side and order; a reader sees one key.
func TestKeybindsFoldTheSidesOfAModifier(t *testing.T) {
	t.Parallel()
	var binds []hypripc.Bind
	for i, key := range []string{"ALT_L", "SHIFT_L", "ALT_R", "SHIFT_R"} {
		binds = append(binds, described(luaBind(shiftAlt, key, "exec_cmd", i), "[System] Next input language"))
	}
	rows := keybindsByKeys(t, binds)
	row, ok := rows["ALT+SHIFT"]
	if len(rows) != 1 || !ok {
		t.Fatalf("rows = %+v, want one on ALT+SHIFT", rows)
	}
	if !slices.Equal(row.Caps, []string{"ALT", "SHIFT"}) || row.Action != "Next input language" {
		t.Errorf("row = %+v", row)
	}
}

func TestKeybindsKeepSidesApart(t *testing.T) {
	t.Parallel()
	tests := map[string][]hypripc.Bind{
		"other text": {
			described(luaBind(shiftAlt, "ALT_L", "exec_cmd", 1), "[System] Next input language"),
			described(luaBind(shiftAlt, "ALT_R", "exec_cmd", 2), "[System] Previous input language"),
		},
		"other modifiers": {
			described(luaBind(shiftAlt, "ALT_L", "exec_cmd", 1), "[System] Menu"),
			described(luaBind(64, "SUPER_L", "exec_cmd", 2), "[System] Menu"),
		},
		"no description": {
			luaBind(shiftAlt, "ALT_L", "exec_cmd", 1),
			luaBind(shiftAlt, "ALT_R", "exec_cmd", 2),
		},
	}
	for name, binds := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if rows := keybindsByKeys(t, binds); len(rows) != 2 {
				t.Errorf("rows = %+v, want two", rows)
			}
		})
	}
}
