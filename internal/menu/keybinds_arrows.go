package menu

import (
	"slices"
	"strings"
)

// arrowsKey stands for the four arrow keys in the Keys of a folded row.
const arrowsKey = "Arrows"

// arrowKeys is the order a folded row draws the arrows in.
func arrowKeys() []string { return []string{"LEFT", "RIGHT", "UP", "DOWN"} }

// arrowFamily is what the four binds of one folded row share. text is the action
// with its direction cut out, so keys that do different things stay apart.
type arrowFamily struct {
	mods, submap, trigger, group, subgroup, text string
}

// foldArrows turns four binds that do one thing in four directions into one row,
// at the place of the first. A family with a missing arrow, a second bind on one
// of its keys or a command the picker can run stays as it is.
func foldArrows(entries []KeybindEntry, names keyTable) []KeybindEntry {
	arrows := make(map[arrowFamily][]string)
	for _, entry := range entries {
		if family, arrow, ok := parseArrowBind(entry); ok && !slices.Contains(arrows[family], arrow) {
			arrows[family] = append(arrows[family], arrow)
		}
	}
	shown := make(map[arrowFamily]int)
	out := make([]KeybindEntry, 0, len(entries))
	for _, entry := range entries {
		family, _, ok := parseArrowBind(entry)
		if !ok || len(arrows[family]) < len(arrowKeys()) {
			out = append(out, entry)
			continue
		}
		if at, exists := shown[family]; exists {
			out[at].joinPlace(entry.BindPlace)
			continue
		}
		shown[family] = len(out)
		out = append(out, foldedArrowEntry(entry, family, names))
	}
	return out
}

func foldedArrowEntry(entry KeybindEntry, family arrowFamily, names keyTable) KeybindEntry {
	for _, key := range arrowKeys() {
		entry.FinalCaps = append(entry.FinalCaps, names.label(key))
	}
	entry.Keys = family.mods + arrowsKey
	entry.Caps = append(slices.Clone(entry.Caps[:len(entry.Caps)-1]), strings.Join(entry.FinalCaps, " "))
	entry.Action = family.text
	return entry
}

func parseArrowBind(entry KeybindEntry) (arrowFamily, string, bool) {
	cut := strings.LastIndex(entry.Keys, "+") + 1
	arrow := entry.Keys[cut:]
	if !slices.Contains(arrowKeys(), arrow) || entry.AlsoBound || entry.Command != "" || len(entry.Caps) == 0 {
		return arrowFamily{}, "", false
	}
	text := strings.Fields(entry.Action)
	at := slices.IndexFunc(text, func(word string) bool { return strings.EqualFold(word, arrow) })
	if at < 0 || len(text) == 1 {
		return arrowFamily{}, "", false
	}
	return arrowFamily{
		mods: entry.Keys[:cut], submap: entry.Submap, trigger: entry.Trigger,
		group: entry.Group, subgroup: entry.Subgroup,
		text: strings.Join(slices.Delete(text, at, at+1), " "),
	}, arrow, true
}
