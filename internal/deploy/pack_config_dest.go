package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// maxSkipExamples is how many of the user's files a skipped directory names.
const maxSkipExamples = 3

// collectConfigOps plans the config module. A directory is applied whole or
// not at all: where the user has files of their own it is skipped, unless
// they named it in --replace-config.
//
// One the pack is in already, as the receipt old says, is updated whole or not
// at all; see installedUnit.
func (s *Service) collectConfigOps(rootReal string, old receipt.Receipt, replace []string) ([]packOp, []ConfigSkip, error) {
	dirs, err := packConfigDirs(rootReal)
	if err != nil {
		return nil, nil, err
	}
	// A name the pack does not carry is a typo, and the user believes they
	// allowed something: say so instead of applying less.
	for _, name := range replace {
		if !slices.Contains(dirs, name) {
			return nil, nil, fmt.Errorf("%w: --replace-config=%s: the pack has no %s/%s", ErrInvalidPack, name, packConfigDir, name)
		}
	}
	guard := s.packWriteGuard()
	var ops []packOp
	var skipped []ConfigSkip
	walk := configWalk{rootReal: rootReal}
	for _, dir := range dirs {
		first := len(walk.files)
		if err := walk.walk(filepath.Join(packConfigDir, dir), "", 1); err != nil {
			return nil, nil, err
		}
		files := walk.files[first:]
		if len(files) == 0 {
			continue
		}
		added, skip, err := s.collectConfigDir(guard, old, dir, files, slices.Contains(replace, dir))
		if err != nil {
			return nil, nil, err
		}
		if skip != nil {
			skipped = append(skipped, *skip)
		}
		ops = append(ops, added...)
	}
	return ops, skipped, nil
}

// collectConfigDir plans one directory. The files of a new version it does not
// let in come back as withheld.
func (s *Service) collectConfigDir(guard *writeguard.Guard, old receipt.Receipt, dir string, files []configFile, mayReplace bool) ([]packOp, *ConfigSkip, error) {
	dstDir := filepath.Join(s.deps.ConfigDir, dir)
	unit, err := installedUnit(old, dstDir, files)
	if err != nil {
		return nil, nil, err
	}
	skip, err := unit.skip(s, guard, files, mayReplace)
	if err != nil {
		return nil, nil, err
	}
	ops := configDirOps(dstDir, files, mayReplace)
	if skip == nil {
		return ops, nil, nil
	}
	skip.Dir, skip.Path = dir, dstDir
	if !unit.behind() {
		return nil, skip, nil
	}
	for i := range ops {
		ops[i].withheld = true
	}
	return ops, skip, nil
}

func configDirOps(dstDir string, files []configFile, mayReplace bool) []packOp {
	strategy := packStrategyAdditive
	if mayReplace {
		strategy = packStrategyReplace
	}
	ops := make([]packOp, 0, len(files))
	for _, f := range files {
		ops = append(ops, packOp{
			name:     "config",
			module:   PackModuleConfig,
			strategy: strategy,
			src:      f.src,
			dst:      filepath.Join(dstDir, filepath.FromSlash(f.rel)),
		})
	}
	return ops
}

// configDirSkip decides whether the pack stays out of dstDir, and why.
func configDirSkip(guard *writeguard.Guard, dstDir string, files []configFile, mayReplace bool) (*ConfigSkip, error) {
	// --replace-config does not lift this one: writing through a link would
	// put the pack's files somewhere other than ~/.config/<dir>.
	if reason := configPathObstacle(dstDir, files); reason != "" {
		return &ConfigSkip{Reason: reason}, nil
	}
	if mayReplace {
		return nil, nil
	}
	found, err := userFilesIn(guard, dstDir, files)
	if err != nil || len(found.names) == 0 {
		return nil, err
	}
	return &ConfigSkip{Reason: "you already have files of your own there", Existing: found.names, More: found.more, Replaceable: true}, nil
}

// configPathObstacle looks along every destination path, from dstDir down to
// the file, for something a write must not go through or cannot replace: a
// symlink (a dotfiles checkout linked into ~/.config), a file where the pack
// has a directory, or a directory where it has a file.
func configPathObstacle(dstDir string, files []configFile) string {
	// Directories already found to be real ones; files share most of them.
	realDirs := make(map[string]bool)
	for _, f := range files {
		if reason := obstacleOnPath(dstDir, strings.Split(f.rel, "/"), realDirs); reason != "" {
			return reason
		}
	}
	return ""
}

func obstacleOnPath(dstDir string, parts []string, realDirs map[string]bool) string {
	path := dstDir
	for i := 0; ; i++ {
		isFile := i == len(parts)
		if !realDirs[path] {
			reason, exists := obstacleAt(path, dstDir, isFile)
			if reason != "" || !exists || isFile {
				return reason // nothing there yet means nothing below it either
			}
			realDirs[path] = true
		}
		path = filepath.Join(path, parts[i])
	}
}

func obstacleAt(path, dstDir string, isFile bool) (string, bool) {
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return "", false
	case info.Mode()&os.ModeSymlink != 0:
		return fmt.Sprintf("%s is a symlink, and a pack writes only into the real %s", path, dstDir), true
	case isFile && !info.Mode().IsRegular():
		return fmt.Sprintf("%s is not a regular file, and the pack has a file of that name", path), true
	case !isFile && !info.IsDir():
		return fmt.Sprintf("%s is a file, and the pack has a directory of that name", path), true
	}
	return "", true
}

// userFiles collects up to maxSkipExamples of the user's files in a config
// directory; more says there are others.
type userFiles struct {
	names []string
	more  bool
}

// add reports whether the search may stop: one name too many is enough to
// know there are more.
func (u *userFiles) add(rel string) bool {
	if u.more = len(u.names) == maxSkipExamples; !u.more {
		u.names = append(u.names, rel)
	}
	return u.more
}

// userFilesIn looks at the whole of dstDir, not only at the files the pack
// replaces: a pack's init.lua dropped next to the user's own plugins is a
// different config from either. The files the pack would replace come
// first, because they are the examples worth showing.
func userFilesIn(guard *writeguard.Guard, dstDir string, files []configFile) (userFiles, error) {
	var found userFiles
	targets := make(map[string]bool, len(files))
	for _, f := range files {
		dst := filepath.Join(dstDir, filepath.FromSlash(f.rel))
		targets[dst] = true
		payload, err := os.ReadFile(filepath.Clean(f.src))
		if err != nil {
			return found, fmt.Errorf("read pack file %s: %w", f.src, err)
		}
		// Plan is empty for a missing file, an identical one, and one
		// KaikiDE wrote itself (an earlier apply of this pack).
		if guard.Plan(dst, payload) != "" && found.add(f.rel) {
			return found, nil
		}
	}
	return found, found.addUntouched(guard, dstDir, targets)
}

// addUntouched adds the user's files the pack would not write over.
func (u *userFiles) addUntouched(guard *writeguard.Guard, dstDir string, targets map[string]bool) error {
	err := filepath.WalkDir(dstDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == dstDir && errors.Is(walkErr, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return walkErr
		}
		if d.IsDir() || targets[path] || isKaikiFile(guard, path, d) {
			return nil
		}
		rel, _ := filepath.Rel(dstDir, path)
		if u.add(filepath.ToSlash(rel)) {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("look for your files in %s: %w", dstDir, err)
	}
	return nil
}

// isKaikiFile reports a file that is not the user's although the pack does
// not carry it: a backup the guard kept, what a killed write left, or KaikiDE's own output such as a
// theme target's file. Only a regular file is opened to find out; a pipe or
// a socket in the user's directory is theirs, and reading one would hang.
func isKaikiFile(guard *writeguard.Guard, path string, d fs.DirEntry) bool {
	if strings.Contains(d.Name(), writeguard.BackupSuffix) || (d.Type().IsRegular() && atomicfile.IsTemp(d.Name())) {
		return true
	}
	return d.Type().IsRegular() && guard.Owns(path)
}
