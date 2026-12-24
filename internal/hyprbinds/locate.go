package hyprbinds

import (
	"regexp"
	"slices"
	"strings"
)

// Source is one file of the config, under the name its reader knows it by.
type Source struct {
	Name string
	Path string
}

// Place is where a bind is written. Line is 0 when the file is certain and the
// line is not. GroupOnly marks a guess: nothing of the bind was found, only that
// this is the one file whose descriptions name its group.
type Place struct {
	Name      string
	Line      int
	GroupOnly bool
}

// Index answers which file a live bind comes from.
type Index struct {
	files []indexedFile
}

type indexedFile struct {
	name  string
	calls []bindCall
	// texts are the string literals of the file and the lines they stand on.
	texts map[string][]quotedText
}

// quotedText is where a quoted string stands. keyID is the key of the hl.bind
// call around it, "" outside of one or when that key could not be read.
type quotedText struct {
	line  int
	keyID string
}

// bindCall is one hl.bind call, with what could be read of its key and its
// description.
type bindCall struct {
	line int
	key  callKey
	text callText
}

// callKey is the key argument. Without a value only the parts written out are
// known: the call binds them and something more, as a loop over the arrows does.
type callKey struct {
	id    string
	parts []string
}

// callText is the description. With open set it goes on after text with
// something that cannot be read: "Focus " .. dir.
type callText struct {
	text  string
	known bool
	open  bool
}

// unread stands in a key string for a part that cannot be read.
const unread = "\x00"

var (
	luaDescriptionField = regexp.MustCompile(`^description\s*=\s*`)
	groupPrefix         = regexp.MustCompile(`^\s*\[[^\]]*\]\s*`)
	groupName           = regexp.MustCompile(`^\s*\[([^\]|]+)`)
	// groupMark is the mark a prefix may name for its group: "[Games:あそび]". It
	// is the pattern of markWord in internal/menu.
	groupMark = regexp.MustCompile(`\s*:\s*[\p{Han}\p{Hiragana}\p{Katakana}]\pM*(?:[\p{Han}\p{Hiragana}\p{Katakana}ー・]\pM*){0,7}\s*$`)
)

// ReadIndex reads the sources; one that cannot be read is left out.
func ReadIndex(sources []Source, mod string) *Index {
	ix := &Index{}
	for _, source := range sources[:min(len(sources), maxFiles)] {
		if src, ok := readLua(source.Path); ok {
			ix.files = append(ix.files, indexFile(source.Name, src, mod))
		}
	}
	return ix
}

// wanted is the bind Find looks for.
type wanted struct {
	id          string
	keys        []string
	description string
}

// Find names the file that binds combo ("SUPER+SHIFT+T") with this description,
// and only when the text of the config leaves no other: a wrong file is worse
// than none. Two files that offer the same evidence cancel each other.
func (ix *Index) Find(combo, description string) (Place, bool) {
	bind, ok := normalizeBindKeys(combo)
	if !ok {
		return Place{}, false
	}
	want := wanted{id: bind.ID, keys: strings.Split(bind.ID, "+"), description: strings.TrimSpace(description)}
	// How a file can show that it binds this, strongest first. Each gives the
	// lines that do, 0 for a file that is all there is to say.
	for _, linesIn := range []func(indexedFile, wanted) []int{
		indexedFile.sameCall, indexedFile.fittingCall, indexedFile.wholeText,
	} {
		if found := ix.places(want, linesIn); len(found) > 0 {
			return found[0], len(found) == 1
		}
	}
	if found := ix.places(want, indexedFile.groupOnly); len(found) == 1 {
		found[0].GroupOnly = true
		return found[0], true
	}
	return Place{}, false
}

func (ix *Index) places(want wanted, linesIn func(indexedFile, wanted) []int) []Place {
	var found []Place
	for _, f := range ix.files {
		lines := linesIn(f, want)
		if len(lines) == 0 {
			continue
		}
		place := Place{Name: f.name}
		if len(lines) == 1 {
			place.Line = lines[0]
		}
		found = append(found, place)
	}
	return found
}

// sameCall finds the call with this key and this description.
func (f indexedFile) sameCall(want wanted) []int {
	return f.callLines(func(c bindCall) bool {
		return c.key.id == want.id && c.text.known && !c.text.open && c.text.text == want.description
	})
}

// fittingCall finds a call in a loop, or one with a description put together:
// what is written of both fits.
func (f indexedFile) fittingCall(want wanted) []int {
	return f.callLines(func(c bindCall) bool { return c.key.fits(want.id, want.keys) && c.text.fits(want.description) })
}

// wholeText finds the description elsewhere, in a table or handed to a function
// of the user's. A single word may stand in a config for many reasons, so it
// proves nothing, and neither does the description of a call that binds another
// key: the live bind then comes from a place that was not read.
func (f indexedFile) wholeText(want wanted) []int {
	if !strings.Contains(want.description, " ") {
		return nil
	}
	var lines []int
	for _, text := range f.texts[want.description] {
		if text.keyID == "" || text.keyID == want.id {
			lines = append(lines, text.line)
		}
	}
	return lines
}

// groupOnly finds nothing of the bind itself, only that the file's descriptions
// name its group.
func (f indexedFile) groupOnly(want wanted) []int {
	group := groupOf(want.description)
	if group == "" {
		return nil
	}
	for text := range f.texts {
		if groupOf(text) == group {
			return []int{0}
		}
	}
	return nil
}

// groupOf is the group a description names: "windows" for "[Windows|Focus] Left".
func groupOf(description string) string {
	m := groupName.FindStringSubmatch(description)
	if m == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(groupMark.ReplaceAllString(m[1], "")))
}

func (f indexedFile) callLines(match func(bindCall) bool) []int {
	var lines []int
	for _, c := range f.calls {
		if match(c) {
			lines = append(lines, c.line)
		}
	}
	return lines
}

func (k callKey) fits(id string, keys []string) bool {
	if k.id != "" {
		return k.id == id
	}
	return !slices.ContainsFunc(k.parts, func(part string) bool { return !slices.Contains(keys, part) })
}

// fits reports a description that starts as the call's does. The group prefix
// alone proves nothing: every bind of a file may share it.
func (t callText) fits(description string) bool {
	if !t.known {
		return false
	}
	if !t.open {
		return t.text != "" && t.text == description
	}
	return groupPrefix.ReplaceAllString(t.text, "") != "" && strings.HasPrefix(description, t.text)
}

func indexFile(name, src, mod string) indexedFile {
	f := indexedFile{name: name, texts: make(map[string][]quotedText)}
	vars := luaStrings(src, mod)
	var starts, ends []int
	eachBindCall(src, func(at, end int, keyExpr, rest string) {
		f.calls = append(f.calls, bindCall{line: lineAt(src, at), key: readCallKey(keyExpr, vars, mod), text: readCallText(rest)})
		starts, ends = append(starts, at), append(ends, end)
	})
	// keyAt is the key of the call around an offset. Offsets only grow.
	next := 0
	keyAt := func(at int) string {
		for next < len(ends) && ends[next] <= at {
			next++
		}
		if next < len(ends) && starts[next] <= at {
			return f.calls[next].key.id
		}
		return ""
	}
	for i := 0; i < len(src); {
		end := luaSkipLexeme(src, i)
		if end <= i {
			i++
			continue
		}
		if text, ok := plainQuoted(src[i:end]); ok {
			if text = strings.TrimSpace(text); text != "" {
				f.texts[text] = append(f.texts[text], quotedText{line: lineAt(src, i), keyID: keyAt(i)})
			}
		}
		i = end
	}
	return f
}

func lineAt(src string, at int) int { return strings.Count(src[:at], "\n") + 1 }

// plainQuoted returns what a quoted string without escapes says.
func plainQuoted(lexeme string) (string, bool) {
	if len(lexeme) < 2 || (lexeme[0] != '"' && lexeme[0] != '\'') || lexeme[len(lexeme)-1] != lexeme[0] || strings.Contains(lexeme, `\`) {
		return "", false
	}
	return lexeme[1 : len(lexeme)-1], true
}

func readCallKey(expr string, vars map[string]string, mod string) callKey {
	if keys, ok := evalLuaConcat(expr, vars, mod); ok {
		if b, ok := normalizeBindKeys(keys); ok {
			return callKey{id: b.ID}
		}
	}
	var out strings.Builder
	for part := range strings.SplitSeq(expr, "..") {
		value, ok := evalLuaConcat(part, vars, mod)
		if !ok {
			value = unread
		}
		out.WriteString(value)
	}
	var key callKey
	for part := range strings.SplitSeq(out.String(), "+") {
		part = strings.TrimSpace(part)
		if part == "" || strings.Contains(part, unread) {
			continue
		}
		if name := bindModifierName(part); name != "" {
			part = name
		} else {
			part = strings.ToLower(part)
		}
		key.parts = append(key.parts, part)
	}
	return key
}

// readCallText reads the description from what follows the key: the
// dispatcher and, after it, the table of options.
func readCallText(rest string) callText {
	call := "(" + rest + ")"
	_, options, _ := luaCallArgs(call, 0)
	options = strings.TrimSpace(options)
	if options == "" {
		return callText{known: true}
	}
	if options[0] != '{' {
		return callText{}
	}
	for i := 1; i < len(options); {
		if end := luaSkipLexeme(options, i); end > i {
			i = end
			continue
		}
		field := ""
		if !isLuaIdentByte(options[i-1]) {
			field = luaDescriptionField.FindString(options[i:])
		}
		if field == "" {
			i++
			continue
		}
		at := i + len(field)
		if at >= len(options) {
			return callText{}
		}
		end := luaSkipLexeme(options, at)
		text, ok := plainQuoted(options[at:end])
		if !ok {
			return callText{}
		}
		open := strings.HasPrefix(strings.TrimSpace(options[end:]), "..")
		if !open {
			text = strings.TrimSpace(text)
		}
		return callText{text: text, known: true, open: open}
	}
	return callText{known: true}
}
