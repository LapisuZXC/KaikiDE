package deploy

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// This file reads receipts for the commands that plan from them. A receipt says
// where a Hyprland file was left, switched on or off, but the user, a dotfiles
// tool or a rollback that failed may have renamed it since. What Hyprland loads
// is what is on the disk, so that is what counts.

func (s *Service) packRecord(name string) (receipt.Receipt, bool, error) {
	rec, known, err := s.receipts().Load(name)
	return asItStands(rec), known, err
}

func (s *Service) packRecords() ([]receipt.Receipt, []receipt.Unreadable, error) {
	all, broken, err := s.receipts().List()
	for i := range all {
		all[i] = asItStands(all[i])
	}
	return all, broken, err
}

// asItStands is the receipt with every Hyprland file where it is found. While a
// removal or a switch is unfinished both places can be right, and what plans from
// such a record looks at both.
func asItStands(rec receipt.Receipt) receipt.Receipt {
	if rec.Removing != "" || rec.Switching != "" {
		return rec
	}
	rec.Files = slices.Clone(rec.Files)
	for i, f := range rec.Files {
		if isHyprUserFile(f.Path) && movedByHand(f, rec.Status == receipt.StatusPending) {
			rec.Files[i].Off = !f.Off
		}
	}
	return rec
}

// movedByHand reports a file that is only in its other place. After an apply that
// was cut short that may still be the file of the pack this one took it from.
func movedByHand(f receipt.File, pending bool) bool {
	other := otherPlace(f.Standing())
	here, err := exists(f.Standing())
	there, otherErr := exists(other)
	if err != nil || otherErr != nil || here || !there {
		return false
	}
	if !pending {
		return true
	}
	now, err := readVersion(other)
	return err == nil && sha256Hex(now.data) == f.SHA256 && (f.TakenFrom == nil || !f.TakenFrom.File.Off)
}

// receiptTarget has the snapshot take the receipt of a pack as asItStands gives
// it, so that a rollback puts the files back where they were.
func (s *Service) receiptTarget(name string) snapshotTarget {
	target := snapshotTarget{path: s.receipts().Path(name), pack: name, receipt: true}
	raw, known, err := s.receipts().Load(name)
	if err != nil || !known {
		return target // the snapshot reads the file, and says what is wrong with it
	}
	if rec := asItStands(raw); !slices.EqualFunc(rec.Files, raw.Files, func(a, b receipt.File) bool { return a.Off == b.Off }) {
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
