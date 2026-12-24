package deploy

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// switchBack is what a rollback does about packs that are on now and were off
// before the run, or the other way round. It comes from comparing the receipts,
// so what the user did to a file or to other plugins since is not lost.
type switchBack struct {
	moves   []fileMove
	on, off []string // plugins
}

func (s *Service) planSwitchBack(snapDir string, m SnapshotManifest) (switchBack, error) {
	var back switchBack
	// settled leaves out what is recorded as off by a run that did not finish: a
	// switch may not have come to it yet, and a removal have it on again.
	var isOff, settled, wasOff []string
	for _, entry := range m.Files {
		if !entry.Receipt {
			continue
		}
		now, found, err := s.packRecord(entry.Pack)
		if err != nil {
			continue // restoreReceipts leaves such a receipt alone and says so
		}
		before, err := entry.receiptBefore(snapDir)
		if err != nil {
			return back, err
		}
		if err := back.addMoves(found, now, before); err != nil {
			return back, err
		}
		off := append(s.offPlugins(now), s.offWhereTaken(now)...)
		isOff, wasOff = append(isOff, off...), append(wasOff, s.offPlugins(before)...)
		if now.Status == receipt.StatusInstalled && now.Switching == "" {
			settled = append(settled, off...)
		}
	}
	if len(isOff) == 0 && len(wasOff) == 0 {
		return back, nil
	}
	disabled, err := s.pluginStore().Disabled()
	back.on = intersect(without(isOff, wasOff), disabled)
	back.off = without(wasOff, append(settled, disabled...))
	return back, err
}

func (b *switchBack) addMoves(installed bool, now, before receipt.Receipt) error {
	if !installed {
		return nil // the files are put back where they were
	}
	moves, err := planMoves(now, before.Files)
	b.moves = append(b.moves, moves...)
	return err
}

func (e BackupEntry) receiptBefore(snapDir string) (receipt.Receipt, error) {
	var r receipt.Receipt
	version, err := e.before(snapDir)
	if err != nil || !version.exists {
		return r, err
	}
	if err := json.Unmarshal(version.data, &r); err != nil {
		return r, fmt.Errorf("read the earlier receipt of pack %s: %w", e.Pack, err)
	}
	return r, nil
}

// offPlugins are the plugins that are off because the pack is.
func (s *Service) offPlugins(r receipt.Receipt) []string {
	var names []string
	for _, f := range r.Files {
		if name := s.pluginOf(f); name != "" && f.Off {
			names = append(names, name)
		}
	}
	return names
}

func restoredStatus(dryRun bool) string {
	if dryRun {
		return "would-restore"
	}
	return "restored"
}

// offWhereTaken are the plugins that are off with the pack they were taken from. A
// run that hands them back may have switched them off before it was cut short.
func (s *Service) offWhereTaken(r receipt.Receipt) []string {
	if r.Status != receipt.StatusPending {
		return nil
	}
	var names []string
	for _, f := range r.Files {
		if name := s.pluginOf(f); name != "" && f.TakenFrom != nil && f.TakenFrom.File.Off {
			names = append(names, name)
		}
	}
	return names
}

func (s *Service) moveBack(back switchBack, rep *RollbackReport) error {
	status := restoredStatus(rep.DryRun)
	for _, m := range back.moves {
		rep.Actions = append(rep.Actions, ActionResult{Name: "file", Status: status, Path: m.file.Path, Detail: "from here on " + filepath.Base(m.to)})
		rep.Restored++
	}
	if rep.DryRun {
		return nil
	}
	return runMoves(s.packWriteGuard(), back.moves)
}

func (s *Service) switchPluginsBack(back switchBack, rep *RollbackReport) error {
	status := restoredStatus(rep.DryRun)
	for _, name := range slices.Concat(back.on, back.off) {
		rep.Actions = append(rep.Actions, ActionResult{Name: "plugin", Status: status, Path: filepath.Join(s.pluginStore().Dir, name), Detail: "switched back"})
	}
	if rep.DryRun {
		return nil
	}
	return s.setPlugins(back.on, back.off)
}

// onPath is the path a file of a pack is known by, for one that may be a
// Hyprland file that is switched off.
func onPath(path string) string {
	on, isOff := strings.CutSuffix(path, receipt.OffSuffix)
	if isOff && isHyprUserFile(on) {
		return on
	}
	return path
}

// knownAs is the path of the file, wherever it stood at the time of the run.
func (e BackupEntry) knownAs() string {
	if e.Pack == "" {
		return e.TargetPath
	}
	return onPath(e.TargetPath)
}

// otherPlace is where a Hyprland file stands when it is not at path.
func otherPlace(path string) string {
	if on := onPath(path); on != path {
		return on
	}
	return path + receipt.OffSuffix
}
