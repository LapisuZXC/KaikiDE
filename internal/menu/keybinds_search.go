package menu

import (
	"slices"
	"strings"
	"unicode"
)

// Match ranks, best first. A key outranks a word because "what is on T?" is the
// question the reference is opened with.
const (
	rankKey = iota
	rankKeyPrefix
	rankWord
	rankGroup
	rankInside
	rankNone
)

// FilterKeybinds keeps the entries that match every word of the query, best
// match first and config order within a rank. An empty query keeps everything.
func FilterKeybinds(entries []KeybindEntry, query string) []KeybindEntry {
	tokens := queryTokens(query)
	if len(tokens) == 0 {
		return entries
	}
	if found := rankKeybinds(entries, tokens); len(found) > 0 {
		return found
	}
	// Nothing matched: the words may have been typed with the wrong layout on.
	latin := queryTokens(toLatinLayout(query))
	if slices.Equal(latin, tokens) {
		return []KeybindEntry{}
	}
	return rankKeybinds(entries, latin)
}

func queryTokens(query string) []string {
	lower := strings.ToLower(strings.TrimSpace(query))
	tokens := strings.FieldsFunc(lower, func(r rune) bool { return r == '+' || unicode.IsSpace(r) })
	if len(tokens) == 0 && lower != "" {
		return []string{"+"}
	}
	return tokens
}

func rankKeybinds(entries []KeybindEntry, tokens []string) []KeybindEntry {
	keys := namedKeys()
	type scored struct {
		entry KeybindEntry
		score int
	}
	found := make([]scored, 0, len(entries))
	for _, entry := range entries {
		if score, ok := scoreKeybind(entry, tokens, keys); ok {
			found = append(found, scored{entry, score})
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int { return a.score - b.score })
	out := make([]KeybindEntry, 0, len(found))
	for _, f := range found {
		out = append(out, f.entry)
	}
	return out
}

func scoreKeybind(entry KeybindEntry, tokens []string, keys keyTable) (int, bool) {
	names, aliases := searchKeys(entry, keys)
	score := 0
	for _, token := range tokens {
		rank := tokenRank(entry, names, aliases, token)
		if rank == rankNone {
			return 0, false
		}
		score += rank
	}
	return score, true
}

// tokenRank only looks at what a row shows: its keys, action, group and tags. A
// hit in a hidden field would list a row for no visible reason.
func tokenRank(entry KeybindEntry, names, aliases []string, token string) int {
	if slices.Contains(names, token) || slices.Contains(aliases, token) {
		return rankKey
	}
	runes := []rune(token)
	ideographic := unicode.In(runes[0], unicode.Han, unicode.Hiragana, unicode.Katakana)
	if len(runes) == 1 && !ideographic {
		// One letter names a key; as part of a word it would match nearly every row.
		return rankNone
	}
	if anyHasPrefix(names, token) {
		return rankKeyPrefix
	}
	return textRank(entry, token, ideographic || len(runes) >= 3)
}

// textRank matches words from their start, and anywhere when inside is set.
func textRank(entry KeybindEntry, token string, inside bool) int {
	action := strings.ToLower(entry.Action)
	about := strings.ToLower(strings.Join([]string{entry.Group, entry.Subgroup, entry.Submap, entry.Trigger}, " "))
	switch {
	case anyHasPrefix(words(action), token):
		return rankWord
	case anyHasPrefix(words(about), token):
		return rankGroup
	case inside && strings.Contains(action+" "+about, token):
		return rankInside
	default:
		return rankNone
	}
}

// searchKeys returns the names of an entry's keys, raw and as drawn, and the
// aliases. Aliases match only whole: "me" on the way to "menu" is not Meta.
func searchKeys(entry KeybindEntry, keys keyTable) (names, aliases []string) {
	for _, raw := range strings.Split(entry.Keys, "+") {
		if raw == "" {
			continue
		}
		if raw == arrowsKey {
			names = append(names, "arrow", "arrows")
			for _, arrow := range arrowKeys() {
				names = append(names, strings.ToLower(arrow), strings.ToLower(keys.label(arrow)))
			}
			continue
		}
		label := keys.label(raw)
		names = append(names, strings.ToLower(raw), strings.ToLower(label))
		names = append(names, strings.Fields(strings.ToLower(label))...)
		aliases = append(aliases, keys[raw].aliases...)
		if from, to, ok := strings.Cut(raw, "-"); ok && isDigitKey(from) && isDigitKey(to) {
			for digit := digitPosition(from); digit <= digitPosition(to); digit++ {
				names = append(names, digitKey(digit))
			}
		}
	}
	return names, aliases
}

func words(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func anyHasPrefix(texts []string, prefix string) bool {
	return slices.ContainsFunc(texts, func(text string) bool { return strings.HasPrefix(text, prefix) })
}

// The same physical keys on the Russian and the US layout. Other layouts would
// need the user's xkb keymap, which kaikid does not read.
const (
	russianKeys = "йцукенгшщзхъфывапролджэячсмитьбю.ё"
	latinKeys   = "qwertyuiop[]asdfghjkl;'zxcvbnm,./`"
)

func toLatinLayout(text string) string {
	latin := []rune(latinKeys)
	from := []rune(russianKeys)
	return strings.Map(func(r rune) rune {
		if i := slices.Index(from, r); i >= 0 {
			return latin[i]
		}
		return r
	}, strings.ToLower(text))
}
