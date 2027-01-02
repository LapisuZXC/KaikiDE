package deploy

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
)

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	return atomicfile.Write(path, data, perm)
}

func (s *Service) now() time.Time {
	if s.deps.Now != nil {
		return s.deps.Now()
	}
	return time.Now()
}

// maxSnapshotsPerTick bounds the suffixes tried for one timestamp.
const maxSnapshotsPerTick = 100

// reserveSnapshotDir claims a fresh snapshot directory named after now.
// Two applies in the same millisecond once shared one id, so the second
// overwrote the first one's backup: the directory is created exclusively,
// and a taken name gets a two-digit suffix, which still sorts after the
// bare name so the latest snapshot stays last.
func reserveSnapshotDir(backupsDir string, now time.Time) (string, error) {
	if err := os.MkdirAll(backupsDir, 0o700); err != nil {
		return "", fmt.Errorf("create backups dir: %w", err)
	}
	base := now.UTC().Format("20060102-150405.000")
	for n := range maxSnapshotsPerTick {
		id := base
		if n > 0 {
			id = fmt.Sprintf("%s-%02d", base, n)
		}
		err := os.Mkdir(filepath.Join(backupsDir, id), 0o700)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("create snapshot dir: %w", err)
		}
	}
	return "", fmt.Errorf("%w: %s", errSnapshotsExhausted, base)
}

var errSnapshotsExhausted = errors.New("too many snapshots in one millisecond")

// snapshotTarget is one file a run is about to write.
type snapshotTarget struct {
	path string
	// pack owns the file after the run, which writes the content sha256 there;
	// both are empty for a file no pack owns.
	pack   string
	sha256 string
	// receipt marks the pack's own record, and data is what to note for it
	// instead of what the file says.
	receipt bool
	data    []byte
	// kaikiWrote is BackupEntry.KaikiWrote.
	kaikiWrote bool
	// restored is BackupEntry.RestoredSHA256.
	restored string
	// untouched says the run leaves the file as it is and only names it.
	untouched bool
	// savedFrom is BackupEntry.SavedFrom.
	savedFrom string
}

func plainTargets(paths []string) []snapshotTarget {
	targets := make([]snapshotTarget, len(paths))
	for i, p := range paths {
		targets[i].path = p
	}
	return targets
}

func captureSnapshot(backupsDir string, now time.Time, homeDir string, profiles []string, targets []snapshotTarget) (string, error) {
	snapshotID, err := reserveSnapshotDir(backupsDir, now)
	if err != nil {
		return "", err
	}
	snapDir := filepath.Join(backupsDir, snapshotID)
	if err := fillSnapshot(snapDir, homeDir, profiles, targets); err != nil {
		_ = os.RemoveAll(snapDir) // half a snapshot is of no use, and the run stops here
		return "", err
	}
	return snapshotID, nil
}

func fillSnapshot(snapDir, homeDir string, profiles []string, targets []snapshotTarget) error {
	filesDir := filepath.Join(snapDir, "files")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return fmt.Errorf("create snapshot dir: %w", err)
	}
	manifest := SnapshotManifest{
		ID:        filepath.Base(snapDir),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Profiles:  profiles,
		HomeDir:   homeDir,
		Files:     make([]BackupEntry, 0, len(targets)),
	}
	targetPaths := make([]string, len(targets))
	for idx, target := range targets {
		targetPaths[idx] = target.path
		entry, err := backupTargetFile(filesDir, idx, target)
		if err != nil {
			return err
		}
		manifest.Files = append(manifest.Files, entry)
	}
	manifest.CreatedDirs = missingParentDirs(targetPaths)
	return writeManifest(snapDir, manifest)
}

// missingParentDirs lists the directories the run is about to create for its
// targets, deepest first. Rollback removes the files it created; without
// this it would leave their empty directories behind (an empty ~/.config/nvim
// after a pack is undone).
func missingParentDirs(targetPaths []string) []string {
	seen := make(map[string]bool)
	var dirs []string
	for _, target := range targetPaths {
		for dir := filepath.Dir(filepath.Clean(target)); !seen[dir]; dir = filepath.Dir(dir) {
			if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
				break
			}
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	sortDeepestFirst(dirs)
	return dirs
}

func sortDeepestFirst(dirs []string) {
	slices.SortFunc(dirs, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b))
	})
}

// removeCreatedDirs deletes the directories the run created that are empty
// again. One that now holds anything, or is no longer a real directory, stays.
func removeCreatedDirs(dirs []string) {
	for _, dir := range dirs {
		if info, err := os.Lstat(dir); err == nil && info.IsDir() {
			_ = os.Remove(dir) // fails on a non-empty directory, which is the point
		}
	}
}

func backupTargetFile(filesDir string, idx int, target snapshotTarget) (BackupEntry, error) {
	entry, err := readTargetFile(filesDir, idx, target)
	if err != nil && target.untouched {
		// Existed makes a KaikiDE that does not know Unread stop, not delete.
		return BackupEntry{TargetPath: filepath.Clean(target.path), Pack: target.pack, Existed: true, Unread: true}, nil
	}
	return entry, err
}

func readTargetFile(filesDir string, idx int, target snapshotTarget) (BackupEntry, error) {
	cleanTarget := filepath.Clean(target.path)
	entry := BackupEntry{TargetPath: cleanTarget, WrittenSHA256: target.sha256, Pack: target.pack, Receipt: target.receipt, KaikiWrote: target.kaikiWrote, RestoredSHA256: target.restored, SavedFrom: target.savedFrom}
	info, err := os.Stat(cleanTarget)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return entry, nil
		}
		return BackupEntry{}, fmt.Errorf("stat %s: %w", cleanTarget, err)
	}
	raw, err := os.ReadFile(cleanTarget)
	if err != nil {
		return BackupEntry{}, fmt.Errorf("read %s: %w", cleanTarget, err)
	}
	if target.data != nil {
		raw = target.data
	}
	rel := filepath.Join("files", fmt.Sprintf("%02d.bak", idx))
	bakPath := filepath.Join(filepath.Dir(filesDir), rel)
	if err := writeAtomic(bakPath, raw, 0o600); err != nil {
		return BackupEntry{}, fmt.Errorf("write backup %s: %w", bakPath, err)
	}
	entry.BackupRelPath, entry.Existed, entry.Mode = rel, true, uint32(info.Mode().Perm())
	// A file that already held what the run writes is not the run's output: it
	// may be the user's own, and rollback --all removes what a run wrote.
	if sha256Hex(raw) == target.sha256 {
		entry.WrittenSHA256 = ""
	}
	return entry, nil
}

func writeManifest(snapDir string, m SnapshotManifest) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal snapshot manifest: %w", err)
	}
	return writeAtomic(filepath.Join(snapDir, "manifest.json"), append(raw, '\n'), 0o600)
}

func readManifest(snapDir string) (SnapshotManifest, error) {
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(snapDir, "manifest.json")))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return SnapshotManifest{}, fmt.Errorf("%w: %s", ErrSnapshotNotFound, filepath.Base(snapDir))
		}
		return SnapshotManifest{}, fmt.Errorf("read snapshot manifest: %w", err)
	}
	var m SnapshotManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return SnapshotManifest{}, fmt.Errorf("parse snapshot manifest: %w", err)
	}
	return m, nil
}

func updateSnapshotOMBCloned(backupsDir, snapshotID string, cloned bool) error {
	snapDir := filepath.Join(backupsDir, snapshotID)
	m, err := readManifest(snapDir)
	if err != nil {
		return err
	}
	m.OMBCloned = cloned
	return writeManifest(snapDir, m)
}

func listSnapshots(backupsDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Clean(backupsDir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, statErr := os.Stat(filepath.Join(backupsDir, e.Name(), "manifest.json")); statErr == nil {
			ids = append(ids, e.Name())
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// restoreSnapshot puts back what the snapshot holds. Files that became the
// user's since the snapshot was taken are reported and left as they are.
func (s *Service) restoreSnapshot(ctx context.Context, snapshotID string, dryRun bool) (RollbackReport, error) {
	snapDir := filepath.Join(s.backupsDir(), snapshotID)
	m, err := readManifest(snapDir)
	if err != nil {
		return RollbackReport{}, err
	}
	s.nameOldOwners(&m)
	rep := RollbackReport{SnapshotID: m.ID, DryRun: dryRun}
	if err := s.refuseUnderLaterRun(m, &rep); err != nil {
		return RollbackReport{}, err
	}
	back, err := s.planSwitchBack(snapDir, m)
	if err != nil {
		return RollbackReport{}, err
	}
	if err := s.goBack(snapDir, m, back, &rep); err != nil {
		return rep, err
	}
	if m.OMBCloned {
		ombDir := filepath.Join(m.HomeDir, ".oh-my-bash")
		if err := s.undoOMB(ctx, ombDir, dryRun, &rep); err != nil {
			return rep, err
		}
	}
	if !dryRun {
		removeCreatedDirs(m.CreatedDirs)
		if err := os.RemoveAll(snapDir); err != nil {
			return rep, fmt.Errorf("cleanup snapshot %s: %w", snapshotID, err)
		}
	}
	return rep, nil
}

func (s *Service) goBack(snapDir string, m SnapshotManifest, back switchBack, rep *RollbackReport) error {
	// Hyprland files first: the snapshot names them where they stood before the
	// switch, and only there can an edit be told and spared.
	if err := s.moveBack(back, rep); err != nil {
		return err
	}
	receipts, err := s.restoreFiles(snapDir, m, rep)
	if err != nil {
		return err
	}
	if err := s.switchPluginsBack(back, rep); err != nil {
		return err
	}
	// The receipts go last: until then they still describe what is on disk, so
	// a rollback that fails halfway can be repeated.
	return s.restoreReceipts(receipts, rep)
}

// restoreFiles restores every file but the pack receipts, which it returns as
// the steps still to do.
func (s *Service) restoreFiles(snapDir string, m SnapshotManifest, rep *RollbackReport) ([]receiptStep, error) {
	r := fileRestorer{s: s, snapDir: snapDir, m: m, rep: rep, guard: s.packWriteGuard(), saved: s.savedPriors(), back: make(map[string]fileVersion)}
	var receipts []receiptStep
	var copies []BackupEntry
	for _, entry := range m.Files {
		switch {
		case entry.Receipt:
			before, err := entry.before(snapDir)
			if err != nil {
				return nil, err
			}
			receipts = append(receipts, receiptStep{pack: entry.Pack, path: entry.TargetPath, to: before})
		case entry.SavedFrom != "":
			copies = append(copies, entry)
		default:
			if err := r.restore(entry); err != nil {
				return nil, err
			}
		}
	}
	// Last, when it is certain which edits are back in their place.
	for _, entry := range copies {
		if err := r.dropCopy(entry); err != nil {
			return nil, err
		}
	}
	return receipts, nil
}

// fileRestorer undoes one run file by file.
type fileRestorer struct {
	s       *Service
	snapDir string
	m       SnapshotManifest
	rep     *RollbackReport
	guard   *writeguard.Guard
	saved   savedPriors
	// back is what the files hold that were put back, or would be.
	back map[string]fileVersion
}

func (r *fileRestorer) restore(entry BackupEntry) error {
	if entry.Unread {
		r.skip(entry, "it could not be read when this run left it alone")
		return nil
	}
	before, err := entry.before(r.snapDir)
	if err != nil {
		return err
	}
	if why := r.s.keepReason(r.guard, r.m, entry, before); why != "" {
		r.skip(entry, why+r.saved.hint(entry.TargetPath))
		return nil
	}
	if done, err := r.undoEditedRc(entry, before); done || err != nil {
		return err
	}
	if err := r.dropRenamed(entry, before); err != nil {
		return err
	}
	return r.putBack(entry, before)
}

// putBack restores the file of entry byte for byte.
func (r *fileRestorer) putBack(entry BackupEntry, before fileVersion) error {
	act, err := restoreEntry(r.snapDir, entry, r.rep.DryRun)
	r.rep.Actions = append(r.rep.Actions, act)
	if err == nil && entry.KaikiWrote && !r.rep.DryRun {
		// The next theme switch has to know the file for KaikiDE's again.
		err = r.guard.Record(entry.TargetPath, before.data)
	}
	if err != nil {
		return err
	}
	r.back[entry.TargetPath] = before
	if entry.Existed {
		r.rep.Restored++
	} else {
		r.rep.Removed++
	}
	return nil
}

// dropRenamed deletes the file of the run that somebody has switched on or off by
// hand since. Its version from before comes back, and nobody would find a second
// file there.
func (r *fileRestorer) dropRenamed(entry BackupEntry, before fileVersion) error {
	if r.rep.DryRun || !entry.canBeOff() {
		return nil
	}
	other := otherPlace(entry.TargetPath)
	if there, err := exists(entry.TargetPath); err != nil || there || r.m.names(other) {
		return nil //nolint:nilerr // restoring the file itself says what is wrong
	}
	now, err := readVersion(other)
	leftThere := []string{entry.WrittenSHA256, entry.RestoredSHA256}
	if err != nil || !now.exists || (!slices.Contains(leftThere, sha256Hex(now.data)) && !now.same(before)) {
		return nil //nolint:nilerr // neither what the run left there nor what comes back
	}
	return os.Remove(other)
}

// canBeOff reports a file of a pack that can stand switched off.
func (e BackupEntry) canBeOff() bool {
	return e.Pack != "" && isHyprUserFile(onPath(e.TargetPath))
}

func (r *fileRestorer) skip(entry BackupEntry, why string) {
	r.rep.Actions = append(r.rep.Actions, ActionResult{Name: "file", Status: "skipped", Path: entry.TargetPath, Detail: why})
	r.rep.Kept++
}

// dropCopy deletes the copy a removal made of an edited file, if the edit is
// back where it was. Otherwise the copy is the only one, and the snapshot with
// the other is about to go.
func (r *fileRestorer) dropCopy(entry BackupEntry) error {
	copied, err := readVersion(entry.TargetPath)
	if err == nil && !copied.exists {
		return nil // deleted by the user, or never made
	}
	at, back := r.back[entry.SavedFrom]
	if !r.rep.DryRun || !back {
		var readErr error
		at, readErr = readVersion(entry.SavedFrom)
		back = readErr == nil
	}
	if err != nil || !back || !at.same(copied) {
		r.skip(entry, "your edited version, which is not back at "+entry.SavedFrom)
		return nil
	}
	return r.restore(entry)
}

var errUnread = errors.New("the file could not be read when the snapshot was taken")

// before is the file as it was when the snapshot was taken.
func (e BackupEntry) before(snapDir string) (fileVersion, error) {
	if e.Unread {
		return fileVersion{}, fmt.Errorf("%w: %s", errUnread, e.TargetPath)
	}
	if !e.Existed {
		return fileVersion{}, nil
	}
	data, err := os.ReadFile(filepath.Clean(filepath.Join(snapDir, e.BackupRelPath)))
	return fileVersion{exists: true, data: data, mode: os.FileMode(e.Mode), kaikiWrote: e.KaikiWrote}, err
}

func restoreEntry(snapDir string, entry BackupEntry, dryRun bool) (ActionResult, error) {
	if dryRun {
		status := "would-remove"
		if entry.Existed {
			status = "would-restore"
		}
		return ActionResult{Name: "file", Status: status, Path: entry.TargetPath}, nil
	}
	if !entry.Existed {
		if err := os.Remove(entry.TargetPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ActionResult{Name: "file", Status: "failed", Path: entry.TargetPath, Error: err.Error()}, err
		}
		return ActionResult{Name: "file", Status: "removed", Path: entry.TargetPath}, nil
	}
	bakData, err := os.ReadFile(filepath.Clean(filepath.Join(snapDir, entry.BackupRelPath)))
	if err != nil {
		return ActionResult{Name: "file", Status: "failed", Path: entry.TargetPath, Error: err.Error()}, err
	}
	mode := os.FileMode(entry.Mode)
	if mode == 0 {
		mode = 0o644
	}
	if err := writeAtomic(entry.TargetPath, bakData, mode); err != nil {
		return ActionResult{Name: "file", Status: "failed", Path: entry.TargetPath, Error: err.Error()}, err
	}
	return ActionResult{Name: "file", Status: "restored", Path: entry.TargetPath}, nil
}

func removeOMBIfCloned(ombDir string, dryRun bool) (ActionResult, error) {
	if dryRun {
		return ActionResult{Name: "oh-my-bash", Status: "would-remove", Path: ombDir}, nil
	}
	if err := os.RemoveAll(ombDir); err != nil {
		return ActionResult{Name: "oh-my-bash", Status: "failed", Path: ombDir, Error: err.Error()}, err
	}
	return ActionResult{Name: "oh-my-bash", Status: "removed", Path: ombDir}, nil
}
