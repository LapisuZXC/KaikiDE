package menu

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// undescribedCommand labels a bind Hyprland gives no text and no command for.
// The catalog's label for the combo would be a guess the user may have overridden.
const undescribedCommand = "Runs a command (no description)"

// Triggers of a bind that does not fire on a plain press.
const (
	triggerHold    = "hold"
	triggerRelease = "release"
)

// pressID identifies one press: binds that share it fire together.
type pressID struct {
	submap  string
	modmask int
	key     string
	trigger string
}

// bindID identifies a bind for the reference: a config file sourced twice adds
// nothing, while the same key with another action does.
type bindID struct {
	pressID
	dispatcher  string
	arg         string
	description string
}

func pressOf(b hypripc.Bind) pressID {
	return pressID{
		submap:  strings.TrimSpace(b.Submap),
		modmask: b.Modmask,
		key:     strings.ToUpper(bindKey(b)),
		trigger: bindTrigger(b),
	}
}

func bindTrigger(b hypripc.Bind) string {
	switch {
	case b.LongPress:
		return triggerHold
	case b.Release:
		return triggerRelease
	default:
		return ""
	}
}

// mergeKeybinds lists live binds in Hyprland's registration order, which is the
// order of the user's config, so reordering `hl.bind` lines reorders the reference.
// The catalog only labels combos Hyprland actually binds: a default the user never
// bound would document a dead shortcut.
func mergeKeybinds(curated []KeybindEntry, live []hypripc.Bind, placeOf BindPlaceFunc) []KeybindEntry {
	live = distinctBinds(normalizeLuaBinds(live))
	catalog := make(map[string]KeybindEntry, len(curated))
	for _, entry := range curated {
		catalog[strings.ToUpper(entry.Keys)] = entry
	}
	runs := collectDigitRuns(live)
	names := namedKeys()
	presses := make(map[pressID]int)
	for _, b := range live {
		presses[pressOf(b)]++
	}

	type shownRun struct {
		family digitFamily
		first  int
	}
	shown := make(map[shownRun]int)
	out := make([]KeybindEntry, 0, len(live))
	for _, b := range live {
		place := placeOf(NormalizeCombo(b.Modmask&^lockModifiers, bindKey(b)), b.Description)
		if family, run, ok := digitRunOf(b, runs); ok {
			id := shownRun{family, run.first}
			if at, exists := shown[id]; exists {
				out[at].joinPlace(place)
				continue
			}
			shown[id] = len(out)
			entry := collapsedDigitEntry(family, run, b, names)
			entry.BindPlace = place
			out = append(out, entry)
			continue
		}
		entry, ok := liveEntry(b, catalog, names)
		if !ok {
			continue
		}
		entry.BindPlace = place
		// Without a key name two binds cannot be told to share a key.
		entry.AlsoBound = bindKey(b) != "" && presses[pressOf(b)] > 1
		out = append(out, entry)
	}
	return foldSides(foldArrows(gatherGroups(out), names))
}

// distinctBinds drops hidden binds and exact repeats.
func distinctBinds(live []hypripc.Bind) []hypripc.Bind {
	seen := make(map[bindID]struct{}, len(live))
	out := make([]hypripc.Bind, 0, len(live))
	for _, b := range live {
		id := bindID{pressOf(b), b.Dispatcher, b.Arg, b.Description}
		if _, repeat := seen[id]; repeat || parseBindLabel(b.Description).hidden {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, b)
	}
	return out
}

// gatherGroups puts the rows of a group together, at the group's first place, so
// a bind added at the end of the config does not open a second section. The first
// mark a bind of the group names is the group's; without one groupMark has it.
func gatherGroups(entries []KeybindEntry) []KeybindEntry {
	places := make(map[string]int)
	names := make([]string, 0)
	marks := make(map[string]string)
	for i, entry := range entries {
		key := strings.ToLower(entry.Group)
		place, exists := places[key]
		if !exists {
			place = len(names)
			places[key] = place
			names = append(names, entry.Group)
		}
		entries[i].Group = names[place]
		if marks[key] == "" {
			marks[key] = entry.GroupMark
		}
	}
	for i, entry := range entries {
		key := strings.ToLower(entry.Group)
		entries[i].GroupMark = cmp.Or(marks[key], groupMark(key))
	}
	slices.SortStableFunc(entries, func(a, b KeybindEntry) int {
		return places[strings.ToLower(a.Group)] - places[strings.ToLower(b.Group)]
	})
	return entries
}

func liveEntry(b hypripc.Bind, catalog map[string]KeybindEntry, names keyTable) (KeybindEntry, bool) {
	combo := NormalizeCombo(b.Modmask, bindKey(b))
	if combo == "" {
		return KeybindEntry{}, false
	}
	label := parseBindLabel(b.Description)
	action := label.text
	if action == "" {
		action = describeLiveBind(b.Dispatcher, b.Arg)
	}
	if action == "" {
		action = undescribedCommand
	}
	category := classifyLiveBind(b.Dispatcher, b.Arg+" "+label.text)
	entry := newLiveEntry(b, label, action, category, names)
	entry.Command = extractExecCommand(b.Dispatcher, b.Arg)
	entry.SearchOnly = isHardwareKey(b.Key) && b.Modmask&^lockModifiers == 0
	if curated, exists := catalog[combo]; exists && b.Submap == "" && catalogMatchesLive(curated, b, category, entry.Command) {
		entry.Source = "merged"
		if label.text == "" {
			entry.Action = curated.Action
		}
	}
	return entry, true
}

func newLiveEntry(b hypripc.Bind, label bindLabel, action, category string, names keyTable) KeybindEntry {
	key := bindKey(b)
	entry := withGroup(KeybindEntry{
		Keys:       NormalizeCombo(b.Modmask, key),
		Caps:       names.caps(b.Modmask, key),
		Action:     action,
		Category:   category,
		Dispatcher: b.Dispatcher,
		Source:     "live",
		Submap:     strings.TrimSpace(b.Submap),
		Trigger:    bindTrigger(b),
	}, label)
	if entry.Submap != "" {
		// These keys work only inside the submap, so they never sit among global ones.
		entry.GroupMark = ""
		entry.Group = "In " + strings.TrimSuffix(entry.Submap, " mode") + " mode"
	}
	return entry
}

func catalogMatchesLive(curated KeybindEntry, raw hypripc.Bind, liveCategory, liveCmd string) bool {
	if curated.Category != liveCategory {
		return false
	}
	switch curated.Category {
	case CategoryApps:
		if curated.Command == launcherCommand {
			return isAppLauncher(liveCmd)
		}
		curBin := primaryExecutable(curated.Command)
		return curBin != "" && curBin == primaryExecutable(liveCmd)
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

// launcherCommand opens whichever launcher the user chose.
const launcherCommand = "kaiki ui launcher"

func isAppLauncher(cmd string) bool {
	if cleanExecCommand(cmd) == launcherCommand {
		return true
	}
	switch primaryExecutable(cmd) {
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

// isHardwareKey reports a key whose cap says what it does (volume, brightness,
// media). Everything else is listed: words in a description or a command say
// nothing about whether the user wants a bind shown, and [Hidden] does.
func isHardwareKey(key string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(key)), "XF86")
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
