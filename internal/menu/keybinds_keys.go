package menu

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// keyName is how a key is shown on a cap, and what else people call it in a search.
type keyName struct {
	label   string
	aliases []string
}

// keyTable maps an upper-case key name to how it is shown.
type keyTable map[string]keyName

// namedKeys is the one table of readable key names: the caps every UI draws and
// the search both use it, so what is on screen can always be typed. A request
// builds it once and hands it down: building it per key was half of a search.
func namedKeys() keyTable {
	return keyTable{
		"SUPER":                 {"SUPER", []string{"win", "windows", "meta", "mod"}},
		"CTRL":                  {"CTRL", []string{"control"}},
		"ALT":                   {"ALT", []string{"option"}},
		"SHIFT":                 {"SHIFT", nil},
		"RETURN":                {"Enter", nil},
		"KP_ENTER":              {"Num Enter", nil},
		"SPACE":                 {"Space", nil},
		"TAB":                   {"Tab", nil},
		"ESCAPE":                {"Esc", nil},
		"BACKSPACE":             {"Backspace", nil},
		"DELETE":                {"Del", nil},
		"INSERT":                {"Ins", nil},
		"PRINT":                 {"Print", []string{"prtsc", "printscreen"}},
		"PRIOR":                 {"PgUp", []string{"pageup"}},
		"PAGE_UP":               {"PgUp", []string{"pageup"}},
		"NEXT":                  {"PgDn", []string{"pagedown"}},
		"PAGE_DOWN":             {"PgDn", []string{"pagedown"}},
		"LEFT":                  {"←", []string{"arrow", "arrows"}},
		"RIGHT":                 {"→", []string{"arrow", "arrows"}},
		"UP":                    {"↑", []string{"arrow", "arrows"}},
		"DOWN":                  {"↓", []string{"arrow", "arrows"}},
		"SLASH":                 {"/", nil},
		"BACKSLASH":             {"\\", nil},
		"COMMA":                 {",", nil},
		"PERIOD":                {".", []string{"dot"}},
		"MINUS":                 {"-", nil},
		"EQUAL":                 {"=", nil},
		"PLUS":                  {"+", nil},
		"SEMICOLON":             {";", nil},
		"APOSTROPHE":            {"'", []string{"quote"}},
		"GRAVE":                 {"`", []string{"backtick", "tilde"}},
		"BRACKETLEFT":           {"[", []string{"bracket"}},
		"BRACKETRIGHT":          {"]", []string{"bracket"}},
		"MOUSE:272":             {"LMB", []string{"mouse", "click"}},
		"MOUSE:273":             {"RMB", []string{"mouse", "click"}},
		"MOUSE:274":             {"MMB", []string{"mouse", "click"}},
		"MOUSE_DOWN":            {"Wheel ↓", []string{"mouse", "scroll"}},
		"MOUSE_UP":              {"Wheel ↑", []string{"mouse", "scroll"}},
		"MOUSE_LEFT":            {"Wheel ←", []string{"mouse", "scroll"}},
		"MOUSE_RIGHT":           {"Wheel →", []string{"mouse", "scroll"}},
		"XF86AUDIORAISEVOLUME":  {"Vol +", []string{"volume"}},
		"XF86AUDIOLOWERVOLUME":  {"Vol −", []string{"volume"}},
		"XF86AUDIOMUTE":         {"Mute", []string{"volume"}},
		"XF86AUDIOMICMUTE":      {"Mic mute", []string{"microphone"}},
		"XF86AUDIOPLAY":         {"Play", []string{"media", "pause"}},
		"XF86AUDIOPAUSE":        {"Pause", []string{"media", "play"}},
		"XF86AUDIONEXT":         {"Next track", []string{"media"}},
		"XF86AUDIOPREV":         {"Previous track", []string{"media"}},
		"XF86MONBRIGHTNESSUP":   {"Brightness +", nil},
		"XF86MONBRIGHTNESSDOWN": {"Brightness −", nil},
		catchAllKey:             {"Any key", nil},
	}
}

const catchAllKey = "CATCHALL"

// sidedModifier names the modifier behind a key such as SUPER_L.
func sidedModifier(key string) (string, bool) {
	name, left := strings.CutSuffix(key, "_L")
	if !left {
		var right bool
		if name, right = strings.CutSuffix(key, "_R"); !right {
			return "", false
		}
	}
	if name == "CONTROL" {
		return "CTRL", true
	}
	return name, name == "SUPER" || name == "ALT" || name == "SHIFT"
}

// bindKey names the key of a bind. Hyprland reports a key bound by number with
// an empty name, so the number stands in for it.
func bindKey(b hypripc.Bind) string {
	key := strings.TrimSpace(b.Key)
	switch {
	case b.CatchAll:
		return catchAllKey
	case key == "" && b.Keycode > 0:
		return "code:" + strconv.Itoa(b.Keycode)
	default:
		return key
	}
}

// caps lists the labels a UI draws for a combo, one per key.
func (names keyTable) caps(modmask int, key string) []string {
	mods := modifierNames(modmask)
	upper := strings.ToUpper(strings.TrimSpace(key))
	if mod, ok := sidedModifier(upper); ok {
		// Hyprland counts a modifier pressed on its own twice, as SUPER+SUPER_L.
		if !slices.Contains(mods, mod) {
			mods = append(mods, mod)
		}
		return mods
	}
	if upper == "" {
		return mods
	}
	return append(mods, names.label(key))
}

func (names keyTable) label(key string) string {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if named, ok := names[upper]; ok {
		return named.label
	}
	if from, to, ok := strings.Cut(upper, "-"); ok && isDigitKey(from) && isDigitKey(to) {
		return from + "–" + to
	}
	if isHardwareKey(key) {
		return splitWords(strings.TrimSpace(key)[len("XF86"):])
	}
	return upper
}

// splitWords turns "AudioRecord" or "Launch1" into separate words.
func splitWords(name string) string {
	var out strings.Builder
	prevLower := false
	for i, r := range name {
		if i > 0 && prevLower && !unicode.IsLower(r) {
			out.WriteByte(' ')
		}
		out.WriteRune(r)
		prevLower = unicode.IsLower(r)
	}
	return out.String()
}

func isDigitKey(key string) bool {
	return len(key) == 1 && key[0] >= '0' && key[0] <= '9'
}
