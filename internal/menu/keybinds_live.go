package menu

import (
	"path"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// mergeKeybinds lists live binds in Hyprland's registration order, which is the
// order of the user's config, so reordering `hl.bind` lines reorders the reference.
// The catalog only labels combos Hyprland actually binds: a default the user never
// bound would document a dead shortcut.
func mergeKeybinds(curated []KeybindEntry, live []hypripc.Bind) []KeybindEntry {
	live = normalizeLuaBinds(live)
	catalog := make(map[string]KeybindEntry, len(curated))
	for _, entry := range curated {
		catalog[strings.ToUpper(entry.Keys)] = entry
	}
	wsGroups := collectWorkspaceGroups(live)

	out := make([]KeybindEntry, 0, len(live))
	seen := make(map[string]struct{})
	for _, b := range live {
		entry, ok := liveEntryInOrder(b, catalog, wsGroups)
		if !ok {
			continue
		}
		if _, dup := seen[entry.Keys]; dup {
			continue
		}
		seen[entry.Keys] = struct{}{}
		out = append(out, entry)
	}
	return out
}

// liveEntryInOrder returns the row a bind contributes at its position: a whole
// collapsed workspace range for the first bind of the range, or its own entry.
func liveEntryInOrder(b hypripc.Bind, catalog map[string]KeybindEntry, wsGroups map[wsGroupKey]*wsGroupStats) (KeybindEntry, bool) {
	label := parseBindLabel(b.Description)
	if label.hidden {
		return KeybindEntry{}, false
	}
	if key, _, ok := parseWorkspaceDigitBind(b); ok && wsGroups[key].count >= 2 {
		return collapsedWorkspaceEntry(key, wsGroups[key]), true
	}
	combo := NormalizeCombo(b.Modmask, b.Key)
	if combo == "" || isExcludedLiveBind(b.Key, b.Dispatcher, b.Arg+" "+b.Description) {
		return KeybindEntry{}, false
	}
	b.Description = label.text
	entry := buildLiveKeybindEntry(combo, b)
	if curated, exists := catalog[combo]; exists {
		entry = reconcileCatalogEntry(curated, entry, b)
	}
	return withGroup(entry, label), true
}

func buildLiveKeybindEntry(combo string, b hypripc.Bind) KeybindEntry {
	action := strings.TrimSpace(b.Description)
	if action == "" {
		action = describeLiveBind(b.Dispatcher, b.Arg)
	}
	if action == "" {
		action = "Run command"
	}
	return KeybindEntry{
		Keys:       combo,
		Action:     action,
		Category:   classifyLiveBind(b.Dispatcher, b.Arg+" "+b.Description),
		Command:    extractExecCommand(b.Dispatcher, b.Arg),
		Dispatcher: b.Dispatcher,
		Source:     "live",
	}
}

func reconcileCatalogEntry(curated, liveEntry KeybindEntry, raw hypripc.Bind) KeybindEntry {
	// Without the command there is nothing to contradict the catalog for this combo.
	hidden := liveCommandHidden(raw.Dispatcher, liveEntry.Command)
	if !hidden && !catalogMatchesLive(curated, raw, liveEntry.Category, liveEntry.Command) {
		return liveEntry
	}
	curated.Dispatcher = raw.Dispatcher
	if liveEntry.Command != "" {
		curated.Command = liveEntry.Command
	}
	if desc := strings.TrimSpace(raw.Description); desc != "" {
		curated.Action = desc
	}
	curated.Source = "merged"
	return curated
}

func catalogMatchesLive(curated KeybindEntry, raw hypripc.Bind, liveCategory, liveCmd string) bool {
	if curated.Category != liveCategory {
		return false
	}
	switch curated.Category {
	case CategoryApps:
		curBin := primaryExecutable(curated.Command)
		liveBin := primaryExecutable(liveCmd)
		return curBin != "" && (curBin == liveBin || (isAppLauncher(curBin) && isAppLauncher(liveBin)))
	case CategoryWindows:
		return windowActionMatchesDispatcher(curated.Action, raw.Dispatcher)
	case CategoryConfiguration:
		curTopic := configTopic(curated.Action + " " + curated.Command)
		return curTopic != "" && curTopic == configTopic(liveCmd)
	default:
		return false
	}
}

func windowActionMatchesDispatcher(action, dispatcher string) bool {
	lowerAct := strings.ToLower(action)
	switch strings.ToLower(strings.TrimSpace(dispatcher)) {
	case "killactive":
		return strings.Contains(lowerAct, "close")
	case "fullscreen":
		return strings.Contains(lowerAct, "fullscreen")
	case "togglefloating":
		return strings.Contains(lowerAct, "floating")
	default:
		return false
	}
}

func configTopic(text string) string {
	lower := strings.ToLower(text)
	switch {
	case isSettingsHubCommand(text):
		return "settings"
	case strings.Contains(lower, "wallpaper"):
		return "wallpaper"
	case strings.Contains(lower, "clock"), strings.Contains(lower, "overlay"):
		return "clock"
	case strings.Contains(lower, "theme"):
		return "theme"
	case strings.Contains(lower, "anim"):
		return "anim"
	default:
		return ""
	}
}

func isAppLauncher(bin string) bool {
	switch bin {
	case "fuzzel", "rofi", "wofi", "walker", "tofi", "anyrun", "dmenu":
		return true
	default:
		return false
	}
}

func primaryExecutable(cmd string) string {
	cleaned := cleanExecCommand(cmd)
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(path.Base(fields[0]))
}

func isExcludedLiveBind(key, dispatcher, arg string) bool {
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(key)), "XF86") {
		return true
	}
	combined := strings.ToLower(dispatcher + " " + arg)
	if containsAny(combined,
		"wpctl", "pactl", "pamixer", "playerctl", "brightnessctl",
		"audio", "volume", "brightness",
	) {
		return true
	}
	return containsAny(combined,
		"clip", "grim", "slurp", "screenshot", "satty",
		"wifi", "nmtui", "power", "kaiki menu", "kaiki diag", "keybinds",
	)
}

func classifyLiveBind(dispatcher, arg string) string {
	combined := strings.ToLower(dispatcher + " " + arg)
	if isSettingsHubCommand(combined) || containsAny(combined, "theme", "wallpaper", "overlay", "anim") {
		return CategoryConfiguration
	}
	if isExecDispatcher(dispatcher) {
		return CategoryApps
	}
	return CategoryWindows
}

func isExecDispatcher(dispatcher string) bool {
	switch strings.ToLower(strings.TrimSpace(dispatcher)) {
	case "exec", "execr", "exec_cmd":
		return true
	default:
		return false
	}
}

func extractExecCommand(dispatcher, arg string) string {
	if !isExecDispatcher(dispatcher) {
		return ""
	}
	return strings.TrimSpace(arg)
}

func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}
