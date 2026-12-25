package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// removeProfilePrefix marks the snapshot of a pack removal; the pack's recorded
// name follows.
const removeProfilePrefix = "remove:"

// RemoveOptions controls the removal of an installed pack.
type RemoveOptions struct {
	// Name is the one kaiki pack list shows.
	Name   string
	DryRun bool
	// Shown is the dry run the user agreed to; another plan is ErrPlanChanged.
	Shown *RemoveReport
	Hold  Hold
}

// RemoveReport says what a removal took away and what it left.
type RemoveReport struct {
	Name        string `json:"name"`
	PackVersion string `json:"pack_version,omitempty"`
	DryRun      bool   `json:"dry_run"`
	SnapshotID  string `json:"snapshot_id,omitempty"`
	// Resumed says an earlier removal of the pack did not finish.
	Resumed  bool `json:"resumed,omitempty"`
	Removed  int  `json:"removed"`
	Restored int  `json:"restored"`
	// Actions are the files changed, or in a dry run to be changed.
	Actions []ActionResult `json:"actions"`
	// Kept are the files that stay although the pack brought them, and KeptDirs
	// the config directories that stay whole.
	Kept     []KeptFile `json:"kept,omitempty"`
	KeptDirs []KeptFile `json:"kept_dirs,omitempty"`
	// Saved are edited files moved to where nothing loads them.
	Saved []SavedFile `json:"saved,omitempty"`
	// Returned are the files that belong to the pack they were taken over from again.
	Returned []TakenPath `json:"returned,omitempty"`
	// Packages and AURPackages came with the pack, and neither another pack,
	// the user's lists nor KaikiDE names them.
	Packages    []string `json:"packages,omitempty"`
	AURPackages []string `json:"aur_packages,omitempty"`
	// Session says a Hyprland file changed. What it had started or set lasts
	// until the next login.
	Session bool     `json:"session,omitempty"`
	Notes   []string `json:"notes,omitempty"`

	fontsChanged bool
}

// KeptFile is a file or directory a removal left in place.
type KeptFile struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	// Prior is the saved copy of what was there before the pack.
	Prior string `json:"prior,omitempty"`
}

// SavedFile is an edited file and where it was moved.
type SavedFile struct {
	Path    string `json:"path"`
	SavedAs string `json:"saved_as"`
}

// removal is one planned removal. Planning only reads.
type removal struct {
	rec    receipt.Receipt
	others []receipt.Receipt // those that change, as they will be
	steps  []removeStep
	lists  []listStep
	copies []receipt.PriorCopy
	// edits of this pack's files are held by other packs; asides save them.
	edits  []receipt.Edit
	asides []asideEdit
	// drop are the saved copies nothing needs afterwards.
	drop    []string
	plugins bool
	// pluginsOn and pluginsOff change with the state of the packs they go from
	// and to.
	pluginsOn, pluginsOff []string
	// goes picks the files that leave the pack; nil means all of them.
	goes func(receipt.File) bool
	// stays are the files the pack still has afterwards.
	stays []receipt.File
	// offFiles are switched off files of the pack that no receipt names itself.
	offFiles []switchedOff
	// opened says the receipt names the snapshot, gone that there is none any more.
	opened, gone bool
}

// RemovePack undoes what an installed pack did: it deletes its files, puts back
// what they replaced and leaves what the user has changed. The receipt goes
// last, so a removal that was cut short is finished by the next one.
func (s *Service) RemovePack(ctx context.Context, opts RemoveOptions) (RemoveReport, error) {
	if s.deps.HomeDir == "" || s.deps.ConfigDir == "" {
		return RemoveReport{}, ErrInvalidHome
	}
	rep, err := runLocked(ctx, s, opts.DryRun, opts.Shown, opts.Hold, func(dryRun bool) (RemoveReport, error) {
		return s.removePack(opts.Name, dryRun)
	})
	if rep.fontsChanged {
		s.refreshFontCache(ctx, &rep.Notes)
	}
	return rep, err
}

func (s *Service) removePack(name string, dryRun bool) (RemoveReport, error) {
	rep := RemoveReport{Name: name, DryRun: dryRun, Actions: []ActionResult{}}
	rec, err := s.installedPack(name)
	if err != nil {
		return rep, err
	}
	if err := switchPending(rec); err != nil {
		return rep, err
	}
	rep.PackVersion, rep.Resumed = rec.PackVersion, rec.Removing != ""
	rem, err := s.planRemoval(rec, &rep)
	if err != nil {
		return rep, err
	}
	if dryRun {
		return rep, s.runRemoveSteps(rem, &rep)
	}
	if err := s.commitRemoval(rem, &rep); err != nil {
		return rep, fmt.Errorf("%w (%s)", err, rem.advice(rec.Removing, rep.SnapshotID))
	}
	rep.fontsChanged = rem.changesFont(s)
	return rep, nil
}

// advice says how to go on after a run that failed. It names the snapshot, as
// the latest one may be another run's, and none before the run changed anything.
func (rem *removal) advice(earlier, id string) string {
	name := rem.rec.Name
	switch {
	case rem.gone:
		return fmt.Sprintf("%s is removed, only copies kaiki had saved for it are left; undo the removal with kaiki deploy rollback --snapshot=%s", name, id)
	case rem.opened:
		return fmt.Sprintf("the removal of %s did not finish: run kaiki pack remove %s again, or undo it with kaiki deploy rollback --snapshot=%s", name, name, id)
	case earlier != "":
		return fmt.Sprintf("nothing was changed; an earlier removal of %s is still unfinished: run kaiki pack remove %s again, or undo it with kaiki deploy rollback --snapshot=%s", name, name, earlier)
	}
	return "nothing was changed"
}

func (s *Service) isPackFont(path string) bool {
	return strings.HasPrefix(path, filepath.Join(s.userShareDir(), "fonts", "kaiki")+string(filepath.Separator))
}

// installedPack loads a receipt, and for a wrong name says which there are.
func (s *Service) installedPack(name string) (receipt.Receipt, error) {
	if receipt.ValidName(name) {
		rec, found, err := s.packRecord(name)
		if err != nil || found {
			return rec, err
		}
	}
	packs, err := s.InstalledPacks()
	if err != nil {
		return receipt.Receipt{}, err
	}
	names := make([]string, len(packs))
	for i, p := range packs {
		names[i] = p.Name
	}
	have := "installed: " + strings.Join(names, ", ")
	if len(names) == 0 {
		have = "none is; a pack applied before kaiki kept records is recorded when you apply it again"
	}
	return receipt.Receipt{}, fmt.Errorf("%w: %q; %s", ErrPackNotInstalled, name, have)
}

func (s *Service) planRemoval(rec receipt.Receipt, rep *RemoveReport) (*removal, error) {
	all, broken, err := s.packRecords()
	if err != nil {
		return nil, err
	}
	for _, b := range broken {
		rep.Notes = append(rep.Notes, fmt.Sprintf("cannot check what pack %q needs: %v", b.Name, b.Err))
	}
	before := slices.DeleteFunc(all, func(r receipt.Receipt) bool { return r.Name == rec.Name })
	rem := &removal{rec: rec}
	guard := s.packWriteGuard()
	if rem.steps, err = s.planFileSteps(guard, rec, before, nil, rep); err != nil {
		return nil, err
	}
	rem.plugins = slices.ContainsFunc(rec.Files, func(f receipt.File) bool { return f.Module == PackModulePlugins })
	after := rem.handOver(before, s.movesAside, rep)
	if err := s.settlePlugins(rem, after); err != nil {
		return nil, err
	}
	s.planLists(rem, before, rep)
	rem.keepChanged(before, after)
	rem.findUnusedCopies(s.receipts())
	rem.findLeftOff(before, after)
	s.dropAllOffers(rem, rep)
	if err := s.moveEditsAside(rem, after, rep); err != nil {
		return nil, err
	}
	s.noteTargets(rem, rep)
	return rem, nil
}

// noteTargets names the files theme switches wrote for the pack's targets: they
// are no part of the pack, and no switch updates them any more.
func (s *Service) noteTargets(rem *removal, rep *RemoveReport) {
	path := filepath.Join(s.deps.ConfigDir, "kaiki", "targets.json")
	i := slices.IndexFunc(rem.steps, func(st removeStep) bool { return st.file.Path == path && st.changes() })
	if i < 0 {
		return
	}
	plans, _, err := s.planTargets([]packOp{{name: packTargetsOp, src: path}})
	if err != nil {
		return // a file that does not parse had no targets
	}
	for _, p := range plans {
		if _, err := os.Lstat(p.Output); err == nil {
			rep.Kept = append(rep.Kept, KeptFile{Path: p.Output, Reason: "written by theme switches for the pack's target " + p.Name})
		}
	}
}

// commitRemoval carries the plan out. The order is what lets a run that is cut
// short anywhere be finished or undone: the snapshot, the pending receipt, the
// files, the other packs' receipts, and the pack's own last.
func (s *Service) commitRemoval(rem *removal, rep *RemoveReport) error {
	stages := []struct {
		name string
		run  func() error
	}{
		{"snapshot", func() error { return s.captureRemoval(rem, rep) }},
		{"open", func() error { return s.openRemoval(rem, rep.SnapshotID) }},
		{"files", func() error { return s.runRemoveSteps(rem, rep) }},
		{"bar", func() error { return s.syncBarAfter(rem) }},
		{"others", func() error { return errors.Join(s.dropLeftOff(rem, &rep.Notes), s.saveOthers(rem)) }},
		{"record", func() error { return s.RecordWritten(rep.SnapshotID) }},
		{"receipt", func() error {
			err := s.receipts().Delete(rem.rec.Name)
			rem.gone = err == nil
			return err
		}},
		{"copies", func() error { return s.dropCopies(rem) }},
	}
	for _, stage := range stages {
		if err := s.stopBefore(stage.name); err != nil {
			return err
		}
		if err := stage.run(); err != nil {
			return err
		}
	}
	return nil
}

// openRemoval marks the pack as being removed. When that fails nothing has been
// changed, and the snapshot must not be left as the latest run.
func (s *Service) openRemoval(rem *removal, id string) error {
	earlier := rem.rec.Removing
	rem.rec.Status, rem.rec.Removing = receipt.StatusPending, id
	rem.rec.Files = s.noteOff(rem.rec.Files, rem.pluginsOff)
	err := s.receipts().Save(rem.rec)
	rem.opened = err == nil
	if err != nil && id != earlier {
		_ = os.RemoveAll(filepath.Join(s.backupsDir(), id))
	}
	return err
}

func (s *Service) stopBefore(stage string) error {
	if s.beforeStage == nil {
		return nil
	}
	return s.beforeStage(stage)
}

func (s *Service) syncBarAfter(rem *removal) error {
	removeCreatedDirs(rem.rec.CreatedDirs)
	if !rem.plugins {
		return nil
	}
	if err := s.pluginStore().Switch(rem.pluginsOn, rem.pluginsOff); err != nil {
		return err
	}
	_, err := s.pluginStore().SyncBar()
	return err
}

// saveOthers copies what other packs need from this one before their receipts
// name it.
func (s *Service) saveOthers(rem *removal) error {
	for _, a := range rem.asides {
		if err := a.run(); err != nil {
			return err
		}
	}
	if err := s.copyPriors(rem.copies); err != nil {
		return err
	}
	for _, r := range rem.others {
		if err := s.receipts().Save(r); err != nil {
			return err
		}
	}
	return nil
}

// removeFiles deletes files that may be gone already.
func removeFiles(paths []string) error {
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *Service) dropCopies(rem *removal) error {
	if err := removeFiles(rem.drop); err != nil {
		return fmt.Errorf("remove a saved copy of pack %s: %w", rem.rec.Name, err)
	}
	// It fails, as it should, while a copy the report names is still there.
	return s.receipts().DropPriors(receipt.Receipt{Name: rem.rec.Name}, nil)
}

// captureRemoval takes the snapshot, or goes on with that of the run it
// finishes, so that one rollback undoes both.
func (s *Service) captureRemoval(rem *removal, rep *RemoveReport) error {
	targets := s.removalTargets(rem)
	if s.canResume(rem.rec.Removing, targets) {
		rep.SnapshotID = rem.rec.Removing
		return nil
	}
	id, err := captureSnapshot(s.backupsDir(), s.now(), s.deps.HomeDir, []string{removeProfilePrefix + rem.rec.Name}, targets)
	rep.SnapshotID = id
	return err
}

func (s *Service) removalTargets(rem *removal) []snapshotTarget {
	name := rem.rec.Name
	targets := s.stepTargets(rem)
	for _, a := range rem.asides {
		if !a.there {
			targets = append(targets, snapshotTarget{path: a.savedAs, pack: name, restored: sha256Hex(a.data), savedFrom: a.from})
		}
	}
	for _, l := range rem.lists {
		targets = append(targets, snapshotTarget{path: l.path, restored: sha256Hex(l.data)})
	}
	if rem.plugins {
		targets = append(targets, snapshotTarget{path: s.pluginStore().BarFile})
	}
	for _, path := range rem.drop {
		targets = append(targets, snapshotTarget{path: path, pack: name})
	}
	for _, file := range rem.offFiles {
		targets = append(targets, snapshotTarget{path: file.path, pack: name})
	}
	for _, r := range append(slices.Clone(rem.others), rem.rec) {
		targets = append(targets, s.receiptTarget(r.Name))
	}
	return targets
}

// stepTargets are the pack's own files and the copies made of edited ones.
func (s *Service) stepTargets(rem *removal) []snapshotTarget {
	guard, name := s.packWriteGuard(), rem.rec.Name
	var targets []snapshotTarget
	for _, st := range rem.steps {
		if !st.changes() {
			// The rollback makes it the pack's again, so it must notice when
			// a later run gave the file to another pack.
			targets = append(targets, snapshotTarget{path: st.at, pack: name, untouched: true})
			continue
		}
		target := snapshotTarget{path: st.at, pack: name, kaikiWrote: guard.Recorded(st.at)}
		if st.to.exists && st.moved() {
			targets = append(targets, snapshotTarget{path: st.dest, pack: name, kaikiWrote: guard.Recorded(st.dest), restored: sha256Hex(st.to.data)})
		} else if st.to.exists {
			target.restored = sha256Hex(st.to.data)
		}
		targets = append(targets, target)
		if st.action == removeSave && !st.saved {
			targets = append(targets, snapshotTarget{path: st.savedAs, pack: name, restored: sha256Hex(st.now.data), savedFrom: st.at})
		}
	}
	return targets
}

// canResume reports whether the snapshot of the removal that was cut short, the
// latest there is, holds all that is still to be changed as it is now.
func (s *Service) canResume(id string, targets []snapshotTarget) bool {
	ids, err := listSnapshots(s.backupsDir())
	if id == "" || err != nil || len(ids) == 0 || ids[len(ids)-1] != id {
		return false
	}
	snapDir := filepath.Join(s.backupsDir(), id)
	m, err := readManifest(snapDir)
	if err != nil {
		return false
	}
	entries := make(map[string]BackupEntry, len(m.Files))
	for _, e := range m.Files {
		entries[e.TargetPath] = e
	}
	return !slices.ContainsFunc(targets, func(t snapshotTarget) bool {
		e, ok := entries[t.path]
		return !ok || (s.mustMatch(t) && !e.stillBefore(snapDir))
	})
}

// mustMatch leaves out what the run that was cut short may have dealt with: a
// file with nothing left to do, the receipts and the bar.
func (s *Service) mustMatch(t snapshotTarget) bool {
	return !t.untouched && !t.receipt && t.path != s.pluginStore().BarFile
}

// handOver updates the other packs: files that were taken over go back, and no
// record names this pack any more.
func (rem *removal) handOver(others []receipt.Receipt, movesAside func(receipt.File) bool, rep *RemoveReport) []receipt.Receipt {
	name := rem.rec.Name
	after := make([]receipt.Receipt, len(others))
	for i, r := range others {
		r.Files, r.CreatedDirs = slices.Clone(r.Files), slices.Clone(r.CreatedDirs)
		for f := range r.Files {
			if rem.goes == nil || rem.goes(r.Files[f]) {
				r.Files[f] = rem.unlink(r.Name, r.Files[f], movesAside)
			}
		}
		r.Files = append(r.Files, rem.giveBack(r, movesAside, rep)...)
		slices.SortFunc(r.Files, func(a, b receipt.File) int { return strings.Compare(a.Path, b.Path) })
		if !slices.ContainsFunc(rem.stays, takenFrom(r.Name)) {
			r.LostTo = without(r.LostTo, []string{name})
		}
		r.CreatedDirs = rem.dirsFor(r)
		after[i] = r
	}
	return after
}

// giveBack are the files r gets back.
func (rem *removal) giveBack(r receipt.Receipt, movesAside func(receipt.File) bool, rep *RemoveReport) []receipt.File {
	var files []receipt.File
	for _, f := range slices.DeleteFunc(slices.Clone(rem.rec.Files), func(f receipt.File) bool { return !takenFrom(r.Name)(f) }) {
		if slices.ContainsFunc(r.Files, func(o receipt.File) bool { return o.Path == f.Path }) {
			continue
		}
		back := rem.unlink(r.Name, f.TakenFrom.File, movesAside)
		back.Off = isHyprUserFile(f.Path) && !r.Enabled
		files = append(files, back)
		rep.Returned = append(rep.Returned, TakenPath{Path: f.Path, Pack: r.Name})
	}
	return files
}

func takenFrom(pack string) func(receipt.File) bool {
	return func(f receipt.File) bool { return f.TakenFrom != nil && f.TakenFrom.Pack == pack }
}

func (rem *removal) unlink(holder string, f receipt.File, movesAside func(receipt.File) bool) receipt.File {
	f, out := receipt.Unlink(holder, f, rem.rec.Name, movesAside)
	rem.copies, rem.edits = append(rem.copies, out.Copies...), append(rem.edits, out.Edits...)
	return f
}

// dirsFor adds to the directories r cleans up those that this pack created and
// that files of r keep from going with it.
func (rem *removal) dirsFor(r receipt.Receipt) []string {
	dirs := r.CreatedDirs
	for _, dir := range rem.rec.CreatedDirs {
		if slices.ContainsFunc(r.Files, func(f receipt.File) bool {
			return strings.HasPrefix(f.Path, dir+string(filepath.Separator))
		}) {
			dirs = union(dirs, []string{dir})
		}
	}
	sortDeepestFirst(dirs)
	return dirs
}

// keepChanged keeps the other packs whose record changes. A line this pack
// added to a package list and another brings too is from now on the other's, and
// one that is gone is not to come back with another pack's removal.
func (rem *removal) keepChanged(before, after []receipt.Receipt) {
	for _, l := range rem.rec.Lists {
		pending := l.Added
		for i := range after {
			lists := slices.Clone(after[i].Lists)
			for k := range lists {
				if lists[k].Path != l.Path {
					continue
				}
				mine := intersect(pending, lists[k].Lines)
				lists[k].Added = union(lists[k].Added, mine)
				lists[k].Dropped = without(lists[k].Dropped, l.Added)
				pending = without(pending, mine)
			}
			after[i].Lists = lists
		}
	}
	for i := range after {
		if !sameReceipt(before[i], after[i]) {
			rem.others = append(rem.others, after[i])
		}
	}
}

// sameReceipt compares what would be written: an empty list and none are one.
func sameReceipt(a, b receipt.Receipt) bool {
	rawA, errA := json.Marshal(a)
	rawB, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(rawA, rawB)
}

// findUnusedCopies lists the saved files of the pack that nothing needs after
// the removal. Those of files that stay are named in the report.
func (rem *removal) findUnusedCopies(store receipt.Store) {
	kept := make(map[string]bool)
	var paths []string
	for _, st := range rem.steps {
		if st.file.Prior == nil {
			continue
		}
		path := store.PriorPath(rem.rec.Name, *st.file.Prior)
		kept[path] = kept[path] || st.action == removeKeep || st.blocked
		paths = append(paths, path)
	}
	for _, c := range rem.copies {
		paths = append(paths, store.PriorPath(c.From, c.Prior))
	}
	slices.Sort(paths)
	rem.drop = slices.DeleteFunc(slices.Compact(paths), func(p string) bool { return kept[p] })
}
