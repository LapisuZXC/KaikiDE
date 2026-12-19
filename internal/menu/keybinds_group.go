package menu

import "strings"

// bindLabel is a bind description split by the HyDE-compatible
// `[Group|Subgroup] text` convention, which lets the config author group binds.
type bindLabel struct {
	group    string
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
	label := bindLabel{text: strings.TrimSpace(rest), group: strings.TrimSpace(parts[0])}
	if len(parts) > 1 {
		label.subgroup = strings.TrimSpace(parts[1])
	}
	label.hidden = strings.EqualFold(label.group, hiddenGroup)
	return label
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
	entry.Subgroup = label.subgroup
	if entry.Group == "" {
		entry.Group = defaultGroup(entry.Category)
	}
	return entry
}
