package deploy

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The keybind check reads Lua as text and never runs it, so it is bounded:
// a huge or deep config costs a few files, not the plan.
const (
	maxBindScanFiles     = 200
	maxBindScanFileBytes = 1 << 20
	maxBindConflicts     = 20
)

// hyprBind is one hl.bind call whose key string could be read statically.
type hyprBind struct {
	id      string // modifiers in a fixed order and the key in lower case: what is compared
	shown   string // the same, spelled for the plan
	comment string // the description literal, if any
}

// findBindConflicts compares the binds of the pack's user.d files with the
// ones already in the user's hypr/ directory. Hyprland runs every bind of a
// key, so a pack that reuses one makes a key do two things. The check is
// static and best-effort: it reads hl.bind("...") calls whose key is made of
// string literals and the modifier variable (k.mod, mainMod), and skips keys
// built in loops or by functions. It only warns.
func (s *Service) findBindConflicts(ops []packOp) []BindConflict {
	hyprDir := filepath.Join(s.deps.ConfigDir, "hypr")
	var packFiles []packOp
	replaced := make(map[string]bool, len(ops))
	for _, op := range ops {
		// A file the plan overwrites stops binding what it binds now, the
		// pack's own file from an earlier apply included.
		replaced[op.dst] = true
		if op.name == hyprUserDirOp {
			packFiles = append(packFiles, op)
		}
	}
	if len(packFiles) == 0 {
		return nil
	}
	mod := hyprModifier(hyprDir)
	existing := existingHyprBinds(hyprDir, mod, replaced)
	var conflicts []BindConflict
	for _, op := range packFiles {
		packFile := hyprUserDirRel + "/" + filepath.Base(op.dst)
		for _, b := range readHyprBinds(op.src, mod) {
			for _, e := range existing[b.id] {
				conflicts = append(conflicts, BindConflict{Keys: b.shown, PackFile: packFile, File: e.file, Description: e.comment})
			}
		}
	}
	slices.SortStableFunc(conflicts, func(a, b BindConflict) int {
		return cmp.Or(strings.Compare(a.Keys, b.Keys), strings.Compare(a.File, b.File))
	})
	if len(conflicts) > maxBindConflicts {
		conflicts = conflicts[:maxBindConflicts]
	}
	return conflicts
}

type existingBind struct {
	file    string // relative to the hypr/ directory
	comment string
}

func existingHyprBinds(hyprDir, mod string, skip map[string]bool) map[string][]existingBind {
	out := make(map[string][]existingBind)
	files := 0
	_ = filepath.WalkDir(hyprDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // an unreadable directory only narrows a best-effort check
		}
		if d.IsDir() || filepath.Ext(path) != ".lua" || skip[path] {
			return nil
		}
		if files++; files > maxBindScanFiles {
			return fs.SkipAll
		}
		rel, relErr := filepath.Rel(hyprDir, path)
		if relErr != nil {
			return nil //nolint:nilerr // WalkDir only yields paths under hyprDir
		}
		for _, b := range readHyprBinds(path, mod) {
			out[b.id] = append(out[b.id], existingBind{file: filepath.ToSlash(rel), comment: b.comment})
		}
		return nil
	})
	return out
}

func readHyprBinds(path, mod string) []hyprBind {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBindScanFileBytes {
		return nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil
	}
	// One line per key and file is enough, however often the file binds it.
	seen := make(map[string]bool)
	var binds []hyprBind
	for _, b := range parseHyprBinds(string(raw), mod) {
		if !seen[b.id] {
			seen[b.id] = true
			binds = append(binds, b)
		}
	}
	return binds
}

// hyprModifier is what k.mod stands for in keybinds/*.lua: the default
// hyprland.lua passes it to them in a table with mod = "SUPER".
func hyprModifier(hyprDir string) string {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(hyprDir, "hyprland.lua")))
	if err == nil {
		if m := luaModField.FindSubmatch(raw); m != nil {
			return string(m[1])
		}
	}
	return "SUPER"
}
