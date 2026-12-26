package deploy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

const (
	// disableProfilePrefix and enableProfilePrefix mark the snapshot of a switch;
	// the pack's recorded name follows.
	disableProfilePrefix = "disable:"
	enableProfilePrefix  = "enable:"
)

// SwitchOptions controls switching an installed pack on or off.
type SwitchOptions struct {
	// Name is the one kaiki pack list shows.
	Name   string
	On     bool
	DryRun bool
	// Shown is the dry run the user agreed to; another plan is ErrPlanChanged.
	Shown *SwitchReport
	Hold  Hold
}

// SwitchReport says what a switch changed and, for a pack that is off, what of
// it still has an effect.
type SwitchReport struct {
	Name        string `json:"name"`
	PackVersion string `json:"pack_version,omitempty"`
	// Enabled is the state after the switch.
	Enabled    bool   `json:"enabled"`
	DryRun     bool   `json:"dry_run"`
	SnapshotID string `json:"snapshot_id,omitempty"`
	// Unchanged says the pack was in that state already.
	Unchanged bool `json:"unchanged,omitempty"`
	// Resumed says an earlier switch of the pack did not finish.
	Resumed bool           `json:"resumed,omitempty"`
	Actions []ActionResult `json:"actions"`
	// InForce is what a pack that is off still does.
	InForce []InForce `json:"in_force,omitempty"`
	// BindConflicts are keys that the files switched on bind and another file of
	// the user's Hyprland config binds too.
	BindConflicts []BindConflict `json:"bind_conflicts,omitempty"`
	// Session says a Hyprland file went away. What it had started or set lasts
	// until the next login.
	Session bool     `json:"session,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// InForce is a part of a disabled pack that keeps working, and what it does.
type InForce struct {
	Path string `json:"path,omitempty"`
	Does string `json:"does"`
}

// packSwitch is one planned switch. Planning only reads.
type packSwitch struct {
	rec     receipt.Receipt // as it is
	on      bool
	files   []receipt.File // as they will be recorded
	moves   []fileMove
	plugins []string // those whose state changes
	opened  bool
}

// fileMove renames a pack's Hyprland file, so that what the user made of it, a
// link included, goes along.
type fileMove struct {
	file     receipt.File
	from, to string
}

// SwitchPack takes the code of an installed pack that runs by itself out of use,
// or puts it back: Hyprland files are renamed to where the loader does not take
// them, and plugins go to the disabled set. Everything else stays as it is.
func (s *Service) SwitchPack(ctx context.Context, opts SwitchOptions) (SwitchReport, error) {
	if s.deps.HomeDir == "" || s.deps.ConfigDir == "" {
		return SwitchReport{}, ErrInvalidHome
	}
	return runLocked(ctx, s, opts.DryRun, opts.Shown, opts.Hold, func(dryRun bool) (SwitchReport, error) {
		return s.switchPack(opts.Name, opts.On, dryRun)
	})
}

func (s *Service) switchPack(name string, on, dryRun bool) (SwitchReport, error) {
	rep := SwitchReport{Name: name, Enabled: on, DryRun: dryRun, Actions: []ActionResult{}}
	rec, err := s.installedPack(name)
	if err != nil {
		return rep, err
	}
	if rec.Removing != "" {
		return rep, removalPending(name, "")
	}
	rep.PackVersion, rep.Resumed = rec.PackVersion, rec.Switching != ""
	sw, err := s.planSwitch(rec, on)
	if err != nil {
		return rep, err
	}
	sw.describe(&rep)
	if !on {
		// An unfinished switch has files in its record as off that it still moves.
		rep.InForce = slices.DeleteFunc(s.stillInForce(rec), func(f InForce) bool {
			return slices.ContainsFunc(sw.moves, func(m fileMove) bool { return m.from == f.Path })
		})
	} else if rep.BindConflicts, err = s.switchConflicts(sw); err != nil {
		return rep, err
	}
	if rep.Unchanged || dryRun {
		return rep, nil
	}
	if err := s.commitSwitch(sw, &rep); err != nil {
		return rep, fmt.Errorf("%w (%s)", err, sw.advice(rep.SnapshotID))
	}
	return rep, nil
}

func removalPending(name, then string) error {
	return fmt.Errorf("%w: run kaiki pack remove %s once more%s", ErrRemovalPending, name, then)
}

// switchPending stops what plans from a receipt while a switch of the pack is
// unfinished: its files may stand in either place.
func switchPending(r receipt.Receipt) error {
	if r.Switching == "" {
		return nil
	}
	return fmt.Errorf("%w: run kaiki pack %s %s once more first, or undo it with kaiki deploy rollback --snapshot=%s", ErrSwitchPending, switchVerb(r.Enabled), r.Name, r.Switching)
}

func switchVerb(on bool) string {
	if on {
		return "enable"
	}
	return "disable"
}

func (s *Service) planSwitch(rec receipt.Receipt, on bool) (*packSwitch, error) {
	sw := &packSwitch{rec: rec, on: on, files: slices.Clone(rec.Files)}
	for i := range sw.files {
		if isHyprUserFile(sw.files[i].Path) {
			sw.files[i].Off = !on
		}
	}
	var err error
	if sw.moves, err = planMoves(rec, sw.files); err != nil {
		return nil, err
	}
	if sw.moves, err = s.withoutOthersFiles(rec, sw.moves); err != nil {
		return nil, err
	}
	return sw, s.planPluginSwitch(sw)
}

// withoutOthersFiles drops the moves of files that the pack they were taken from
// still has. A rollback can bring an unfinished pack back beside that one.
func (s *Service) withoutOthersFiles(rec receipt.Receipt, moves []fileMove) ([]fileMove, error) {
	if rec.Status != receipt.StatusPending || len(moves) == 0 {
		return moves, nil
	}
	all, _, err := s.receipts().List()
	if err != nil {
		return nil, err
	}
	var own []fileMove
	for _, m := range moves {
		now, err := readVersion(m.from)
		if err != nil {
			return nil, err
		}
		if m.file.SHA256 == sha256Hex(now.data) || !othersFile(all, rec.Name, m) {
			own = append(own, m)
		}
	}
	return own, nil
}

func othersFile(all []receipt.Receipt, name string, m fileMove) bool {
	link := m.file.TakenFrom
	return link != nil && slices.ContainsFunc(all, func(r receipt.Receipt) bool {
		return r.Name != name && r.Name == link.Pack && slices.ContainsFunc(r.Files, func(f receipt.File) bool {
			return f.Standing() == m.from
		})
	})
}

// planMoves compares where the files of rec are with where they belong. A file
// the user deleted is not missed. One of theirs that stands in the way stops the
// run before it has changed anything.
func planMoves(rec receipt.Receipt, after []receipt.File) ([]fileMove, error) {
	var moves []fileMove
	for _, f := range after {
		i := slices.IndexFunc(rec.Files, func(was receipt.File) bool { return was.Path == f.Path })
		if i < 0 || (rec.Files[i].Off == f.Off && rec.Switching == "") {
			continue
		}
		other := f
		other.Off = !f.Off
		move := fileMove{file: f, from: other.Standing(), to: f.Standing()}
		if needed, err := move.needed(); err != nil {
			return nil, err
		} else if needed {
			moves = append(moves, move)
		}
	}
	return moves, nil
}

func (m fileMove) needed() (bool, error) {
	there, err := exists(m.from)
	if err != nil || !there || m.from == m.to {
		return false, err
	}
	blocked, err := exists(m.to)
	if err == nil && blocked {
		err = inTheWay(m.to, m.from)
	}
	return true, err
}

func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func inTheWay(path, whose string) error {
	return fmt.Errorf("%w: %s, where %s has to go; nothing was changed; move or delete the one you do not need and run the command again", ErrInTheWay, path, whose)
}

func isHyprUserFile(path string) bool {
	return filepath.Ext(path) == ".lua" && filepath.Base(filepath.Dir(path)) == hyprUserDir
}

// pluginOf is the plugin whose manifest the file is. A plugin goes with that one
// file: when another pack takes it over, a panel file only the first pack had
// stays with the first, which then has no say in whether the plugin is on.
func (s *Service) pluginOf(f receipt.File) string {
	if f.Module != PackModulePlugins || filepath.Base(f.Path) != plugin.ManifestName {
		return ""
	}
	return filepath.Base(filepath.Dir(f.Path))
}

// planPluginSwitch leaves a plugin the user switched off as it is, both ways.
func (s *Service) planPluginSwitch(sw *packSwitch) error {
	if !slices.ContainsFunc(sw.files, func(f receipt.File) bool { return s.pluginOf(f) != "" }) {
		return nil
	}
	disabled, err := s.pluginStore().Disabled()
	if err != nil {
		return err
	}
	for i := range sw.files {
		if name := s.pluginOf(sw.files[i]); name != "" {
			sw.addPlugin(&sw.files[i], name, slices.Contains(disabled, name))
		}
	}
	return nil
}

func (sw *packSwitch) addPlugin(f *receipt.File, name string, isOff bool) {
	if (sw.on && f.Off && isOff) || (!sw.on && !isOff) {
		sw.plugins = append(sw.plugins, name)
	}
	f.Off = !sw.on && (f.Off || !isOff)
}

func (sw *packSwitch) describe(rep *SwitchReport) {
	status := switchVerb(sw.on) + "d"
	if rep.DryRun {
		status = "would-" + switchVerb(sw.on)
	}
	for _, m := range sw.moves {
		rep.Actions = append(rep.Actions, ActionResult{Name: PackModuleWM, Status: status, Path: m.file.Path, Detail: "from here on " + filepath.Base(m.to)})
		rep.Session = rep.Session || !sw.on
		if !sw.on && m.file.Prior != nil {
			rep.Notes = append(rep.Notes, fmt.Sprintf("what the pack replaced at %s comes back only when the pack is removed", m.file.Path))
		}
	}
	for _, name := range sw.plugins {
		rep.Actions = append(rep.Actions, ActionResult{Name: "plugin", Status: status, Path: sw.pluginPath(name), Detail: name})
	}
	rep.Unchanged = sw.idle()
	if len(rep.Actions) == 0 && !rep.Unchanged {
		rep.Actions = append(rep.Actions, ActionResult{Name: "receipt", Status: status, Path: sw.rec.Name, Detail: "no Hyprland file or plugin has to be switched, so only the record changes"})
	}
}

func (sw *packSwitch) idle() bool {
	return len(sw.moves)+len(sw.plugins) == 0 && sw.rec.Enabled == sw.on && sw.rec.Switching == ""
}

func (sw *packSwitch) pluginPath(name string) string {
	for _, f := range sw.files {
		if f.Module == PackModulePlugins && filepath.Base(filepath.Dir(f.Path)) == name {
			return f.Path
		}
	}
	return ""
}

// switchConflicts looks for keys bound since the pack was applied.
func (s *Service) switchConflicts(sw *packSwitch) ([]BindConflict, error) {
	var ops []packOp
	for _, m := range sw.moves {
		if _, err := os.Stat(m.from); err != nil {
			return nil, err
		}
		ops = append(ops, packOp{name: hyprUserDirOp, src: m.from, dst: m.to})
	}
	return s.findBindConflicts(ops), nil
}

func (sw *packSwitch) advice(id string) string {
	name, verb := sw.rec.Name, switchVerb(sw.on)
	switch {
	case sw.opened:
		return fmt.Sprintf("the pack is only partly %sd: run kaiki pack %s %s again, or undo it with kaiki deploy rollback --snapshot=%s", verb, verb, name, id)
	case sw.rec.Switching != "":
		return fmt.Sprintf("nothing was changed; an earlier switch of %s is still unfinished: run kaiki pack %s %s again, or undo it with kaiki deploy rollback --snapshot=%s", name, verb, name, sw.rec.Switching)
	}
	return "nothing was changed"
}

// commitSwitch records the switch before the first file and as done after the
// last one, so one that was cut short is finished by the next.
func (s *Service) commitSwitch(sw *packSwitch, rep *SwitchReport) error {
	stages := []struct {
		name string
		run  func() error
	}{
		{"snapshot", func() error { return s.captureSwitch(sw, rep) }},
		{"open", func() error { return s.openSwitch(sw, rep.SnapshotID) }},
		{"files", func() error { return runMoves(s.packWriteGuard(), sw.moves) }},
		{"plugins", func() error { return s.switchPlugins(sw) }},
		{"record", func() error { return s.RecordWritten(rep.SnapshotID) }},
		{"close", func() error {
			done := sw.rec
			done.Enabled, done.Switching, done.Files = sw.on, "", sw.files
			return s.receipts().Save(done)
		}},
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

// captureSwitch takes the snapshot, or goes on with that of the switch it
// finishes. The receipt is all it needs: a rollback compares it with the present
// one and moves the files back, with whatever the user did to them since.
func (s *Service) captureSwitch(sw *packSwitch, rep *SwitchReport) error {
	ids, err := listSnapshots(s.backupsDir())
	if err != nil {
		return err
	}
	if id := sw.rec.Switching; id != "" && len(ids) > 0 && ids[len(ids)-1] == id {
		rep.SnapshotID = id
		return nil
	}
	prefix := disableProfilePrefix
	if sw.on {
		prefix = enableProfilePrefix
	}
	name := sw.rec.Name
	rep.SnapshotID, err = captureSnapshot(s.backupsDir(), s.now(), s.deps.HomeDir, []string{prefix + name}, []snapshotTarget{s.receiptTarget(name)})
	return err
}

// openSwitch marks every file as switched off until the switch is done: a plugin
// kaiki switched off would otherwise look like one the user did.
func (s *Service) openSwitch(sw *packSwitch, id string) error {
	open := sw.rec
	open.Enabled, open.Switching, open.Files = sw.on, id, slices.Clone(sw.files)
	for i := range open.Files {
		open.Files[i].Off = open.Files[i].Off || sw.rec.Files[i].Off
	}
	err := s.receipts().Save(open)
	sw.opened = err == nil
	if err != nil && id != sw.rec.Switching {
		_ = os.RemoveAll(filepath.Join(s.backupsDir(), id))
	}
	return err
}

func runMoves(guard *writeguard.Guard, moves []fileMove) error {
	for _, m := range moves {
		if needed, err := m.needed(); err != nil {
			return err // a rename would replace what came there since
		} else if !needed {
			continue
		}
		ours := !packFileChanged(guard, receiptAt(m.file, m.from))
		if err := os.Rename(m.from, m.to); err != nil {
			return err
		}
		if !ours {
			continue
		}
		// The ledger goes by path, and has to know the file at its new one too.
		now, err := readVersion(m.to)
		if err == nil && now.exists && !m.file.Original(sha256Hex(now.data)) {
			err = guard.Record(m.to, now.data)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// receiptAt is f with the state that puts it at path.
func receiptAt(f receipt.File, path string) receipt.File {
	f.Off = path != f.Path
	return f
}

func (s *Service) switchPlugins(sw *packSwitch) error {
	if len(sw.plugins) == 0 {
		return s.resyncPluginBar()
	}
	on, off := sw.plugins, []string(nil)
	if !sw.on {
		on, off = off, on
	}
	return s.setPlugins(on, off)
}

func (s *Service) setPlugins(on, off []string) error {
	store := s.pluginStore()
	if len(on) == 0 && len(off) == 0 {
		return nil
	}
	if err := store.Switch(on, off); err != nil {
		return err
	}
	_, err := store.SyncBar()
	return err
}
