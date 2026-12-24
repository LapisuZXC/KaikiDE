package deploy

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// configUnitState is a ~/.config/<dir> as the receipt of the pack knows it. Its
// files work together, so half of a new version among edited files of the old one
// would be worse than either.
type configUnitState struct {
	dir string
	// has are the pack's files there, none when the pack is not in it.
	has []receipt.File
	// current says the new version of the pack changes nothing there.
	current bool
	// mine are the files the user had there and kept when they let the pack in.
	mine map[string]bool
}

func installedUnit(old receipt.Receipt, dir string, files []configFile) (unit configUnitState, err error) {
	unit = configUnitState{dir: dir, mine: make(map[string]bool)}
	for _, f := range old.Files {
		if f.Module == PackModuleConfig && isBelow(f.Path, dir) {
			unit.has = append(unit.has, f)
		}
	}
	for _, d := range old.ConfigDirs {
		for _, rel := range d.Beside {
			unit.mine[filepath.Join(d.Path, filepath.FromSlash(rel))] = d.Path == dir
		}
	}
	unit.current, err = unit.holds(files)
	return unit, err
}

// holds reports whether files are what the receipt says the pack has there.
func (u configUnitState) holds(files []configFile) (bool, error) {
	if len(u.has) != len(files) {
		return false, nil
	}
	for _, file := range files {
		path := filepath.Join(u.dir, filepath.FromSlash(file.rel))
		payload, err := os.ReadFile(filepath.Clean(file.src))
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(u.has, func(f receipt.File) bool {
			return f.Path == path && f.SHA256 == sha256Hex(payload) && len(f.Earlier) == 0
		}) {
			return false, nil
		}
	}
	return true, nil
}

// behind says the pack is in the directory with another version than the new one.
func (u configUnitState) behind() bool { return len(u.has) > 0 && !u.current }

func (u configUnitState) skip(s *Service, guard *writeguard.Guard, files []configFile, mayReplace bool) (*ConfigSkip, error) {
	if len(u.has) == 0 {
		return configDirSkip(guard, u.dir, files, mayReplace)
	}
	if reason := configPathObstacle(u.dir, files); reason != "" {
		return &ConfigSkip{Reason: reason}, nil
	}
	if mayReplace || u.current {
		return nil, nil // edited files stay one by one, and the rest is as it was
	}
	changed, err := s.changedInUnit(guard, u, files)
	if err != nil {
		return &ConfigSkip{Reason: err.Error()}, nil
	}
	if len(changed) == 0 {
		return nil, nil
	}
	return &ConfigSkip{
		Reason:   "you changed it since the pack wrote it, and the pack has a new version",
		Existing: changed[:min(len(changed), maxSkipExamples)], More: len(changed) > maxSkipExamples, Replaceable: true,
	}, nil
}

// changedInUnit lists what the user did in the directory after the pack: files
// they edited, then files they added.
func (s *Service) changedInUnit(guard *writeguard.Guard, u configUnitState, files []configFile) ([]string, error) {
	var changed []string
	for _, f := range u.has {
		if s.editedByUser(guard, f) {
			rel, _ := filepath.Rel(u.dir, f.Path)
			changed = append(changed, filepath.ToSlash(rel))
		}
	}
	known, err := s.filesOfPacks()
	if err != nil {
		return nil, err
	}
	for path, here := range u.mine {
		known[path] = known[path] || here
	}
	for _, file := range files {
		path := filepath.Join(u.dir, filepath.FromSlash(file.rel))
		if payload, err := os.ReadFile(filepath.Clean(file.src)); err == nil && u.mine[path] && guard.Plan(path, payload) != "" {
			known[path] = false // the new version would take the place of a file they kept
		}
	}
	added, err := foreignFiles(guard, u.dir, known)
	return append(changed, added...), err
}

func (s *Service) filesOfPacks() (map[string]bool, error) {
	paths := make(map[string]bool)
	all, _, err := s.receipts().List()
	for _, r := range all {
		for _, f := range r.Files {
			paths[f.Path] = true
		}
	}
	return paths, err
}
