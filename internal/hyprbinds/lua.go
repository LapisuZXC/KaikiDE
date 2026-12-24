package hyprbinds

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// What follows reads just enough Lua to find hl.bind calls: comments,
// strings and brackets, so a bind inside a comment or a shell command is not
// taken for one.

var (
	luaStringAssign = regexp.MustCompile(`(?m)^\s*(?:local\s+)?([A-Za-z_]\w*)\s*=\s*"([^"\\]*)"\s*;?\s*$`)
	luaModField     = regexp.MustCompile(`\bmod\s*=\s*"([^"\\]*)"`)
	luaDescription  = regexp.MustCompile(`\bdescription\s*=\s*"([^"]*)"`)
	luaBindCall     = regexp.MustCompile(`^hl\.bind\s*\(`)
	// bindKeyName is one part of a key string. The parts are printed in the
	// plan and may come from a pack, so nothing but a plain name passes.
	bindKeyName = regexp.MustCompile(`^[A-Za-z0-9_:]{1,40}$`)
)

// parseBinds finds the hl.bind calls of one Lua file whose key can be read.
func parseBinds(src, mod string) []Bind {
	vars := luaStrings(src, mod)
	var binds []Bind
	eachBindCall(src, func(_, _ int, keyExpr, rest string) {
		if b, ok := newBind(keyExpr, rest, vars, mod); ok {
			binds = append(binds, b)
		}
	})
	return binds
}

// luaStrings are the string variables a key may be put together from.
func luaStrings(src, mod string) map[string]string {
	vars := map[string]string{"mainMod": mod}
	for _, m := range luaStringAssign.FindAllStringSubmatch(src, -1) {
		vars[m[1]] = m[2]
	}
	return vars
}

// eachBindCall visits the hl.bind calls outside comments and strings.
func eachBindCall(src string, visit func(at, end int, keyExpr, rest string)) {
	for i := 0; i < len(src); {
		if end := luaSkipLexeme(src, i); end > i {
			i = end
			continue
		}
		call := ""
		if i == 0 || !isLuaIdentByte(src[i-1]) {
			call = luaBindCall.FindString(src[i:])
		}
		if call == "" {
			i++
			continue
		}
		keyExpr, rest, end := luaCallArgs(src, i+len(call)-1)
		visit(i, end, keyExpr, rest)
		i = end
	}
}

// luaSkipLexeme returns the end of the comment or string that starts at i,
// or i when neither starts there.
func luaSkipLexeme(src string, i int) int {
	switch {
	case strings.HasPrefix(src[i:], "--"):
		if end, ok := luaLongBracketEnd(src, i+2); ok {
			return end
		}
		if nl := strings.IndexByte(src[i:], '\n'); nl >= 0 {
			return i + nl + 1
		}
		return len(src)
	case src[i] == '"' || src[i] == '\'':
		return luaQuotedEnd(src, i)
	}
	if end, ok := luaLongBracketEnd(src, i); ok {
		return end
	}
	return i
}

func luaQuotedEnd(src string, i int) int {
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case src[i], '\n':
			return j + 1
		}
	}
	return len(src)
}

// luaLongBracketEnd reads a [[...]] or [==[...]==] that starts at i.
func luaLongBracketEnd(src string, i int) (int, bool) {
	if i >= len(src) || src[i] != '[' {
		return 0, false
	}
	j := i + 1
	for j < len(src) && src[j] == '=' {
		j++
	}
	if j >= len(src) || src[j] != '[' {
		return 0, false
	}
	closer := "]" + src[i+1:j] + "]"
	end := strings.Index(src[j+1:], closer)
	if end < 0 {
		return len(src), true
	}
	return j + 1 + end + len(closer), true
}

// luaCallArgs splits the call whose "(" is at open into its first argument
// and the rest, and returns where the call ends.
func luaCallArgs(src string, open int) (first, rest string, end int) {
	depth, comma := 0, -1
	for i := open; i < len(src); i++ {
		if skip := luaSkipLexeme(src, i); skip > i {
			i = skip - 1
			continue
		}
		switch src[i] {
		case '(', '{', '[':
			depth++
		case ')', '}', ']':
			depth--
		case ',':
			if depth == 1 && comma < 0 {
				comma = i
			}
		}
		if depth > 0 {
			continue
		}
		if comma < 0 {
			return src[open+1 : i], "", i + 1
		}
		return src[open+1 : comma], src[comma+1 : i], i + 1
	}
	return "", "", len(src)
}

func isLuaIdentByte(c byte) bool {
	return c == '_' || c == '.' || c == ':' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func newBind(keyExpr, rest string, vars map[string]string, mod string) (Bind, bool) {
	keys, ok := evalLuaConcat(keyExpr, vars, mod)
	if !ok {
		return Bind{}, false
	}
	b, ok := normalizeBindKeys(keys)
	if !ok {
		return Bind{}, false
	}
	if m := luaDescription.FindStringSubmatch(rest); m != nil {
		// The description goes into a line of the plan; a control character
		// in it could rewrite what the terminal shows.
		b.Comment = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, m[1])
	}
	return b, true
}

// evalLuaConcat reads `"literal" .. name .. 'literal'`. A name is a string
// variable of the same file or the modifier (k.mod, mainMod); anything else,
// a loop variable for one, makes the key unknown.
func evalLuaConcat(expr string, vars map[string]string, mod string) (string, bool) {
	var out strings.Builder
	for part := range strings.SplitSeq(expr, "..") {
		part = strings.TrimSpace(part)
		switch {
		case len(part) >= 2 && (part[0] == '"' || part[0] == '\'') && part[len(part)-1] == part[0]:
			out.WriteString(part[1 : len(part)-1])
		case strings.HasSuffix(part, ".mod"):
			out.WriteString(mod)
		default:
			value, ok := vars[part]
			if !ok {
				return "", false
			}
			out.WriteString(value)
		}
	}
	return out.String(), true
}

// normalizeBindKeys turns "shift + SUPER + o" into SUPER+SHIFT+O, so the
// order and case the two files happen to use do not hide a match.
func normalizeBindKeys(keys string) (Bind, bool) {
	var mods []string
	key := ""
	for part := range strings.SplitSeq(keys, "+") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !bindKeyName.MatchString(part) {
			return Bind{}, false
		}
		if name := bindModifierName(part); name != "" {
			mods = append(mods, name)
			continue
		}
		if key != "" {
			return Bind{}, false
		}
		key = part
	}
	if key == "" {
		return Bind{}, false
	}
	slices.SortFunc(mods, func(a, b string) int {
		const order = "SUPER CTRL ALT SHIFT"
		return strings.Index(order, a) - strings.Index(order, b)
	})
	mods = slices.Compact(mods)
	shownKey := key
	if len(key) == 1 {
		shownKey = strings.ToUpper(key)
	}
	return Bind{
		ID:    strings.Join(append(slices.Clone(mods), strings.ToLower(key)), "+"),
		Shown: strings.Join(append(mods, shownKey), "+"),
	}, true
}

// bindModifierName gives the one spelling of a modifier, or "" for a key.
func bindModifierName(part string) string {
	switch strings.ToUpper(part) {
	case "SUPER", "WIN", "LOGO", "MOD4":
		return "SUPER"
	case "CTRL", "CONTROL":
		return "CTRL"
	case "ALT", "MOD1":
		return "ALT"
	case "SHIFT":
		return "SHIFT"
	}
	return ""
}
