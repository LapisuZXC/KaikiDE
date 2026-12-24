package deploy

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// refuseUnderLaterRun stops a rollback of a run whose pack files a later run
// changed too. Going back under it would leave that run's receipt naming files
// that are no longer there, or no longer the pack's.
func (s *Service) refuseUnderLaterRun(m SnapshotManifest) error {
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
		later, err := readManifest(filepath.Join(s.backupsDir(), id))
		if err != nil {
			return err
		}
		for _, entry := range later.Files {
			if pack, shared := packOf[entry.TargetPath]; shared && (pack != "" || entry.Pack != "") {
				return fmt.Errorf("%w: %s, in snapshot %s; undo that one first: kaiki deploy rollback --snapshot=%s", ErrLaterRun, entry.TargetPath, id, id)
			}
		}
	}
	return nil
}

// keepReason says why a rollback leaves the file of entry alone, "" when it
// goes back to what it was.
func (s *Service) keepReason(snapDir string, entry BackupEntry) (string, error) {
	if s.userTookOver(entry) {
		return "user-managed file preserved", nil
	}
	// hypridle.conf follows the desktop settings, so another hash there is
	// KaikiDE's doing as often as the user's; userTookOver knows the difference.
	if entry.Pack == "" || entry.TargetPath == s.hypridlePath() {
		return "", nil
	}
	before, err := entry.before(snapDir)
	if err != nil {
		return "", err
	}
	return packFileEdited(entry, before), nil
}

// packFileEdited says what makes a file a pack wrote the user's by now.
func packFileEdited(entry BackupEntry, before fileVersion) string {
	if info, err := os.Lstat(entry.TargetPath); err == nil && !entry.Existed && info.Mode()&fs.ModeSymlink != 0 {
		return "a link of yours"
	}
	now, err := readVersion(entry.TargetPath)
	if err != nil {
		return "cannot be read: " + err.Error()
	}
	// The run that is undone may have stopped before this file, which then
	// still holds what it held before.
	if !now.exists || now.same(before) || sha256Hex(now.data) == entry.WrittenSHA256 {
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
	if copied := p[path]; copied != "" {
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
			kept = append(kept, act.Path)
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
