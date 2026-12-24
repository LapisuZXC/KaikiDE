package deploy

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/hyprbinds"
)

// maxBindConflicts keeps the plan readable.
const maxBindConflicts = 20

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
	mod := hyprbinds.Modifier(hyprDir)
	existing := hyprbinds.ReadDir(hyprDir, mod, replaced)
	var conflicts []BindConflict
	for _, op := range packFiles {
		packFile := hyprUserDirRel + "/" + filepath.Base(op.dst)
		for _, b := range hyprbinds.ReadFile(op.src, mod) {
			for _, e := range existing[b.ID] {
				conflicts = append(conflicts, BindConflict{Keys: b.Shown, PackFile: packFile, File: e.File, Description: e.Comment})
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
