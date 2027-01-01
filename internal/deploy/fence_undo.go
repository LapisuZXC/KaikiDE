package deploy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// rcFile is a file with KaikiDE's blocks, and its versions from before each run,
// the newest run first.
type rcFile struct {
	path string
	// fences are more than one when ~/.bash_profile is a link to ~/.bashrc.
	fences []fence
	// names are the paths the runs know the file by: ~/.zshrc is often a link to
	// the one in $ZDOTDIR.
	names   []string
	earlier []fileVersion
}

// rcFiles are the files KaikiDE may have put a block in, each once. $ZDOTDIR may
// have changed since, so the runs are asked for the .zshrc they wrote too.
func (s *Service) rcFiles(h runHistory) []rcFile {
	zshrcs := []string{s.zshrcFence().path, zshrcFenceIn(s.deps.HomeDir).path}
	for path := range h.earlier {
		if filepath.Base(path) == zshrcName {
			zshrcs = append(zshrcs, path)
		}
	}
	slices.Sort(zshrcs)
	fences := []fence{s.bashrcFence(), s.bashProfileFence()}
	for _, path := range slices.Compact(zshrcs) {
		fences = append(fences, zshrcFenceIn(filepath.Dir(path)))
	}
	var files []rcFile
	for _, f := range fences {
		f.path = realPath(f.path)
		i := slices.IndexFunc(files, func(known rcFile) bool { return known.path == f.path })
		if i < 0 {
			i, files = len(files), append(files, rcFile{path: f.path, names: []string{f.path}})
		}
		files[i].fences = append(files[i].fences, f)
	}
	for path := range h.earlier {
		at := realPath(path)
		if i := slices.IndexFunc(files, func(known rcFile) bool { return known.path == at }); i >= 0 {
			files[i].addName(path, h.earlier[path])
		}
	}
	return files
}

// addName adds the versions recorded under one name. Those that go back to before
// KaikiDE's first block go last, where the oldest version is looked for.
func (f *rcFile) addName(path string, versions []fileVersion) {
	f.names = append(f.names, path)
	oldest := versions[len(versions)-1]
	if f.hasBlock(oldest) {
		f.earlier = append(slices.Clone(versions), f.earlier...)
		return
	}
	f.earlier = append(f.earlier, versions...)
}

func (f rcFile) hasBlock(v fileVersion) bool {
	return slices.ContainsFunc(f.fences, func(fc fence) bool {
		blocks, err := fc.find(string(v.data))
		return err != nil || len(blocks) > 0
	})
}

// planBlocksUndo takes every block of KaikiDE's out in one step.
func (f rcFile) planBlocksUndo() (undoStep, error) {
	now, err := readVersion(f.path)
	if err != nil {
		return undoStep{}, err
	}
	whole := undoStep{path: f.path, now: now, to: now}
	for _, fc := range f.fences {
		step, err := planFenceUndo(fc, whole.to, f.earlier)
		if err != nil {
			return undoStep{}, err
		}
		if step.write {
			whole.to, whole.write = step.to, true
		}
	}
	return whole, nil
}

// realPath is where the links of path lead, or path itself when that cannot be told.
func realPath(path string) string {
	if at, err := filepath.EvalSymlinks(path); err == nil {
		return at
	}
	return path
}

// planRcUndo takes the blocks out and, where a pack wrote the file below it, goes
// on to what the pack had replaced. claimed says no other step may touch the file.
func (s *Service) planRcUndo(h runHistory, f rcFile) (step undoStep, claimed bool, err error) {
	step, err = f.planBlocksUndo()
	if err != nil {
		return undoStep{}, false, err
	}
	packs := slices.ContainsFunc(f.earlier, func(v fileVersion) bool { return v.packRun })
	if !step.write {
		return step, !packs, nil // without a block it is the pack's file like any other
	}
	if packs {
		step = s.undoPackBelow(h, f, step)
	}
	return step, true, nil
}

func (s *Service) undoPackBelow(h runHistory, f rcFile, step undoStep) undoStep {
	earlier := make([]fileVersion, len(f.earlier))
	for i, v := range f.earlier {
		earlier[i] = f.withoutBlock(v)
	}
	wrote := func(v fileVersion) bool {
		return slices.ContainsFunc(f.names, func(name string) bool { return s.wrote(h, name, v) })
	}
	now := f.withoutBlock(step.to)
	to, users := undoTarget(now, earlier, wrote(now), wrote)
	step.kept = undoReason(users, !to.same(now))
	if to.exists && to.mode == 0 {
		to.mode = step.to.mode
	}
	step.to = to
	return step
}

// withoutBlock is v before KaikiDE's block went in. strip cannot tell whether the
// newline before the block was the file's own; a recorded version can.
func (f rcFile) withoutBlock(v fileVersion) fileVersion {
	for _, fc := range f.fences {
		if rest, err := fc.strip(string(v.data)); err == nil {
			v.data = []byte(rest)
		}
	}
	for _, known := range f.earlier {
		if v.exists && known.exists && !f.hasBlock(known) && sameLines(string(known.data), string(v.data)) {
			v.data = known.data
		}
	}
	return v
}

func sameLines(a, b string) bool { return strings.TrimRight(a, "\n") == strings.TrimRight(b, "\n") }

// rcFenceOf is the fence of an rc file that a deploy, not a pack, recorded.
func (s *Service) rcFenceOf(entry BackupEntry) (fence, bool) {
	if entry.Pack != "" {
		return fence{}, false
	}
	for _, f := range []fence{s.bashrcFence(), s.bashProfileFence()} {
		if f.path == entry.TargetPath {
			return f, true
		}
	}
	if filepath.Base(entry.TargetPath) == zshrcName {
		return zshrcFenceIn(filepath.Dir(entry.TargetPath)), true
	}
	return fence{}, false
}

// undoEditedRc undoes one run in an rc file the user has changed since: only the
// block goes back to what it was. done is false for a file without such changes,
// which goes back byte for byte. One that was not there before and is reached by a
// link goes here too: the file behind the link is KaikiDE's, the link is not.
func (r *fileRestorer) undoEditedRc(entry BackupEntry, before fileVersion) (done bool, err error) {
	f, isRc := r.s.rcFenceOf(entry)
	if !isRc {
		return false, nil
	}
	now, err := readVersion(entry.TargetPath)
	if err != nil {
		return false, err
	}
	linked := !before.exists && isLink(entry.TargetPath)
	if !now.exists || now.same(before) {
		return linked, nil // a link to nothing is as it was
	}
	if sha256Hex(now.data) == entry.WrittenSHA256 && !linked {
		return false, nil
	}
	return true, r.putBlockBack(f, entry, now, before)
}

func (r *fileRestorer) putBlockBack(f fence, entry BackupEntry, now, before fileVersion) error {
	step, err := planBlockBack(f, now, before)
	if err != nil {
		r.skip(entry, "its KaikiDE block is damaged, and it has changes of yours")
		return nil //nolint:nilerr // the reason is reported; the file stays whole
	}
	if !step.write {
		r.skip(entry, "changed since, and KaikiDE's block is no longer in it")
		return nil
	}
	if err := step.run(r.guard, r.rep.DryRun, r.rep); err != nil {
		return err
	}
	r.back[entry.TargetPath] = step.to
	return nil
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// planBlockBack puts the block of before in place of the one in now, or takes it
// out when there was none.
func planBlockBack(f fence, now, before fileVersion) (undoStep, error) {
	blocks, err := f.find(string(before.data))
	if err != nil {
		return undoStep{}, err
	}
	if len(blocks) == 0 {
		f.path = realPath(f.path)
		return planFenceUndo(f, now, []fileVersion{before})
	}
	here, err := f.find(string(now.data))
	if err != nil || len(here) == 0 {
		return undoStep{}, err
	}
	content, err := f.upsert(string(now.data), string(before.data[blocks[0].start:blocks[0].end]))
	if err != nil {
		return undoStep{}, err
	}
	to := fileVersion{exists: true, data: []byte(content), mode: now.mode}
	return undoStep{path: f.path, now: now, to: to, write: !to.same(now)}, nil
}
