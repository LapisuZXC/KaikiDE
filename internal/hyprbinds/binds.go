// Package hyprbinds reads the keybinds of a Hyprland Lua config as text. It
// never runs the config, so it finds only what is written plainly and says
// nothing about the rest.
package hyprbinds

import (
	"io/fs"
	"os"
	"path/filepath"
)

// The reader is bounded: a huge or deep config costs a few files, not the
// caller's time.
const (
	maxFiles     = 200
	maxFileBytes = 1 << 20
)

// Bind is one hl.bind call whose key string could be read statically.
type Bind struct {
	ID      string // modifiers in a fixed order and the key in lower case: what is compared
	Shown   string // the same, spelled for people
	Comment string // the description literal, if any
}

// FileBind is a bind and the file it stands in.
type FileBind struct {
	Bind
	File string // relative to the directory that was read
}

// ReadDir reads every Lua file under hyprDir but the ones in skip, by bind ID.
func ReadDir(hyprDir, mod string, skip map[string]bool) map[string][]FileBind {
	out := make(map[string][]FileBind)
	files := 0
	_ = filepath.WalkDir(hyprDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // an unreadable directory only narrows a best-effort check
		}
		if d.IsDir() || filepath.Ext(path) != ".lua" || skip[path] {
			return nil
		}
		if files++; files > maxFiles {
			return fs.SkipAll
		}
		rel, relErr := filepath.Rel(hyprDir, path)
		if relErr != nil {
			return nil //nolint:nilerr // WalkDir only yields paths under hyprDir
		}
		for _, b := range ReadFile(path, mod) {
			out[b.ID] = append(out[b.ID], FileBind{Bind: b, File: filepath.ToSlash(rel)})
		}
		return nil
	})
	return out
}

// ReadFile lists the binds of one file, each key once: that is enough,
// however often the file binds it.
func ReadFile(path, mod string) []Bind {
	src, ok := readLua(path)
	if !ok {
		return nil
	}
	seen := make(map[string]bool)
	var binds []Bind
	for _, b := range parseBinds(src, mod) {
		if !seen[b.ID] {
			seen[b.ID] = true
			binds = append(binds, b)
		}
	}
	return binds
}

func readLua(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	return string(raw), err == nil
}

// Modifier is what k.mod stands for in keybinds/*.lua: the default
// hyprland.lua passes it to them in a table with mod = "SUPER".
func Modifier(hyprDir string) string {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(hyprDir, "hyprland.lua")))
	if err == nil {
		if m := luaModField.FindSubmatch(raw); m != nil {
			return string(m[1])
		}
	}
	return "SUPER"
}
