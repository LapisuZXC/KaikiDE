package menu

import (
	"regexp"
	"strings"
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

// groupMark is the Japanese word of a group KaikiDE ships binds in, or of the
// common name "Tools", or "". An add-on pack names the mark of its own group. A
// mark says what the name says, in the word that looks best there, and never
// stands alone.
func groupMark(group string) string {
	return map[string]string{
		"apps":        "アプリ",  // apps
		"kaiki":       "怪奇",   // kaiki itself
		"media":       "メディア", // media
		"screenshots": "スクショ", // screenshot, as people say it
		"system":      "本体",   // the machine itself
		"tools":       "道具",   // tool
		"windows":     "窓",    // window
		"workspaces":  "作業場",  // a place to work in
	}[strings.ToLower(group)]
}

// splitGroupMark splits "Games:あそび" into the name and its mark. A tail that is
// not a mark ("Layer:1", "Games:") is part of the name.
func splitGroupMark(group string) (name, mark string) {
	at := strings.LastIndex(group, ":")
	if at < 0 {
		return group, ""
	}
	name, mark = strings.TrimSpace(group[:at]), strings.TrimSpace(group[at+1:])
	if name == "" || !markWord.MatchString(mark) {
		return group, ""
	}
	return name, mark
}

// markWord is a Japanese word of one to eight characters: kanji and kana, and
// after the first also ー and ・, as in ゲーム and 覚え書き. A dakuten written
// apart belongs to its kana. Eight is アプリケーション; a longer mark would crowd
// the name it only repeats. internal/hyprbinds strips the same pattern.
var markWord = regexp.MustCompile(`^[\p{Han}\p{Hiragana}\p{Katakana}]\pM*(?:[\p{Han}\p{Hiragana}\p{Katakana}ー・]\pM*){0,7}$`)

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
