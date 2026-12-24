package deploy

import (
	"path/filepath"
	"slices"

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
	runs := s.earlierPackRuns(label)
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

// earlierPackRun is the snapshot of an apply of the same pack.
type earlierPackRun struct {
	dir   string
	files map[string]BackupEntry
}

// earlierPackRuns finds the applies of the pack that predate receipts, newest
// first. A snapshot that cannot be read costs only a less exact prior.
func (s *Service) earlierPackRuns(label string) []earlierPackRun {
	ids, err := listSnapshots(s.backupsDir())
	if err != nil {
		return nil
	}
	var runs []earlierPackRun
	for _, id := range slices.Backward(ids) {
		dir := filepath.Join(s.backupsDir(), id)
		m, err := readManifest(dir)
		if err != nil || !slices.Contains(m.Profiles, packProfilePrefix+label) {
			continue
		}
		run := earlierPackRun{dir: dir, files: make(map[string]BackupEntry, len(m.Files))}
		for _, entry := range m.Files {
			run.files[entry.TargetPath] = entry
		}
		runs = append(runs, run)
	}
	return runs
}

// beforePack looks past the pack's own output from before receipts existed.
// Taken for the user's file, it would come back when the pack is removed.
func (s *Service) beforePack(guard *writeguard.Guard, runs []earlierPackRun, op packOp, now fileVersion) fileVersion {
	v := now
	for _, run := range runs {
		entry, ok := run.files[op.dst]
		if !ok || !v.exists || entry.WrittenSHA256 != sha256Hex(v.data) {
			continue
		}
		before, err := entry.before(run.dir)
		if err != nil {
			return v
		}
		v = before
	}
	// Snapshots older than written_sha256 cannot tell. In user.d and in a
	// config directory only packs write through the ledger, so there it can.
	packOnly := op.name == hyprUserDirOp || op.module == PackModuleConfig
	if v.same(now) && packOnly && s.ledgerOwns(guard, op.dst) {
		return fileVersion{}
	}
	return v
}
