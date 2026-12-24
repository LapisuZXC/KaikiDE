package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// This file records what a pack shares with the user and with other packs: the
// package lists and config directories with files of the user's in them. A
// removal can only take out what is known to be the pack's.

// claimLists notes the lines the apply brings to the package lists. unknown
// says the pack is installed and its receipt does not have them.
func (c *packClaim) claimLists(old receipt.Receipt, unknown bool, rep *PackReport) error {
	c.oldLists = unknown
	c.rec.ListsRecorded = !unknown || slices.Contains(rep.Modules, PackModulePackages)
	c.rec.Lists = slices.Clone(old.Lists)
	for _, op := range c.ops {
		if op.owned() {
			continue
		}
		raw, err := os.ReadFile(filepath.Clean(op.src))
		if err != nil {
			return fmt.Errorf("read pack file %s: %w", op.src, err)
		}
		now, err := readVersion(op.dst)
		if err != nil {
			return fmt.Errorf("read existing package list %s: %w", op.dst, err)
		}
		list := c.list(op.dst)
		have, brought := listLines(now.data), listLines(raw)
		list.Added = union(list.Added, without(brought, have))
		if !op.mergeLines {
			list.Dropped = union(list.Dropped, without(have, slices.Concat(brought, list.Lines)))
		}
		list.Lines = union(list.Lines, brought)
		c.brought = append(c.brought, receipt.List{Path: op.dst, Lines: brought})
	}
	return nil
}

// list is the record of the list at path, added when there is none.
func (c *packClaim) list(path string) *receipt.List {
	i := slices.IndexFunc(c.rec.Lists, func(l receipt.List) bool { return l.Path == path })
	if i < 0 {
		c.rec.Lists = append(c.rec.Lists, receipt.List{Path: path, Lines: []string{}})
		i = len(c.rec.Lists) - 1
	}
	return &c.rec.Lists[i]
}

// adoptLists finds in the snapshots which lines earlier runs of the pack added,
// for a pack from before the receipt kept them.
func (c *packClaim) adoptLists(runs []earlierPackRun) error {
	if !c.oldLists && len(runs) == 0 {
		return nil
	}
	for i := range c.rec.Lists {
		list := &c.rec.Lists[i]
		now, err := readVersion(list.Path)
		if err != nil {
			return err
		}
		list.Added = union(list.Added, intersect(linesAddedBy(runs, list.Path, listLines(now.data)), list.Lines))
	}
	return nil
}

// linesAddedBy compares the list at path before and after each earlier run of
// the pack, newest first; after is the list as it is now.
func linesAddedBy(runs []earlierPackRun, path string, after []string) []string {
	var added []string
	for _, run := range runs {
		entry, ok := run.lists[path]
		if !ok {
			continue
		}
		version, err := entry.before(run.dir)
		if err != nil {
			break // nothing older can be compared with it
		}
		before := listLines(version.data)
		if run.same && !run.closed {
			added = union(added, without(after, before))
		}
		after = before
	}
	return added
}

func union(a, b []string) []string { return append(slices.Clone(a), without(b, a)...) }

func without(lines, drop []string) []string {
	return slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return slices.Contains(drop, l) })
}

func intersect(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(l string) bool { return !slices.Contains(b, l) })
}

// configUnit is the ~/.config/<dir> a file of the config module is in.
func (s *Service) configUnit(path string) string {
	rel, err := filepath.Rel(s.deps.ConfigDir, path)
	if err != nil {
		return filepath.Dir(path)
	}
	dir, _, _ := strings.Cut(rel, string(filepath.Separator))
	return filepath.Join(s.deps.ConfigDir, dir)
}

// sharedConfigDirs lists the user's files next to which the pack puts its own
// the first time it writes to a directory. They do not depend on the pack, so
// they do not keep it there, as a file the user adds later does.
func (s *Service) sharedConfigDirs(ops []packOp, old receipt.Receipt) ([]receipt.ConfigDir, error) {
	shared := slices.Clone(old.ConfigDirs)
	guard := s.packWriteGuard()
	units := make(map[string]map[string]bool)
	known := s.knownConfigUnits(old)
	for _, op := range ops {
		if op.module != PackModuleConfig {
			continue
		}
		unit := s.configUnit(op.dst)
		if units[unit] == nil {
			units[unit] = make(map[string]bool)
		}
		units[unit][op.dst] = true
		if _, err := os.Lstat(op.dst); err == nil && guard.Owns(op.dst) {
			known[unit] = true // the pack was here before it had a receipt
		}
	}
	for unit, targets := range units {
		if known[unit] {
			continue
		}
		beside, err := foreignFiles(guard, unit, targets)
		if err != nil {
			return nil, err
		}
		if len(beside) > 0 {
			shared = append(shared, receipt.ConfigDir{Path: unit, Beside: beside})
		}
	}
	slices.SortFunc(shared, func(a, b receipt.ConfigDir) int { return strings.Compare(a.Path, b.Path) })
	return shared, nil
}

// knownConfigUnits are the directories the receipt says the pack is in already.
func (s *Service) knownConfigUnits(old receipt.Receipt) map[string]bool {
	known := make(map[string]bool)
	for _, f := range old.Files {
		if f.Module == PackModuleConfig {
			known[s.configUnit(f.Path)] = true
		}
	}
	for _, d := range old.ConfigDirs {
		known[d.Path] = true
	}
	return known
}

// foreignFiles are the files in dir that are neither in own nor KaikiDE's.
func foreignFiles(guard *writeguard.Guard, dir string, own map[string]bool) ([]string, error) {
	var found []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if path == dir && errors.Is(walkErr, fs.ErrNotExist) {
			return filepath.SkipAll
		}
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || own[path] || isKaikiFile(guard, path, d) {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		found = append(found, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("look for your files in %s: %w", dir, err)
	}
	return found, nil
}

// packFileChanged reports whether the user changed the file since a pack wrote
// it. A rewrite of KaikiDE's own, such as a theme switch, is no change.
func packFileChanged(guard *writeguard.Guard, f receipt.File) bool {
	path := f.Standing()
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return true
	}
	now, err := readVersion(path)
	return err != nil || (now.exists && !f.Wrote(sha256Hex(now.data)) && !guard.Recorded(path))
}

// copyPriors gives packs the earlier versions they take over from others.
func (s *Service) copyPriors(copies []receipt.PriorCopy) error {
	for _, c := range copies {
		data, err := s.receipts().ReadPrior(c.From, c.Prior)
		if err != nil {
			return fmt.Errorf("read what pack %s replaced: %w", c.From, err)
		}
		if _, err := s.receipts().KeepPrior(c.To, data, c.Prior.Mode); err != nil {
			return err
		}
	}
	return nil
}
