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
	if len(claim.fresh) == 0 {
		return nil
	}
	runs := s.earlierPackRuns(claim, label)
	guard := s.packWriteGuard()
	for _, op := range claim.fresh {
		now, err := readVersion(op.dst)
		if err != nil {
			return err
		}
		if !claim.taken[op.dst] {
			now = s.beforePack(guard, runs, op, now)
		}
		if !now.exists || sha256Hex(now.data) == claim.written[op.dst] {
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

func (c *packClaim) setPrior(path string, prior receipt.Prior) {
	i := slices.IndexFunc(c.rec.Files, func(f receipt.File) bool { return f.Path == path })
	c.rec.Files[i].Prior = &prior
}

// earlierPackRun is the snapshot of one pack apply.
type earlierPackRun struct {
	dir   string
	files map[string]BackupEntry
	// same says the pack was, as far as a snapshot can tell, the one applied now.
	same bool
	// unhashed says the snapshot does not tell what the run wrote: it is from
	// before hashes were kept, or the run was killed.
	unhashed bool
}

// earlierPackRuns finds the pack applies recorded so far, newest first. A
// snapshot that cannot be read costs only a less exact prior.
func (s *Service) earlierPackRuns(claim *packClaim, label string) []earlierPackRun {
	ids, err := listSnapshots(s.backupsDir())
	if err != nil {
		return nil
	}
	var runs []earlierPackRun
	for _, id := range slices.Backward(ids) {
		if id >= claim.snapshotID {
			continue
		}
		dir := filepath.Join(s.backupsDir(), id)
		m, err := readManifest(dir)
		if err != nil {
			continue
		}
		s.nameOldOwners(&m)
		runs = append(runs, claim.compareRun(dir, m, label))
	}
	return runs
}

// compareRun reads the pack apply of m and judges whether it was of this pack.
func (c *packClaim) compareRun(dir string, m SnapshotManifest, label string) earlierPackRun {
	run := earlierPackRun{dir: dir, files: make(map[string]BackupEntry, len(m.Files))}
	for _, entry := range m.Files {
		if entry.Pack != "" && !entry.Receipt {
			run.files[entry.TargetPath] = entry
			// A run that keeps hashes always has one for a file it created.
			run.unhashed = run.unhashed || (!entry.Existed && entry.WrittenSHA256 == "")
		}
	}
	run.same = slices.ContainsFunc(m.Profiles, func(p string) bool {
		folder, ok := strings.CutPrefix(p, packProfilePrefix)
		return ok && (folder == label || archiveOf(c.rec.Name, folder))
	}) || c.sharesMostOf(run.files)
	return run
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
		if filepath.Base(filepath.Dir(path)) == "user.d" {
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
	return e.wrote(v) || (r.same && r.unhashed)
}

func (op packOp) inPackOnlyDir() bool {
	return op.name == hyprUserDirOp || op.module == PackModuleConfig
}

// beforePack looks past the pack's own output from before receipts existed.
// Taken for the user's file, it would come back when the pack is removed. The
// output of another pack is not looked past: it is what stood there.
func (s *Service) beforePack(guard *writeguard.Guard, runs []earlierPackRun, op packOp, now fileVersion) fileVersion {
	v, recorded := now, guard.Recorded(op.dst)
	// KaikiDE's output with another hash than the newest run wrote is that
	// run's file, rewritten by a theme switch or from before hashes were kept.
	ours := recorded
	runs = slices.DeleteFunc(slices.Clone(runs), func(r earlierPackRun) bool { _, has := r.files[op.dst]; return !has })
	for _, run := range runs {
		entry := run.files[op.dst]
		if !ours && !run.left(entry, v) {
			continue
		}
		before, err := entry.before(run.dir)
		if err != nil || !run.same {
			return v
		}
		ours = ours && v.same(before)
		v = before
	}
	// Without a snapshot only the ledger is left. In user.d and in a config
	// directory it is packs that write through it, and a pack names its files
	// there after itself.
	if recorded && len(runs) == 0 && op.inPackOnlyDir() {
		return fileVersion{}
	}
	return v
}
