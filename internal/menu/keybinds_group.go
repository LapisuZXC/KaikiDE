package menu

import (
	"strings"
	"unicode"
)

// bindLabel is a bind description split by the HyDE-compatible
// `[Group|Subgroup] text` convention, which lets the config author group binds.
// `[Group:遊戯|Subgroup]` also names the mark of the group.
type bindLabel struct {
	group    string
	mark     string
	subgroup string
	text     string
	hidden   bool
}

const hiddenGroup = "hidden"

// parseBindLabel splits the optional `[Group|Subgroup]` prefix off a description.
// A description without a closing bracket is plain text, so a stray `[` never
// swallows the label.
func parseBindLabel(desc string) bindLabel {
	trimmed := strings.TrimSpace(desc)
	inner, rest, ok := strings.Cut(strings.TrimPrefix(trimmed, "["), "]")
	if !strings.HasPrefix(trimmed, "[") || !ok {
		return bindLabel{text: trimmed}
	}
	parts := strings.Split(inner, "|")
	label := bindLabel{text: strings.TrimSpace(rest)}
	label.group, label.mark = splitGroupMark(strings.TrimSpace(parts[0]))
	if len(parts) > 1 {
		label.subgroup = strings.TrimSpace(parts[1])
	}
	label.hidden = strings.EqualFold(label.group, hiddenGroup)
	return label
}

// groupMark is the mark of a group KaikiDE ships binds in, or of the common name
// "Tools", or "". An add-on pack names the mark of its own group. A mark says
// what the name says; it never stands alone.
func groupMark(group string) string {
	return map[string]string{
		"apps":        "応用", // application
		"kaiki":       "怪奇", // kaiki itself
		"media":       "音響", // sound
		"screenshots": "撮影", // taking a picture
		"system":      "管理", // management
		"tools":       "道具", // tool
		"windows":     "画面", // screen, view
		"workspaces":  "空間", // space
	}[strings.ToLower(group)]
}

// splitGroupMark splits "Games:遊" into the name and its mark. Anything but one
// or two characters after the colon, or an ASCII one ("Layer:1"), is part of the
// name.
func splitGroupMark(group string) (name, mark string) {
	at := strings.LastIndex(group, ":")
	if at < 0 {
		return group, ""
	}
	name, mark = strings.TrimSpace(group[:at]), strings.TrimSpace(group[at+1:])
	if name == "" || !isGroupMark(mark) {
		return group, ""
	}
	return name, mark
}

// markChars is the longest mark: a word of two kanji, as in 日本. A longer one
// would compete with the name it stands beside.
const markChars = 2

// isGroupMark reports one or two letters or symbols outside ASCII, each with
// whatever combining marks belong to it.
func isGroupMark(s string) bool {
	chars := 0
	for _, r := range s {
		if chars > 0 && unicode.IsMark(r) {
			continue
		}
		if r <= unicode.MaxASCII || (!unicode.IsLetter(r) && !unicode.IsSymbol(r)) {
			return false
		}
		chars++
	}
	return chars > 0 && chars <= markChars
}

// defaultGroup names the group of a bind whose author did not choose one.
func defaultGroup(category string) string {
	switch category {
	case CategoryApps:
		return "Apps"
	case CategoryConfiguration:
		return "Configuration"
	default:
		return "Windows"
	}
}

func withGroup(entry KeybindEntry, label bindLabel) KeybindEntry {
	entry.Group = label.group
	entry.GroupMark = label.mark
	entry.Subgroup = label.subgroup
	if entry.Group == "" {
		entry.Group = defaultGroup(entry.Category)
	}
	return entry
}
