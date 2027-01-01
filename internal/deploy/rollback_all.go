package deploy

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// undoStep is what a rollback of every run does to one file.
type undoStep struct {
	path string
	// now is what stands there, and to what will.
	now, to fileVersion
	// write says the file changes; a kept file may be written too, when a later
	// run replaced the user's version.
	write bool
	// from is where a Hyprland file that is switched off stands, "" for any other.
	from string
	// kept is why the file stays the user's, "" when it goes back to what it was.
	kept string
}

// rollbackAll goes back to before the first recorded run. The whole plan is made
// before the first write, so a file it cannot handle stops it with nothing undone,
// and the snapshots go last, so a failed run can be repeated.
func (s *Service) rollbackAll(ctx context.Context, dryRun bool) (RollbackReport, error) {
	rep := RollbackReport{DryRun: dryRun}
	h, err := loadHistory(s.backupsDir())
	if err != nil {
		return rep, err
	}
	steps, err := s.planUndo(h)
	if err != nil {
		return rep, err
	}
	if len(h.ids) == 0 && len(steps) == 0 {
		return rep, ErrNoSnapshots
	}
	rep.Snapshots = len(h.ids)
	forget, err := s.pluginsToForget()
	if err != nil {
		return rep, err
	}
	if err := s.runUndo(steps, slices.Collect(maps.Values(h.receipts)), &rep); err != nil {
		return rep, err
	}
	if err := s.undoOMB(ctx, h.clonedOMB, dryRun, &rep); err != nil || dryRun {
		return rep, err
	}
	if err := s.pluginStore().Switch(forget, nil); err != nil {
		return rep, err
	}
	removeCreatedDirs(h.createdDirs)
	return rep, s.deleteSnapshots(h.ids)
}

// pluginsToForget are the plugins that are off because of a pack, all of which go.
func (s *Service) pluginsToForget() ([]string, error) {
	receipts, _, err := s.packRecords()
	var names []string
	for _, r := range receipts {
		names = append(names, s.offPlugins(r)...)
	}
	return names, err
}

// switchedOff are the Hyprland files of disabled packs, by the path they are
// known by.
func (s *Service) switchedOff() map[string]string {
	off := make(map[string]string)
	receipts, _, err := s.packRecords()
	if err != nil {
		return off
	}
	for _, r := range receipts {
		for _, f := range r.Files {
			if there, err := exists(f.Standing()); err == nil && there && f.Standing() != f.Path {
				off[f.Path] = f.Standing()
			}
		}
	}
	return off
}

func (s *Service) runUndo(steps []undoStep, receipts []receiptStep, rep *RollbackReport) error {
	saved, guard := s.savedPriors(), s.packWriteGuard()
	for _, step := range steps {
		if step.kept != "" {
			step.kept += saved.hint(step.path)
		}
		if err := step.run(guard, rep.DryRun, rep); err != nil {
			return err
		}
	}
	return s.restoreReceipts(receipts, rep)
}

func (s *Service) deleteSnapshots(ids []string) error {
	for _, id := range slices.Backward(ids) {
		if err := os.RemoveAll(filepath.Join(s.backupsDir(), id)); err != nil {
			return fmt.Errorf("cleanup snapshot %s: %w", id, err)
		}
	}
	return nil
}

func (s *Service) planUndo(h runHistory) ([]undoStep, error) {
	var steps []undoStep
	for _, f := range s.undoFences(h) {
		step, err := planFenceUndo(f, h.earlier[f.path])
		if err != nil {
			return nil, err
		}
		// A .zshrc elsewhere may be a pack's: it is a fence only with a block in it.
		if step.write || filepath.Dir(f.path) == s.deps.HomeDir {
			delete(h.earlier, f.path)
		}
		if step.write {
			steps = append(steps, step)
		}
	}
	guard, off := s.packWriteGuard(), s.switchedOff()
	steps = append(steps, s.planTakenUndo(guard)...)
	for _, path := range slices.Sorted(maps.Keys(h.earlier)) {
		if step := s.planFileUndo(guard, h, path, off[path]); step.write || step.kept != "" {
			steps = append(steps, step)
		}
	}
	return steps, nil
}

// undoFences are the rc files KaikiDE may have put a block in. $ZDOTDIR may have
// changed since, so the runs are asked for the .zshrc they wrote too.
func (s *Service) undoFences(h runHistory) []fence {
	dirs := []string{s.deps.HomeDir, s.zdotdir()}
	for path := range h.earlier {
		if filepath.Base(path) == zshrcName {
			dirs = append(dirs, filepath.Dir(path))
		}
	}
	slices.Sort(dirs)
	fences := []fence{s.bashrcFence(), s.bashProfileFence()}
	for _, dir := range slices.Compact(dirs) {
		fences = append(fences, zshrcFenceIn(dir))
	}
	return fences
}

// planTakenUndo finds what an unfinished apply has not cleared of a pack it takes
// files from, or has put back there, while its own file stands in the other
// place. An edit there is left to planFileUndo.
func (s *Service) planTakenUndo(guard *writeguard.Guard) []undoStep {
	receipts, _, err := s.packRecords()
	if err != nil {
		return nil // the receipts themselves are reported
	}
	var steps []undoStep
	for _, r := range receipts {
		if r.Status != receipt.StatusPending {
			continue
		}
		for _, f := range r.Files {
			if step := notCleared(guard, f); step.write {
				steps = append(steps, step)
			}
		}
	}
	return steps
}

func notCleared(guard *writeguard.Guard, f receipt.File) undoStep {
	if f.TakenFrom == nil || f.TakenFrom.File.Standing() == f.Standing() {
		return undoStep{}
	}
	if here, err := exists(f.Standing()); !f.TakenFrom.File.Off && (err != nil || !here) {
		return undoStep{} // planFileUndo looks there itself
	}
	was := f.TakenFrom.File
	now, err := readVersion(was.Standing())
	if err != nil || !now.exists {
		return undoStep{} // nothing there, or nothing that can be told
	}
	sum := sha256Hex(now.data)
	kaikis := guard.Recorded(was.Standing()) || (was.Wrote(sum) && !was.Original(sum))
	return undoStep{path: was.Standing(), now: now, write: kaikis}
}

// planFenceUndo takes KaikiDE's block out of an rc file and leaves every other
// line, unlike a snapshot, which would also undo the user's later edits.
func planFenceUndo(f fence, earlier []fileVersion) (undoStep, error) {
	content, _, err := f.read()
	if err != nil {
		return undoStep{}, err
	}
	rest, err := f.strip(content)
	if err != nil || rest == content {
		return undoStep{}, err
	}
	if strings.TrimSpace(rest) == strings.TrimSpace(f.created) {
		rest = ""
	}
	original, existed := f.original(earlier)
	if existed && strings.TrimRight(rest, "\n") == strings.TrimRight(original, "\n") {
		rest = original
	}
	step := undoStep{path: f.path, now: fileVersion{exists: true, data: []byte(content)}, write: true}
	if existed || strings.TrimSpace(rest) != "" {
		step.to = fileVersion{exists: true, data: []byte(rest)}
		if info, err := os.Stat(f.path); err == nil {
			step.to.mode = info.Mode().Perm()
		}
	}
	return step, nil
}

// original is the file as it was before KaikiDE first wrote its block, and
// whether there was one.
func (f fence) original(earlier []fileVersion) (string, bool) {
	if len(earlier) == 0 || !earlier[len(earlier)-1].exists {
		return "", false
	}
	content := string(earlier[len(earlier)-1].data)
	rest, err := f.strip(content)
	if err != nil || (rest != content && strings.TrimSpace(rest) == "") {
		return "", false
	}
	return rest, true
}

func (s *Service) planFileUndo(guard *writeguard.Guard, h runHistory, path, from string) undoStep {
	step := undoStep{path: path, from: from}
	at := step.at()
	now, err := readVersion(at)
	if err != nil {
		step.kept = "cannot be read: " + err.Error()
		return step
	}
	wrote := func(v fileVersion) bool { return s.wrote(h, path, v) }
	to, users := undoTarget(now, h.earlier[path], wrote(now) || h.shortened(path, now) || s.ledgerOwns(guard, at) || guard.Recorded(at), wrote)
	step.now, step.to, step.write = now, to, !to.same(now)
	step.kept = undoReason(users, step.write)
	if users && step.write {
		step.backTo(to.stood)
	}
	if info, err := os.Lstat(at); err == nil && !to.exists && info.Mode()&os.ModeSymlink != 0 {
		step.write, step.kept = false, "a link of yours"
	}
	step.yieldToNewFile()
	return step
}

// backTo sends the user's version of a file that was switched off back to where
// nothing loads it.
func (u *undoStep) backTo(stood string) {
	if at := u.at(); stood != "" && stood != at && onPath(stood) == u.path {
		u.path, u.from = stood, at
	}
}

// yieldToNewFile keeps what the user put where a file that is switched off had
// stood.
func (u *undoStep) yieldToNewFile() {
	if u.from == "" || !u.write || !u.to.exists {
		return
	}
	if there, err := exists(u.path); err != nil || there {
		u.to, u.write, u.kept = fileVersion{}, u.now.exists, "a new file of yours; what the pack had replaced does not come back"
	}
}

func undoReason(users, write bool) string {
	switch {
	case !users:
		return ""
	case write:
		return "your version from before a later run replaced it"
	}
	return "changed since KaikiDE wrote it"
}

// undoTarget walks back through the versions of a file, newest first, for as long
// as the version it stands on is KaikiDE's. It stops at one the user made (users
// is true) or ends at the file as it was before the first run.
func undoTarget(now fileVersion, earlier []fileVersion, ours bool, wrote func(fileVersion) bool) (to fileVersion, users bool) {
	if !ours && now.same(earlier[len(earlier)-1]) {
		return now, false
	}
	to = now
	last := len(earlier) - 1
	for i, before := range earlier {
		same := to.same(before)
		switch {
		case !ours && !same:
			return to, true
		case !same && before.unchanged:
			// Something else, such as the undo of a run below it, has changed
			// the file since: this run has nothing to take back.
			continue
		case before.adopted(i == last):
			// It was there, just so, before the first pack that has it.
			return before, false
		}
		to, ours = before, before.isOurs(ours && same, i == last, wrote)
	}
	return endOfHistory(to, ours)
}

// adopted says the first run that touched the file was a pack that found it there
// as its own version.
func (v fileVersion) adopted(oldest bool) bool { return oldest && v.unchanged && v.packRun }

// isOurs reports whether v is KaikiDE's output. What the ledger said of the
// oldest version is not used: with no run below it, that is where to stop.
func (v fileVersion) isOurs(sameAsOurs, oldest bool, wrote func(fileVersion) bool) bool {
	return sameAsOurs || wrote(v) || (v.kaikiWrote && !oldest)
}

// endOfHistory answers for undoTarget when no version stopped it.
func endOfHistory(to fileVersion, ours bool) (fileVersion, bool) {
	if ours { // no file, or the oldest snapshot was taken over an earlier install
		return fileVersion{}, false
	}
	return to, false
}

// wrote reports whether v, a version of the file at path, is KaikiDE's output.
// "No file" counts: there is nothing of the user's to keep in it.
func (s *Service) wrote(h runHistory, path string, v fileVersion) bool {
	switch {
	case !v.exists, !v.oldest && h.shortened(path, v), strings.HasPrefix(path, filepath.Dir(s.profileStatePath())+string(filepath.Separator)):
		return true
	case slices.Contains(h.written[path], sha256Hex(v.data)):
		return true
	case path == s.hypridlePath(), path == s.editorEnvPath(), path == s.fishPath():
		// These files carry the same first line.
		return bytes.Contains(v.data, []byte(hypridle.Marker))
	default:
		return s.isShippedDefault(path, v.data)
	}
}

// shortened reports whether v is a package list as the removal of a pack left
// it. The oldest version may be the very same, and it is the user's.
func (h runHistory) shortened(path string, v fileVersion) bool {
	return slices.Contains(h.lists[path], sha256Hex(v.data))
}

// isShippedDefault recognizes an unchanged starter config whose snapshot, taken
// by an older KaikiDE, does not say what the run wrote.
func (s *Service) isShippedDefault(path string, data []byte) bool {
	for _, entry := range defaultBundleFiles() {
		if path == filepath.Join(s.deps.ConfigDir, entry.relConfigPath) {
			raw, err := configs.Defaults.ReadFile(entry.embedPath)
			return err == nil && bytes.Equal(raw, data)
		}
	}
	return false
}

// ledgerOwns asks the ledger, which packs and theme switches keep of what they
// last wrote, about a file. KaikiDE's own directories are not in
// it, and the guard calls everything there KaikiDE's, settings the user changed
// after a pack included, so those files are left to the snapshots.
func (s *Service) ledgerOwns(guard *writeguard.Guard, path string) bool {
	for _, dir := range []string{filepath.Join(s.deps.ConfigDir, "kaiki"), s.dataDir(), s.stateDir(), filepath.Join(s.userShareDir(), "fonts", "kaiki")} {
		if strings.HasPrefix(path, filepath.Clean(dir)+string(filepath.Separator)) {
			return false
		}
	}
	return guard.Owns(path)
}

// at is where the file stands now.
func (u undoStep) at() string { return cmp.Or(u.from, u.path) }

// reported is the path the report names: that of the file it speaks of.
func (u undoStep) reported() string {
	if !u.write || (u.kept == "" && !u.to.exists) {
		return u.at()
	}
	return u.path
}

func (u undoStep) run(guard *writeguard.Guard, dryRun bool, rep *RollbackReport) error {
	act := ActionResult{Name: "file", Path: u.reported(), Detail: u.kept}
	switch {
	case u.kept != "":
		act.Status = "kept"
		rep.Kept++
	case u.to.exists:
		act.Status = "restored"
		rep.Restored++
	default:
		act.Status = "removed"
		rep.Removed++
	}
	if dryRun && u.kept == "" {
		act.Status = map[string]string{"restored": "would-restore", "removed": "would-remove"}[act.Status]
	}
	var err error
	if u.write && !dryRun {
		if err = u.apply(guard); err != nil {
			act.Status, act.Error = "failed", err.Error()
		}
	}
	rep.Actions = append(rep.Actions, act)
	return err
}

func (u undoStep) apply(guard *writeguard.Guard) error {
	if err := unchangedSince(guard, u.at(), u.now); err != nil {
		return err
	}
	if !u.to.exists {
		return removeFiles([]string{u.at()})
	}
	mode := u.to.mode
	if mode == 0 {
		mode = 0o644
	}
	if err := writeAtomic(u.path, u.to.data, mode); err != nil || u.from == "" {
		return err
	}
	return removeFiles([]string{u.from})
}

// undoOMB removes the oh-my-bash a run cloned, unless the user added to it.
func (s *Service) undoOMB(ctx context.Context, dir string, dryRun bool, rep *RollbackReport) error {
	if dir == "" {
		return nil
	}
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	}
	if why := s.ombChanges(ctx, dir); why != "" {
		rep.Actions = append(rep.Actions, ActionResult{Name: "oh-my-bash", Status: "kept", Path: dir, Detail: why})
		rep.Kept++
		return nil
	}
	act, err := removeOMBIfCloned(dir, dryRun)
	rep.Actions = append(rep.Actions, act)
	rep.OMBRemoved = err == nil && !dryRun
	return err
}

// ombChanges says what in the clone is not upstream's, "" when nothing is. git
// ignores custom/, where users put their themes and plugins, so ignored files
// count; cache/ and log/ are oh-my-bash's own.
func (s *Service) ombChanges(ctx context.Context, dir string) string {
	if s.deps.Runner == nil {
		return "cannot be checked for your files without git"
	}
	out, _, err := s.deps.Runner.Run(ctx, "git", "--no-optional-locks", "-C", dir, "status", "--porcelain", "--ignored")
	if err != nil {
		return "cannot be checked for your files: " + err.Error()
	}
	for line := range strings.Lines(out) {
		const statusWidth = 3 // "!! path"
		line = strings.TrimRight(line, "\n")
		if len(line) <= statusWidth {
			continue
		}
		file := line[statusWidth:]
		if !strings.HasPrefix(file, "cache/") && !strings.HasPrefix(file, "log/") {
			return "has files of yours: " + file
		}
	}
	return ""
}
