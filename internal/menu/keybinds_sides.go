package menu

import "strings"

// sidesFamily is what the binds of one folded row share.
type sidesFamily struct {
	caps, submap, trigger, group, subgroup, action, command string
}

// foldSides turns binds on modifiers alone that a reader cannot tell apart into
// one row, at the place of the first. A shortcut such as Shift + Alt takes a bind
// per side and per order of pressing, all with the same caps and the same text.
func foldSides(entries []KeybindEntry) []KeybindEntry {
	shown := make(map[sidesFamily]int)
	out := make([]KeybindEntry, 0, len(entries))
	for _, entry := range entries {
		family, ok := parseSidesBind(entry)
		if !ok {
			out = append(out, entry)
			continue
		}
		if at, exists := shown[family]; exists {
			out[at].joinPlace(entry.BindPlace)
			out[at].Keys = family.caps
			continue
		}
		shown[family] = len(out)
		out = append(out, entry)
	}
	return out
}

func parseSidesBind(entry KeybindEntry) (sidesFamily, bool) {
	key := entry.Keys[strings.LastIndex(entry.Keys, "+")+1:]
	if _, sided := sidedModifier(key); !sided || entry.AlsoBound || entry.Action == undescribedCommand {
		return sidesFamily{}, false
	}
	return sidesFamily{
		caps: strings.Join(entry.Caps, "+"), submap: entry.Submap, trigger: entry.Trigger,
		group: entry.Group, subgroup: entry.Subgroup, action: entry.Action, command: entry.Command,
	}, true
}
