package deploy

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// This file deals with what an earlier version of a pack had and this one has
// not: files and package names. They go by the rules of a removal, as if they had
// been a pack of their own.

// recorded reports whether the pack is installed, so that even a version without
// a single file has something to do. What Load cannot read is refused later.
func (s *Service) recorded(name string) bool {
	_, known, err := s.packRecord(name)
	return known || err != nil
}

// leftOut reports whether this run says nothing about a file: --only leaves its
// module out, or its config directory was skipped. Then it is not dropped.
func (c *packClaim) leftOut(rep *PackReport) func(module, path string) bool {
	return func(module, path string) bool {
		if !slices.Contains(c.ran, module) {
			return true
		}
		return module == PackModuleConfig && slices.ContainsFunc(rep.ConfigSkipped, func(skip ConfigSkip) bool { return isBelow(path, skip.Path) })
	}
}

// stays reports a file the pack had and still has after this run.
func (c *packClaim) stays(f receipt.File, leftOut func(module, path string) bool) bool {
	return c.written[f.Path] != "" || leftOut(f.Module, f.Path) || c.servesKeptPlugin(f)
}

// servesKeptPlugin reports a file of a plugin whose manifest stays as the user
// edited it: that one may name the file, and without it nothing of the plugin
// would load. It goes once the pack's manifest is taken.
func (c *packClaim) servesKeptPlugin(f receipt.File) bool {
	return f.Module == PackModulePlugins && slices.ContainsFunc(c.ops, func(op packOp) bool {
		return op.keep && op.dst == filepath.Join(filepath.Dir(f.Path), plugin.ManifestName)
	})
}

func isBelow(path, dir string) bool {
	return len(path) > len(dir) && path[:len(dir)] == dir && os.IsPathSeparator(path[len(dir)])
}

func (s *Service) planDropped(claim *packClaim, old receipt.Receipt, opts PackOptions, rep *PackReport) error {
	leftOut := claim.leftOut(rep)
	goes := func(f receipt.File) bool { return !claim.stays(f, leftOut) }
	rem := claim.dropped
	rem.rec = receipt.Receipt{Name: old.Name, Status: old.Status, Enabled: old.Enabled, CreatedDirs: old.CreatedDirs, ConfigDirs: old.ConfigDirs, ListsRecorded: true}
	if old.Name == "" {
		rem.rec.Name = claim.rec.Name
	}
	for _, f := range old.Files {
		if goes(f) {
			rem.rec.Files = append(rem.rec.Files, f)
		}
	}
	if !leftOut(PackModulePackages, "") {
		rem.rec.Lists = claim.droppedNames(old)
	}
	others, err := s.othersAfter(claim)
	if err != nil {
		return err
	}
	sub := RemoveReport{DryRun: opts.DryRun}
	if err := s.planDroppedFiles(claim, others, &sub); err != nil {
		return err
	}
	unsure := rem.takeOutUnsure()
	rem.goes = func(f receipt.File) bool { return goes(f) && !slices.Contains(unsure, f.Path) }
	if err := s.planDroppedRest(claim, others, &sub); err != nil {
		return err
	}
	rep.addDropped(&sub)
	return nil
}

// othersAfter are the other packs as this apply leaves them before anything is
// dropped.
func (s *Service) othersAfter(claim *packClaim) ([]receipt.Receipt, error) {
	all, _, err := s.packRecords()
	others := slices.DeleteFunc(all, func(r receipt.Receipt) bool { return r.Name == claim.rec.Name })
	for i := range others {
		for _, loser := range claim.losers {
			if loser.Name == others[i].Name {
				others[i] = loser
			}
		}
	}
	return others, err
}

func (s *Service) planDroppedFiles(claim *packClaim, others []receipt.Receipt, sub *RemoveReport) (err error) {
	rem, guard := claim.dropped, s.packWriteGuard()
	var still []string
	for _, op := range claim.ops {
		if op.module == PackModuleConfig {
			still = union(still, []string{s.configUnit(op.dst)})
		}
	}
	if rem.steps, err = s.planFileSteps(guard, rem.rec, others, still, sub); err != nil {
		return err
	}
	// Someone who asks for the pack's version of a directory gets it without the
	// files it no longer has, and keeps their edits of those elsewhere.
	for i := range rem.steps {
		st := &rem.steps[i]
		if st.action != removeKeep || st.unsure || !slices.Contains(still, s.configUnit(st.file.Path)) {
			continue
		}
		st.action = removeSave
		if st.savedAs, st.saved, err = s.receipts().Free(claim.rec.Name, s.nameInPack(st.file.Path), st.now.data, nil); err != nil {
			return err
		}
		sub.Kept = slices.DeleteFunc(sub.Kept, func(k KeptFile) bool { return k.Path == st.file.Path })
	}
	return nil
}

// takeOutUnsure leaves the files that could not be judged with the pack, for a
// later apply to try again.
func (rem *removal) takeOutUnsure() []string {
	var paths []string
	for _, st := range rem.steps {
		if st.unsure {
			paths = append(paths, st.file.Path)
		}
	}
	rem.steps = slices.DeleteFunc(rem.steps, func(st removeStep) bool { return st.unsure })
	rem.rec.Files = slices.DeleteFunc(rem.rec.Files, func(f receipt.File) bool { return slices.Contains(paths, f.Path) })
	return paths
}

// planDroppedRest is planRemoval but for the files.
func (s *Service) planDroppedRest(claim *packClaim, others []receipt.Receipt, sub *RemoveReport) error {
	rem := claim.dropped
	rem.plugins = slices.ContainsFunc(rem.rec.Files, func(f receipt.File) bool { return f.Module == PackModulePlugins })
	done := claim.withoutDropped()
	rem.stays = done.Files
	after := rem.handOver(others, s.movesAside, sub)
	if err := s.settlePlugins(rem, after); err != nil {
		return err
	}
	// Another file of a plugin may be all that went.
	rem.pluginsOn = slices.DeleteFunc(rem.pluginsOn, func(name string) bool {
		return slices.ContainsFunc(done.Files, func(f receipt.File) bool { return s.pluginOf(f) == name })
	})
	// The names the pack still brings are needed, as those of another pack are.
	s.planLists(rem, append(slices.Clone(others), receipt.Receipt{Name: claim.rec.Name, Lists: claim.brought}), sub)
	for _, l := range claim.brought {
		names := packageNames(l.Lines)
		sub.Packages, sub.AURPackages = without(sub.Packages, names), without(sub.AURPackages, names)
	}
	rem.keepChanged(others, after)
	rem.findUnusedCopies(s.receipts())
	rem.findLeftOff(others, after)
	needed := s.copiesNeeded(append(slices.Clone(after), done))
	rem.drop = slices.DeleteFunc(rem.drop, func(path string) bool { return needed[path] })
	if err := s.moveEditsAside(rem, after, sub); err != nil {
		return err
	}
	s.noteTargets(rem, sub)
	return nil
}

// copiesNeeded are the paths of the saved copies the records name.
func (s *Service) copiesNeeded(all []receipt.Receipt) map[string]bool {
	needed := make(map[string]bool)
	for _, r := range all {
		for _, f := range r.Files {
			own := receipt.Taken{Pack: r.Name, File: f}
			for link := &own; link != nil; link = link.File.TakenFrom {
				if link.File.Prior != nil {
					needed[s.receipts().PriorPath(link.Pack, *link.File.Prior)] = true
				}
			}
		}
	}
	return needed
}

// droppedNames is what a removal would find in the receipt if it held only the
// package names this version no longer brings.
func (c *packClaim) droppedNames(old receipt.Receipt) []receipt.List {
	var lists []receipt.List
	for _, l := range old.Lists {
		i := slices.IndexFunc(c.brought, func(b receipt.List) bool { return b.Path == l.Path })
		if i < 0 {
			lists = append(lists, l)
		} else if gone := without(l.Lines, c.brought[i].Lines); len(gone) > 0 {
			lists = append(lists, receipt.List{Path: l.Path, Lines: gone, Added: intersect(l.Added, gone)})
		}
	}
	return lists
}

// withoutDropped is the receipt as it is once the apply is done.
func (c *packClaim) withoutDropped() receipt.Receipt {
	done := c.rec
	done.Status, done.Open = receipt.StatusInstalled, nil
	done.Files = slices.DeleteFunc(slices.Clone(c.rec.Files), func(f receipt.File) bool {
		return c.dropped.goes != nil && c.dropped.goes(f)
	})
	for i := range done.Files {
		if c.written[done.Files[i].Path] != "" {
			done.Files[i].Earlier = nil
		}
	}
	done.Lists = nil
	for _, l := range c.rec.Lists {
		for _, gone := range c.dropped.rec.Lists {
			if gone.Path == l.Path {
				l.Lines, l.Added = without(l.Lines, gone.Lines), without(l.Added, gone.Lines)
			}
		}
		if len(l.Lines) > 0 || slices.ContainsFunc(c.brought, func(b receipt.List) bool { return b.Path == l.Path }) {
			done.Lists = append(done.Lists, l)
		}
	}
	return done
}

// removeDropped carries the removal out before the files are written: a name
// taken out of a package list goes from the list as the user has it.
func (s *Service) removeDropped(claim *packClaim, rep *PackReport) error {
	sub := RemoveReport{DryRun: rep.DryRun}
	err := s.runRemoveSteps(claim.dropped, &sub)
	rep.addDropped(&sub)
	return err
}

func (rep *PackReport) addDropped(sub *RemoveReport) {
	rep.Actions = append(rep.Actions, sub.Actions...)
	rep.Kept, rep.KeptDirs = append(rep.Kept, sub.Kept...), append(rep.KeptDirs, sub.KeptDirs...)
	rep.Saved, rep.Returned = append(rep.Saved, sub.Saved...), append(rep.Returned, sub.Returned...)
	rep.Removed += sub.Removed
	rep.DroppedPackages = append(rep.DroppedPackages, sub.Packages...)
	rep.DroppedAURPackages = append(rep.DroppedAURPackages, sub.AURPackages...)
	rep.Notes = append(rep.Notes, sub.Notes...)
}

// droppedTargets leaves out what the snapshot has already: a package list is
// both cleaned and written.
func (s *Service) droppedTargets(claim *packClaim, have []snapshotTarget) []snapshotTarget {
	return slices.DeleteFunc(s.removalTargets(claim.dropped), func(t snapshotTarget) bool {
		return t.receipt || slices.ContainsFunc(have, func(h snapshotTarget) bool { return h.path == t.path })
	})
}

// recordsChanged names the packs whose receipts the apply writes.
func (c *packClaim) recordsChanged() []string {
	names := []string{c.rec.Name}
	for _, r := range slices.Concat(c.losers, c.dropped.others) {
		names = union(names, []string{r.Name})
	}
	return names
}

func (c *packClaim) changesPlugins() bool { return hasPluginOps(c.ops) || c.dropped.plugins }

func (rem *removal) changesFont(s *Service) bool {
	return slices.ContainsFunc(rem.steps, func(st removeStep) bool { return st.changes() && s.isPackFont(st.file.Path) })
}

// dropUnusedCopies asks the saved receipts once more: a file written for the
// first time may have replaced content that is kept as the same copy.
func (s *Service) dropUnusedCopies(rem *removal) error {
	if len(rem.drop) == 0 {
		return nil
	}
	all, _, err := s.packRecords()
	if err != nil {
		return err
	}
	needed := s.copiesNeeded(all)
	rem.drop = slices.DeleteFunc(rem.drop, func(path string) bool { return needed[path] })
	return s.dropCopies(rem)
}
