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

// What a removal does with one file of the pack.
const (
	removeDelete  = "delete"
	removeRestore = "restore"
	// removeSave moves an edited file to where nothing loads it.
	removeSave = "save"
	removeKeep = "keep"
	// removeNothing is for a file that is gone, or already what it was before
	// the pack.
	removeNothing = "nothing"
)

type removeStep struct {
	file   receipt.File
	action string
	now    fileVersion
	// at is where the file stands. to is what stands at dest afterwards, but for
	// a file that is kept; the two differ for a file that is switched off.
	at, dest string
	to       fileVersion
	// there is what stands at dest now, and blocked that it is the user's, so
	// what the pack had replaced cannot come back.
	there   fileVersion
	blocked bool
	// unsure says the step could not be planned: something cannot be read.
	unsure bool
	reason string
	// savedAs is where removeSave moves the file; saved says a run that was cut
	// short has put the copy there.
	savedAs string
	saved   bool
	// record says the version that comes back is KaikiDE's own output, which the
	// write ledger has to know.
	record bool
}

// moved says the file does not stand where what it replaced goes.
func (st removeStep) moved() bool { return st.at != st.dest }

func (st removeStep) changes() bool { return st.action != removeKeep && st.action != removeNothing }

// planFileSteps decides on each file of rec. In the config directories still the
// pack stays, so there each file is judged alone.
func (s *Service) planFileSteps(guard *writeguard.Guard, rec receipt.Receipt, others []receipt.Receipt, still []string, rep *RemoveReport) ([]removeStep, error) {
	steps := make([]removeStep, 0, len(rec.Files))
	for _, f := range rec.Files {
		st, err := s.planFileStep(guard, rec.Name, f, others)
		if err != nil {
			return nil, err
		}
		if st.blocked {
			rep.Kept = append(rep.Kept, KeptFile{Path: st.dest, Reason: "a new file, not the pack's", Prior: s.priorOf(rec.Name, f)})
		}
		steps = append(steps, st)
	}
	s.keepConfigUnits(guard, rec, others, still, steps, rep)
	for _, st := range steps {
		if st.action == removeKeep && st.reason != "" {
			rep.Kept = append(rep.Kept, KeptFile{Path: st.file.Path, Reason: st.reason, Prior: s.priorOf(rec.Name, st.file)})
		}
	}
	return steps, nil
}

func (s *Service) priorOf(name string, f receipt.File) string {
	if f.Prior == nil {
		return ""
	}
	return s.receipts().PriorPath(name, *f.Prior)
}

func (s *Service) planFileStep(guard *writeguard.Guard, name string, f receipt.File, others []receipt.Receipt) (removeStep, error) {
	st := removeStep{file: f, action: removeKeep, record: f.TakenFrom != nil && !f.TakenFrom.Edited}
	st.at, st.dest = f.Standing(), s.returned(f, others).Standing()
	if info, err := os.Lstat(st.at); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		st.reason = "a link of yours"
		return st, nil
	}
	if st.reason = s.readStep(name, &st); st.reason != "" {
		st.unsure = true
		return st, nil
	}
	return st, s.chooseAction(guard, name, &st)
}

// readStep reads the versions the step chooses between, and returns why it
// cannot.
func (s *Service) readStep(name string, st *removeStep) string {
	var err error
	if st.now, err = readVersion(st.at); err != nil {
		return "cannot be read: " + err.Error()
	}
	if st.to, err = s.priorVersion(name, st.file); err != nil {
		return "what it replaced cannot be read: " + err.Error()
	}
	if link := st.file.TakenFrom; link != nil && link.File.Original(sha256Hex(st.to.data)) {
		st.record = false // that pack never got to write its own
	}
	if !st.moved() {
		return ""
	}
	if st.there, err = readVersion(st.dest); err != nil {
		return st.dest + " cannot be read: " + err.Error()
	}
	if st.to.exists && st.there.exists && !st.there.same(st.to) {
		st.blocked, st.to = true, fileVersion{}
	}
	return ""
}

// returned is the file as the pack it goes back to has it, which may be
// disabled, or as the user had it.
func (s *Service) returned(f receipt.File, others []receipt.Receipt) receipt.File {
	link := f.TakenFrom
	if link == nil {
		return receipt.File{Path: f.Path}
	}
	back := link.File
	back.Off = isHyprUserFile(f.Path) && slices.ContainsFunc(others, func(r receipt.Receipt) bool { return r.Name == link.Pack && !r.Enabled })
	return back
}

// priorVersion is what the pack had replaced, or no file.
func (s *Service) priorVersion(name string, f receipt.File) (fileVersion, error) {
	if f.Prior == nil {
		return fileVersion{}, nil
	}
	data, err := s.receipts().ReadPrior(name, *f.Prior)
	if err != nil {
		return fileVersion{}, err
	}
	return fileVersion{exists: true, data: data, mode: f.Prior.Mode}, nil
}

func (s *Service) chooseAction(guard *writeguard.Guard, name string, st *removeStep) (err error) {
	switch {
	case st.done():
		st.action = removeNothing
	case !s.editedByUser(guard, st.file):
		st.action = removeDelete
		if st.to.exists {
			st.action = removeRestore
		}
	case s.savedName(st.file) != "":
		st.action = removeSave
		st.savedAs, st.saved, err = s.receipts().Free(name, s.savedName(st.file), st.now.data, nil)
	default:
		st.reason = "changed since the pack wrote it"
	}
	return err
}

func (st removeStep) done() bool {
	if st.moved() {
		return !st.now.exists && (!st.to.exists || st.there.same(st.to))
	}
	return st.now.same(st.to)
}

// editedByUser asks what a rollback asks, so that all of them keep the same files.
func (s *Service) editedByUser(guard *writeguard.Guard, f receipt.File) bool {
	if f.Path != s.hypridlePath() {
		return packFileChanged(guard, f)
	}
	now, err := readVersion(f.Path)
	if err != nil || !now.exists || f.Wrote(sha256Hex(now.data)) {
		return err != nil
	}
	return s.userTookOver(BackupEntry{TargetPath: f.Path, WrittenSHA256: f.SHA256})
}

// savedName is where among the saved files an edited one goes, "" for a file
// that stays. Hyprland loads everything in user.d and the bar shows every
// plugin, so left there an edited one would keep the pack running.
func (s *Service) savedName(f receipt.File) string {
	if filepath.Dir(f.Path) == filepath.Join(s.deps.ConfigDir, "hypr", hyprUserDir) {
		return filepath.Join(hyprUserDir, filepath.Base(f.Path))
	}
	if f.Module == PackModulePlugins {
		if rel, err := filepath.Rel(s.pluginStore().Dir, f.Path); err == nil && filepath.IsLocal(rel) {
			return filepath.Join(packPluginsDir, rel)
		}
	}
	return ""
}

// keepConfigUnits treats each ~/.config/<dir> as a whole, as an apply does. A
// file that was changed or added there works with the pack's files, and half of
// an app's config is worse than either version of it.
func (s *Service) keepConfigUnits(guard *writeguard.Guard, rec receipt.Receipt, others []receipt.Receipt, still []string, steps []removeStep, rep *RemoveReport) {
	units := make(map[string][]int)
	var dirs []string
	for i, st := range steps {
		if st.file.Module != PackModuleConfig {
			continue
		}
		unit := s.configUnit(st.file.Path)
		if slices.Contains(still, unit) {
			continue
		}
		if units[unit] == nil {
			dirs = append(dirs, unit)
		}
		units[unit] = append(units[unit], i)
	}
	for _, dir := range dirs {
		why := unitKeepReason(guard, dir, rec, others, steps, units[dir])
		if why == "" {
			continue
		}
		rep.KeptDirs = append(rep.KeptDirs, KeptFile{Path: dir, Reason: why})
		for _, i := range units[dir] {
			keepWithUnit(&steps[i])
		}
	}
}

// keepWithUnit keeps a file for its directory's sake. The report names the
// directory, and of its files only those that had replaced something.
func keepWithUnit(st *removeStep) {
	if !st.changes() {
		return
	}
	st.action, st.reason = removeKeep, ""
	if st.to.exists {
		st.reason = "its directory is kept whole"
	}
}

func unitKeepReason(guard *writeguard.Guard, dir string, rec receipt.Receipt, others []receipt.Receipt, steps []removeStep, members []int) string {
	if info, err := os.Lstat(dir); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return "it is a link of yours"
	}
	for _, i := range members {
		if steps[i].action == removeKeep {
			rel, _ := filepath.Rel(dir, steps[i].file.Path)
			return rel + ": " + steps[i].reason
		}
	}
	known := make(map[string]bool)
	for _, r := range append(slices.Clone(others), rec) {
		for _, f := range r.Files {
			known[f.Path] = true
		}
	}
	if i := slices.IndexFunc(rec.ConfigDirs, func(d receipt.ConfigDir) bool { return d.Path == dir }); i >= 0 {
		for _, rel := range rec.ConfigDirs[i].Beside {
			known[filepath.Join(dir, filepath.FromSlash(rel))] = true
		}
	}
	foreign, err := foreignFiles(guard, dir, known)
	if err != nil {
		return err.Error()
	}
	return foreignReason(foreign)
}

func foreignReason(foreign []string) string {
	if len(foreign) == 0 {
		return ""
	}
	shown := strings.Join(foreign[:min(len(foreign), maxSkipExamples)], ", ")
	if len(foreign) > maxSkipExamples {
		shown += ", ..."
	}
	return "it has files the pack did not bring: " + shown
}

// runRemoveSteps changes the files and then the package lists, or in a dry run
// reports what it would change.
func (s *Service) runRemoveSteps(rem *removal, rep *RemoveReport) error {
	guard := s.packWriteGuard()
	hyprDir := filepath.Join(s.deps.ConfigDir, "hypr") + string(filepath.Separator)
	for _, st := range rem.steps {
		st.clean(rep.DryRun)
		if !st.changes() {
			if err := st.finish(guard, rep.DryRun); err != nil {
				return err
			}
			continue
		}
		if err := st.runAndReport(guard, rep); err != nil {
			return err
		}
		rep.Session = rep.Session || (filepath.Ext(st.at) == ".lua" && strings.HasPrefix(st.at, hyprDir))
	}
	for _, l := range rem.lists {
		act := l.describe(rep.DryRun)
		if rep.DryRun {
			rep.Actions = append(rep.Actions, act)
			continue
		}
		if err := l.run(guard); err != nil {
			act.Status, act.Error = "failed", err.Error()
			rep.Actions = append(rep.Actions, act)
			return err
		}
		rep.Actions = append(rep.Actions, act)
	}
	return nil
}

func (st removeStep) runAndReport(guard *writeguard.Guard, rep *RemoveReport) error {
	act := st.describe(rep.DryRun)
	if !rep.DryRun {
		if err := st.run(guard); err != nil {
			act.Status, act.Error = "failed", err.Error()
			rep.Actions = append(rep.Actions, act)
			return err
		}
	}
	rep.add(st, act)
	return nil
}

func (rep *RemoveReport) add(st removeStep, act ActionResult) {
	rep.Actions = append(rep.Actions, act)
	if st.action == removeSave {
		rep.Saved = append(rep.Saved, SavedFile{Path: st.file.Path, SavedAs: st.savedAs})
	}
	if st.to.exists {
		rep.Restored++
	} else {
		rep.Removed++
	}
}

func (st removeStep) describe(dryRun bool) ActionResult {
	act := ActionResult{Name: st.file.Module, Status: "removed", Path: st.at}
	if st.to.exists {
		act.Path = st.dest
		act.Status, act.Detail = "restored", "as it was before the pack"
		if st.file.TakenFrom != nil {
			act.Detail = "the version of pack " + st.file.TakenFrom.Pack
		}
	}
	if st.action == removeSave {
		act.Detail = strings.TrimPrefix(act.Detail+"; your edited version is in "+st.savedAs, "; ")
	}
	if dryRun {
		act.Status = map[string]string{"removed": "would-remove", "restored": "would-restore"}[act.Status]
	}
	return act
}

func (st removeStep) run(guard *writeguard.Guard) error {
	if err := unchangedSince(guard, st.at, st.now); err != nil {
		return err
	}
	if st.action == removeSave && !st.saved {
		if err := writeAtomic(st.savedAs, st.now.data, st.now.mode); err != nil {
			return fmt.Errorf("save your version of %s: %w", st.at, err)
		}
	}
	if err := st.putBack(guard); err != nil || (st.to.exists && !st.moved()) {
		return err
	}
	if err := os.Remove(st.at); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (st removeStep) putBack(guard *writeguard.Guard) error {
	if !st.to.exists || (st.moved() && st.there.exists) {
		return nil
	}
	if st.moved() {
		if err := unchangedSince(guard, st.dest, st.there); err != nil {
			return err
		}
	}
	err := writeAtomic(st.dest, st.to.data, st.to.mode)
	if err == nil && st.record {
		err = guard.Record(st.dest, st.to.data)
	}
	return err
}

// clean deletes what killed writes of the file left. Without the content that was
// being written, half of it cannot be told from a file of the user's.
func (st removeStep) clean(dryRun bool) {
	if dryRun || st.action == removeKeep {
		return
	}
	dropLeftovers(st.file.Path, func(data []byte) bool { return len(data) == 0 || st.file.Wrote(sha256Hex(data)) })
}

// finish notes in the ledger what a run that was cut short had put back.
func (st removeStep) finish(guard *writeguard.Guard, dryRun bool) error {
	if dryRun || !st.record || st.action != removeNothing || !st.to.exists {
		return nil
	}
	return guard.Record(st.dest, st.to.data)
}

// listStep is the new content of a package list.
type listStep struct {
	path   string
	was    fileVersion
	data   []byte
	mode   os.FileMode
	detail string
}

// goes says the list is empty now and its file is deleted. A link is the user's
// and stays, with nothing in the file it leads to.
func (l listStep) goes() bool {
	info, err := os.Lstat(l.path)
	return len(l.data) == 0 && (err != nil || info.Mode()&fs.ModeSymlink == 0)
}

func (l listStep) describe(dryRun bool) ActionResult {
	act := ActionResult{Name: "package-list", Status: "changed", Path: l.path, Detail: l.detail}
	if l.goes() {
		act.Status = "removed"
	}
	if dryRun {
		act.Status = map[string]string{"removed": "would-remove", "changed": "would-change"}[act.Status]
	}
	return act
}

func (l listStep) run(guard *writeguard.Guard) error {
	if err := unchangedSince(guard, l.path, l.was); err != nil {
		return err
	}
	if !l.goes() {
		return writeAtomic(l.path, l.data, l.mode)
	}
	if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// planLists takes the lines out that the pack added and no other pack brings
// too. Such a line is from now on the other pack's to take out.
func (s *Service) planLists(rem *removal, others []receipt.Receipt, rep *RemoveReport) {
	if !rem.rec.ListsRecorded {
		rep.Notes = append(rep.Notes, fmt.Sprintf("this pack was applied before kaiki recorded package names, so the lists in %s stay as they are; to have the names taken out, apply the pack once more before you remove it", filepath.Join(s.deps.ConfigDir, "kaiki")))
		return
	}
	var left []string
	for _, l := range rem.rec.Lists {
		now, err := readVersion(l.Path)
		if err != nil {
			rep.Kept = append(rep.Kept, KeptFile{Path: l.Path, Reason: "cannot be read, so the names the pack added stay in it: " + err.Error()})
			left = append(left, packageNames(l.Lines)...)
			continue
		}
		needed := linesOf(others, l.Path)
		drop := without(l.Added, needed)
		data := appendListLines(dropListLines(now.data, drop), without(l.Dropped, listLines(now.data)))
		left = append(left, packageNames(listLines(data))...)
		if stays := packageNames(intersect(without(l.Lines, drop), listLines(data))); len(stays) > 0 {
			rep.Notes = append(rep.Notes, fmt.Sprintf("still in %s, because you, another pack or an earlier KaikiDE had them there: %s", l.Path, strings.Join(stays, " ")))
		}
		if now.exists && string(data) != string(now.data) {
			rem.lists = append(rem.lists, listStep{path: l.Path, was: now, data: data, mode: now.mode, detail: "without " + strings.Join(packageNames(intersect(listLines(now.data), drop)), " ")})
		}
	}
	for _, l := range rem.rec.Lists {
		names := without(packageNames(l.Lines), slices.Concat(left, packageNames(linesOf(others, l.Path)), corePackages()))
		if filepath.Base(l.Path) == "pkg_aur.lst" {
			rep.AURPackages = names
		} else {
			rep.Packages = names
		}
	}
}

// dropListLines leaves every other byte of the list as it is.
func dropListLines(raw []byte, drop []string) []byte {
	var out strings.Builder
	for line := range strings.Lines(string(raw)) {
		if !slices.Contains(drop, strings.TrimSpace(line)) {
			out.WriteString(line)
		}
	}
	return []byte(out.String())
}

func linesOf(packs []receipt.Receipt, path string) []string {
	var lines []string
	for _, r := range packs {
		for _, l := range r.Lists {
			if l.Path == path {
				lines = append(lines, l.Lines...)
			}
		}
	}
	return lines
}

func packageNames(lines []string) []string {
	var names []string
	for _, line := range lines {
		if name := packageLineName(line); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}
