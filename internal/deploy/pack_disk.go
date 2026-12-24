package deploy

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// This file reads receipts for the commands that plan from them. A receipt says
// where a Hyprland file was left, switched on or off, but the user, a dotfiles
// tool or a rollback that failed may have renamed it since. What Hyprland loads
// is what is on the disk, so that is what counts.

func (s *Service) packRecord(name string) (receipt.Receipt, bool, error) {
	rec, known, err := s.receipts().Load(name)
	return s.asItStands(rec), known, err
}

func (s *Service) packRecords() ([]receipt.Receipt, []receipt.Unreadable, error) {
	all, broken, err := s.receipts().List()
	for i := range all {
		all[i] = s.asItStands(all[i])
	}
	return all, broken, err
}

// asItStands is the receipt with every Hyprland file where it is found. While a
// switch is unfinished both places can be right, and what plans from such a
// record looks at both.
func (s *Service) asItStands(rec receipt.Receipt) receipt.Receipt {
	if rec.Switching != "" {
		return rec
	}
	guard := s.packWriteGuard()
	rec.Files = slices.Clone(rec.Files)
	for i, f := range rec.Files {
		if isHyprUserFile(f.Path) && movedByHand(guard, f, rec) {
			rec.Files[i].Off = !f.Off
		}
	}
	return rec
}

// movedByHand reports a file that is only in its other place. After an apply that
// was cut short that may still be the file of the pack this one took it from, or
// one of the user's next to a file that was never written, or, after a removal,
// next to one that is gone.
func movedByHand(guard *writeguard.Guard, f receipt.File, rec receipt.Receipt) bool {
	other := otherPlace(f.Standing())
	here, err := exists(f.Standing())
	there, otherErr := exists(other)
	if err != nil || otherErr != nil || here || !there {
		return false
	}
	return rec.Status == receipt.StatusInstalled || isPacksFile(guard, f, rec, other)
}

func isPacksFile(guard *writeguard.Guard, f receipt.File, rec receipt.Receipt, other string) bool {
	now, err := readVersion(other)
	if err != nil {
		return false
	}
	sum := sha256Hex(now.data)
	if f.TakenFrom != nil && f.TakenFrom.File.Off {
		return sum == f.SHA256 && !f.TakenFrom.File.Wrote(sum)
	}
	if sum == f.SHA256 || rec.Removing != "" || guard.Recorded(other) {
		return sum == f.SHA256 // else it is another pack's
	}
	// An edited file is known by what KaikiDE last wrote where it stood.
	written := guard.LastWritten(f.Standing())
	return f.Wrote(written) && !f.Original(written)
}

// receiptTarget has the snapshot take the receipt of a pack as asItStands gives
// it, so that a rollback puts the files back where they were.
func (s *Service) receiptTarget(name string) snapshotTarget {
	target := snapshotTarget{path: s.receipts().Path(name), pack: name, receipt: true}
	raw, known, err := s.receipts().Load(name)
	if err != nil || !known {
		return target // the snapshot reads the file, and says what is wrong with it
	}
	if rec := s.asItStands(raw); !slices.EqualFunc(rec.Files, raw.Files, func(a, b receipt.File) bool { return a.Off == b.Off }) {
		if data, err := receipt.Encode(rec); err == nil {
			target.data = data
		}
	}
	return target
}

// misplaced compares what runs of the pack with what its state promises: files
// and plugins that are on although it is disabled, and Hyprland files that are off
// although it is enabled. disabled are the plugins that are off.
func (s *Service) misplaced(rec receipt.Receipt, disabled []string) (loaded, off []string) {
	for _, f := range rec.Files {
		switch {
		case !rec.Enabled && s.inUse(f, disabled):
			loaded = append(loaded, f.Path)
		case rec.Enabled && isHyprUserFile(f.Path) && f.Off:
			off = append(off, f.Standing())
		}
	}
	return loaded, off
}

func (s *Service) inUse(f receipt.File, disabled []string) bool {
	if plugin := s.pluginOf(f); plugin != "" {
		return !slices.Contains(disabled, plugin)
	}
	there, err := exists(f.Path)
	return isHyprUserFile(f.Path) && err == nil && there
}

func (s *Service) misplacedNotes(rec receipt.Receipt, disabled []string) []string {
	var notes []string
	loaded, off := s.misplaced(rec, disabled)
	if len(loaded) > 0 {
		notes = append(notes, fmt.Sprintf("this pack is disabled, but %s is in use all the same and stays so; kaiki pack disable %s switches it off", strings.Join(loaded, ", "), rec.Name))
	}
	if len(off) > 0 {
		notes = append(notes, fmt.Sprintf("%s is switched off and stays so; kaiki pack enable %s switches it on", strings.Join(off, ", "), rec.Name))
	}
	return notes
}

// switchedOff is a Hyprland file that a pack has in the place where nothing loads
// it, and that is to go. was is the pack's record of it, and copied the copy of
// what stood there, for one that another pack has taken over.
type switchedOff struct {
	path   string
	was    receipt.File
	copied *receipt.Prior
	holder string // the pack that has the copy
}

// notOurs says why the file has to stay: only what KaikiDE wrote or has a copy of
// may be deleted.
func (s *Service) notOurs(file switchedOff) string {
	if info, err := os.Lstat(file.path); err == nil && !info.Mode().IsRegular() && file.copied == nil {
		return "a link of yours"
	}
	now, err := readVersion(file.path)
	if err != nil {
		return "it cannot be read: " + err.Error()
	}
	sum := sha256Hex(now.data)
	switch {
	case !now.exists, file.was.Wrote(sum) && !file.was.Original(sum), s.packWriteGuard().Recorded(file.path):
		return ""
	case file.copied != nil && file.copied.SHA256 == sum:
		if _, err := s.receipts().ReadPrior(file.holder, *file.copied); err == nil {
			return ""
		}
	}
	return "it is not the file the pack had there"
}

// dropSwitchedOff deletes the file, or says why it stays. It looks at the moment
// it acts, as the user may have saved the file since the run was planned.
func (s *Service) dropSwitchedOff(file switchedOff) (why string, err error) {
	if why = s.notOurs(file); why != "" {
		return why, nil
	}
	return "", removeFiles([]string{file.path})
}

func (s *Service) dropLeftOff(rem *removal, notes *[]string) error {
	for _, file := range rem.offFiles {
		why, err := s.dropSwitchedOff(file)
		if err != nil {
			return err
		}
		if why != "" {
			*notes = append(*notes, file.path+" stays: "+why)
		}
	}
	return nil
}

// ErrChangedMeanwhile stops a run at a file that is no longer what the plan saw.
// Planning anew decides what becomes of it.
var ErrChangedMeanwhile = errors.New("the file was changed during the run")

// unchangedSince makes sure that path still holds what the plan saw there, or
// what KaikiDE wrote since, as a theme switch does.
func unchangedSince(guard *writeguard.Guard, path string, seen fileVersion) error {
	now, err := readVersion(path)
	if err != nil {
		return err
	}
	if !now.exists || now.same(seen) || guard.Recorded(path) {
		return nil
	}
	return fmt.Errorf("%w: %s; run the command again", ErrChangedMeanwhile, path)
}
