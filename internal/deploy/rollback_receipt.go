package deploy

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
)

// nameOldOwners fills in what a pack snapshot from before receipts does not
// say: that its files are the pack's, apart from the shared ones.
func (s *Service) nameOldOwners(m *SnapshotManifest) {
	i := slices.IndexFunc(m.Profiles, func(p string) bool { return strings.HasPrefix(p, packProfilePrefix) })
	if i < 0 || slices.ContainsFunc(m.Files, func(e BackupEntry) bool { return e.Receipt }) {
		return
	}
	for f := range m.Files {
		if !s.isSharedFile(m.Files[f].TargetPath) {
			m.Files[f].Pack = strings.TrimPrefix(m.Profiles[i], packProfilePrefix)
		}
	}
}

// isSharedFile names the files packs write to and none owns.
func (s *Service) isSharedFile(path string) bool {
	kaiki := filepath.Join(s.deps.ConfigDir, "kaiki")
	return path == filepath.Join(kaiki, "pkg_user.lst") || path == filepath.Join(kaiki, "pkg_aur.lst") || path == s.pluginStore().BarFile
}

// refuseUnderLaterRun stops a rollback of a run whose pack files a later run
// changed too. Going back under it would leave that run's receipt naming files
// that are no longer there, or no longer the pack's.
func (s *Service) refuseUnderLaterRun(m SnapshotManifest, rep *RollbackReport) error {
	ids, err := listSnapshots(s.backupsDir())
	if err != nil {
		return err
	}
	packOf := make(map[string]string, len(m.Files))
	for _, entry := range m.Files {
		packOf[entry.TargetPath] = entry.Pack
	}
	for _, id := range slices.Backward(ids) {
		if id <= m.ID {
			break
		}
		snapDir := filepath.Join(s.backupsDir(), id)
		later, err := readManifest(snapDir)
		if err != nil && rep.DryRun {
			rep.Actions = append(rep.Actions, ActionResult{Name: "snapshot", Status: "skipped", Path: filepath.Join(snapDir, "manifest.json"), Detail: "cannot be read, and the rollback stops until it can: " + err.Error()})
			continue
		}
		if err != nil {
			return fmt.Errorf("cannot tell whether the later run %s changed the same files: %s: %w", id, filepath.Join(snapDir, "manifest.json"), err)
		}
		s.nameOldOwners(&later)
		if path := later.changedPackFile(snapDir, packOf); path != "" {
			return fmt.Errorf("%w: %s, in snapshot %s; undo that one first: kaiki deploy rollback --snapshot=%s", ErrLaterRun, path, id, id)
		}
	}
	return nil
}

// changedPackFile finds a file of packOf that the run of m wrote too and that a
// pack owns after either run. A run that owns nothing there and left the file
// as it was is no obstacle; when a killed one cannot say, the file still
// holding what it held before the run says it.
func (m SnapshotManifest) changedPackFile(snapDir string, packOf map[string]string) string {
	for _, entry := range m.Files {
		pack, shared := packOf[entry.TargetPath]
		if !shared || (pack == "" && entry.Pack == "") {
			continue
		}
		if entry.Pack == "" && (m.leftAsItWas(entry) || entry.stillBefore(snapDir)) {
			continue
		}
		return entry.TargetPath
	}
	return ""
}

func (e BackupEntry) stillBefore(snapDir string) bool {
	before, beforeErr := e.before(snapDir)
	now, nowErr := readVersion(e.TargetPath)
	return beforeErr == nil && nowErr == nil && now.same(before)
}

// keepReason says why a rollback leaves the file of entry alone, "" when it
// goes back to before.
func (s *Service) keepReason(guard *writeguard.Guard, m SnapshotManifest, entry BackupEntry, before fileVersion) string {
	if s.userTookOver(entry) {
		return "user-managed file preserved"
	}
	// hypridle.conf follows the desktop settings, so another hash there is
	// KaikiDE's doing as often as the user's; userTookOver knows the difference.
	if entry.Pack != "" {
		if entry.TargetPath == s.hypridlePath() {
			return s.hypridleKept(entry, before)
		}
		if m.wroteForOtherPlace(entry) {
			return ""
		}
		return packFileEdited(guard, entry, before)
	}
	if now, err := readVersion(entry.TargetPath); err == nil && m.leftAsItWas(entry) && !now.same(before) {
		return "this run did not change it"
	}
	return ""
}

// wroteForOtherPlace reports a file that the run left in the other place of a
// Hyprland file, and that was switched on or off by hand since.
func (m SnapshotManifest) wroteForOtherPlace(entry BackupEntry) bool {
	if !entry.canBeOff() {
		return false
	}
	now, err := readVersion(entry.TargetPath)
	i := slices.IndexFunc(m.Files, func(e BackupEntry) bool { return e.TargetPath == otherPlace(entry.TargetPath) })
	return err == nil && now.exists && i >= 0 && slices.Contains([]string{m.Files[i].WrittenSHA256, m.Files[i].RestoredSHA256}, sha256Hex(now.data))
}

// hypridleKept leaves a new hypridle.conf of KaikiDE's alone when the run that is
// undone had written none.
func (s *Service) hypridleKept(entry BackupEntry, before fileVersion) string {
	now, err := readVersion(entry.TargetPath)
	if err == nil && now.exists && entry.WrittenSHA256 == "" && entry.RestoredSHA256 == "" && !now.same(before) {
		return "this run did not write it"
	}
	return ""
}

// packFileEdited says what makes a file a pack wrote the user's by now.
func packFileEdited(guard *writeguard.Guard, entry BackupEntry, before fileVersion) string {
	if info, err := os.Lstat(entry.TargetPath); err == nil && !entry.Existed && info.Mode()&fs.ModeSymlink != 0 {
		return "a link of yours"
	}
	now, err := readVersion(entry.TargetPath)
	if err != nil {
		return "cannot be read: " + err.Error()
	}
	// The run that is undone may have stopped before this file, which then
	// still holds what it held before. A theme switch may have rewritten it.
	if !now.exists || now.same(before) || sha256Hex(now.data) == entry.WrittenSHA256 || guard.Recorded(entry.TargetPath) || sha256Hex(now.data) == entry.RestoredSHA256 {
		return ""
	}
	return "changed since the pack wrote it"
}

// savedPriors maps the files of installed packs to the saved copies of what
// they replaced.
type savedPriors map[string]string

func (s *Service) savedPriors() savedPriors {
	saved := make(savedPriors)
	receipts, _, err := s.receipts().List()
	if err != nil {
		return saved
	}
	for _, r := range receipts {
		for _, f := range r.Files {
			if f.Prior != nil {
				saved[f.Path] = s.receipts().PriorPath(r.Name, *f.Prior)
			}
		}
	}
	return saved
}

// hint names the copy of what was at path before the pack. The rollback that
// keeps an edited file deletes the snapshot, the other place that had it.
func (p savedPriors) hint(path string) string {
	if copied := p[onPath(path)]; copied != "" {
		return "; the version from before the pack is " + copied
	}
	return ""
}

// receiptStep is what a rollback does to one receipt.
type receiptStep struct {
	pack string
	path string
	to   fileVersion
}

// restoreReceipts puts the receipts back as they were, after the files they
// describe. It does not count them: the totals are about the user's files.
func (s *Service) restoreReceipts(steps []receiptStep, rep *RollbackReport) error {
	slices.SortFunc(steps, func(a, b receiptStep) int { return strings.Compare(a.path, b.path) })
	var kept []string
	for _, act := range rep.Actions {
		if act.Status == "kept" || act.Status == "skipped" {
			kept = append(kept, onPath(act.Path))
		}
	}
	for _, step := range steps {
		act := ActionResult{Name: "receipt", Path: step.path, Detail: step.pack}
		err := s.restoreReceipt(step, kept, rep.DryRun, &act)
		if err != nil {
			act.Status, act.Error = "failed", err.Error()
		}
		rep.Actions = append(rep.Actions, act)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) restoreReceipt(step receiptStep, kept []string, dryRun bool, act *ActionResult) error {
	now, found, err := s.receipts().Load(step.pack)
	switch {
	case err != nil:
		// Not this KaikiDE's to judge: it may be from a newer one.
		act.Status, act.Detail = "skipped", err.Error()
		return nil
	case dryRun && step.to.exists:
		act.Status = "would-restore"
		return nil
	case dryRun:
		act.Status = "would-remove"
		return nil
	case step.to.exists:
		act.Status = "restored"
		return writeAtomic(step.path, step.to.data, step.to.mode)
	}
	act.Status = "removed"
	if !found {
		return nil
	}
	if err := os.Remove(step.path); err != nil {
		return err
	}
	return s.receipts().DropPriors(now, kept)
}
