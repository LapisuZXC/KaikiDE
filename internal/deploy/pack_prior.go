package deploy

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// packProfilePrefix marks the snapshot of a pack apply; the pack's label follows.
const packProfilePrefix = "pack:"

// keepPriors saves what stands where the pack writes for the first time.
func (s *Service) keepPriors(claim *packClaim, label string) error {
	runs := s.earlierPackRuns(claim, label)
	if err := claim.adoptLists(runs); err != nil {
		return err
	}
	guard := s.packWriteGuard()
	for _, op := range claim.fresh {
		now, err := readVersion(claim.replaces(op))
		if err != nil {
			return err
		}
		if now.exists {
			// Until the pack's version is there, this one is no edit of it, and
			// neither the ledger nor the prior need know it.
			claim.noteEarlier(op.dst, sha256Hex(now.data))
		}
		if !claim.taken[op.dst] {
			now = s.beforePack(guard, runs, op, now)
		} else if err := s.lookPastTaken(claim, runs, op.dst); err != nil {
			return err
		}
		if !now.exists || claim.isOwnFromBefore(op, now) {
			continue
		}
		prior, err := s.receipts().KeepPrior(claim.rec.Name, now.data, now.mode)
		if err != nil {
			return err
		}
		claim.setPrior(op.dst, prior)
	}
	return nil
}

// isOwnFromBefore reports whether the file in user.d is this pack's from an
// earlier apply. Anywhere else a file that was there already, just so, is the
// user's as well, and stays when the pack goes.
func (c *packClaim) isOwnFromBefore(op packOp, now fileVersion) bool {
	i := slices.IndexFunc(c.rec.Files, func(f receipt.File) bool { return f.Path == op.dst })
	if link := c.rec.Files[i].TakenFrom; c.taken[op.dst] && link != nil && link.File.SHA256 == sha256Hex(now.data) {
		return false // the other pack needs it back
	}
	if left, ok := c.leftBy[op.dst]; ok && left.Wrote(sha256Hex(now.data)) {
		return true
	}
	return op.name == hyprUserDirOp && !c.taken[op.dst] && sha256Hex(now.data) == c.written[op.dst]
}

func (c *packClaim) noteEarlier(path, sum string) {
	i := slices.IndexFunc(c.rec.Files, func(f receipt.File) bool { return f.Path == path })
	c.rec.Files[i].Earlier = union(c.rec.Files[i].Earlier, []string{sum})
}

func (c *packClaim) setPrior(path string, prior receipt.Prior) {
	i := slices.IndexFunc(c.rec.Files, func(f receipt.File) bool { return f.Path == path })
	c.rec.Files[i].Prior = &prior
}

// earlierPackRun is the snapshot of one pack apply.
type earlierPackRun struct {
	dir string
	// profiles name the folder the pack was applied from.
	profiles []string
	// owner is ownerOf the snapshot.
	owner string
	files map[string]BackupEntry
	// lists are the package lists, which no pack owns.
	lists map[string]BackupEntry
	// same says the pack was, as far as a snapshot can tell, the one applied now.
	same bool
	// unhashed says the snapshot does not tell what the run wrote: it is from
	// before hashes were kept, or the run was killed.
	unhashed bool
	// closed says the pack was removed after this run, so what stands there now
	// is this run's only when the hashes say so.
	closed bool
}

// earlierPackRuns finds the pack applies recorded so far, newest first. A
// snapshot that cannot be read costs only a less exact prior.
func (s *Service) earlierPackRuns(claim *packClaim, label string) []earlierPackRun {
	ids, err := listSnapshots(s.backupsDir())
	if err != nil {
		return nil
	}
	var runs []earlierPackRun
	closed := false
	for _, id := range slices.Backward(ids) {
		if id >= claim.snapshotID {
			continue
		}
		dir := filepath.Join(s.backupsDir(), id)
		m, err := readManifest(dir)
		if err != nil {
			continue
		}
		if slices.Contains(m.Profiles, removeProfilePrefix+claim.rec.Name) {
			closed = true
			continue
		}
		if !slices.ContainsFunc(m.Profiles, func(p string) bool { return strings.HasPrefix(p, packProfilePrefix) }) {
			continue
		}
		s.nameOldOwners(&m)
		run := claim.compareRun(dir, m, label)
		run.closed = closed
		runs = append(runs, run)
	}
	return runs
}

// compareRun reads the pack apply of m and judges whether it was of this pack.
func (c *packClaim) compareRun(dir string, m SnapshotManifest, label string) earlierPackRun {
	run := earlierPackRun{owner: ownerOf(m), unhashed: !keepsHashes(m), dir: dir, profiles: m.Profiles, files: make(map[string]BackupEntry, len(m.Files)), lists: make(map[string]BackupEntry)}
	for _, entry := range m.Files {
		if entry.Pack != "" && !entry.Receipt {
			run.files[onPath(entry.TargetPath)] = entry
			run.unhashed = run.unhashed || (run.owner == "" && entry.lacksHash())
		}
		if entry.Pack == "" {
			run.lists[entry.TargetPath] = entry
		}
	}
	if run.owner != "" {
		run.same = run.owner == c.rec.Name
		return run
	}
	run.same = run.appliedAs(c.rec.Name) || slices.Contains(m.Profiles, packProfilePrefix+label) || c.sharesMostOf(run.files)
	return run
}

// lacksHash reports a file that was created without a note of what was written,
// which a run that keeps hashes never does. One of a KaikiDE that knows receipts
// has such entries for what it left alone.
func (e BackupEntry) lacksHash() bool { return !e.Existed && e.WrittenSHA256 == "" }

// keepsHashes reports whether the run noted what it wrote. One that knows of
// receipts always does, even when it changed nothing.
func keepsHashes(m SnapshotManifest) bool {
	return m.Recorded || slices.ContainsFunc(m.Files, func(e BackupEntry) bool {
		return e.Receipt || (e.Pack != "" && e.WrittenSHA256 != "")
	})
}

// ownerOf is the pack a run recorded its files for, "" for one from before
// receipts, where only the folder and the files give a hint.
func ownerOf(m SnapshotManifest) string {
	if !slices.ContainsFunc(m.Files, func(e BackupEntry) bool { return e.Receipt }) {
		return ""
	}
	i := slices.IndexFunc(m.Files, func(e BackupEntry) bool { return e.Pack != "" && !e.Receipt })
	if i < 0 {
		return ""
	}
	return m.Files[i].Pack
}

// appliedAs reports whether the run was of the pack called name.
func (r earlierPackRun) appliedAs(name string) bool {
	if r.owner != "" {
		return r.owner == name
	}
	return slices.ContainsFunc(r.profiles, func(p string) bool {
		folder, ok := strings.CutPrefix(p, packProfilePrefix)
		return ok && archiveOf(name, folder)
	})
}

// archiveFolder is what a download of a repository adds to its name.
var archiveFolder = regexp.MustCompile(`^-(main|master|v?\d[\w.]*)$`)

// archiveOf reports whether folder is the pack called name unpacked from such a
// download. rice-dark is not taken for rice: it may well be another pack.
func archiveOf(name, folder string) bool {
	suffix, ok := strings.CutPrefix(folder, name)
	return ok && (suffix == "" || archiveFolder.MatchString(suffix))
}

// sharesMostOf recognizes an earlier version of the pack by its files. An old
// snapshot names only the folder the pack was applied from, and the user may
// have renamed that. A file in user.d settles
// it, as packs name those after themselves; one other file in common, such as
// anim.json, is what any two packs may have.
func (c *packClaim) sharesMostOf(files map[string]BackupEntry) bool {
	shared := 0
	for path := range files {
		if c.written[path] == "" {
			continue
		}
		if filepath.Base(filepath.Dir(path)) == hyprUserDir {
			return true
		}
		shared++
	}
	return shared > 1 && shared*2 > len(files)
}

// wrote reports whether v is what the run of e left in the file.
func (e BackupEntry) wrote(v fileVersion) bool {
	return v.exists && e.WrittenSHA256 == sha256Hex(v.data)
}

// left reports whether v is what the run left in the file of e. What this pack
// left without a hash is taken for its own output: called the user's, it would
// bring the pack's old binds back on a removal. An edit made in between stays in
// the backup of the next run.
func (r earlierPackRun) left(e BackupEntry, v fileVersion) bool {
	return e.wrote(v) || (r.same && r.unhashed && !r.closed)
}

// reaches reports whether v can come from the run at all: it is what the run
// left, or KaikiDE's own rewrite of that. After a removal only the first counts.
func (r earlierPackRun) reaches(e BackupEntry, v fileVersion, ours bool) bool {
	return (ours && !r.closed) || r.left(e, v)
}

func (op packOp) inPackOnlyDir() bool {
	return op.name == hyprUserDirOp || op.module == PackModuleConfig
}

// beforePack looks past the pack's own output from before receipts existed.
// Taken for the user's file, it would come back when the pack is removed. The
// output of another pack is not looked past: it is what stood there.
func (s *Service) beforePack(guard *writeguard.Guard, runs []earlierPackRun, op packOp, now fileVersion) fileVersion {
	recorded := guard.Recorded(op.at())
	runs = slices.DeleteFunc(slices.Clone(runs), func(r earlierPackRun) bool { _, has := r.files[op.dst]; return !has })
	v := walkBack(runs, op.dst, now, recorded, nil)
	// Without a snapshot only the ledger is left. In user.d and in a config
	// directory it is packs that write through it, and a pack names its files
	// there after itself.
	if recorded && len(runs) == 0 && op.inPackOnlyDir() {
		return fileVersion{}
	}
	return v
}

// walkBack goes from v to what stood at path before the runs that led to it, up
// to the first of another pack. ours says that v is KaikiDE's output: with
// another hash than the newest run wrote it is that run's file, rewritten by a
// theme switch or from before hashes were kept. The runs of the packs in line
// count like the pack's own, but only below one of those: v as given was
// recorded by such a pack, which has looked past its runs already.
func walkBack(runs []earlierPackRun, path string, v fileVersion, ours bool, line []string) fileVersion {
	stepped := false
	for _, run := range runs {
		entry, ok := run.files[path]
		if !ok {
			continue
		}
		if stepped && slices.ContainsFunc(line, run.appliedAs) {
			run.same, run.closed = true, false
		}
		if !run.reaches(entry, v, ours) {
			continue
		}
		before, err := entry.before(run.dir)
		if err != nil || !run.same {
			return v
		}
		ours = ours && v.same(before)
		v, stepped = before, true
	}
	return v
}

// lookPastTaken does the same for a file taken over: what its owners had
// replaced may be this pack's own output from before receipts existed.
func (s *Service) lookPastTaken(claim *packClaim, runs []earlierPackRun, path string) error {
	i := slices.IndexFunc(claim.rec.Files, func(f receipt.File) bool { return f.Path == path })
	var line []string
	for link := claim.rec.Files[i].TakenFrom; link != nil; link = link.File.TakenFrom {
		had, err := s.priorVersion(link.Pack, link.File)
		if err != nil {
			return err
		}
		line = append(line, link.Pack)
		v := walkBack(runs, path, had, false, line)
		if v.same(had) {
			continue
		}
		link.File.Prior = nil
		if v.exists {
			prior, err := s.receipts().KeepPrior(link.Pack, v.data, v.mode)
			if err != nil {
				return err
			}
			link.File.Prior = &prior
		}
	}
	return nil
}
