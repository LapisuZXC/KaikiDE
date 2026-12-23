package deploy

import (
	"cmp"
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

	"github.com/google/renameio/v2"
)

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	clean := filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(clean), 0o700); err != nil {
		return fmt.Errorf("create dir for %s: %w", clean, err)
	}
	return renameio.WriteFile(clean, data, perm)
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

func captureSnapshot(backupsDir string, now time.Time, homeDir string, profiles, targetPaths []string) (string, error) {
	snapshotID, err := reserveSnapshotDir(backupsDir, now)
	if err != nil {
		return "", err
	}
	snapDir := filepath.Join(backupsDir, snapshotID)
	filesDir := filepath.Join(snapDir, "files")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return "", fmt.Errorf("create snapshot dir: %w", err)
	}
	manifest := SnapshotManifest{
		ID:        snapshotID,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Profiles:  profiles,
		HomeDir:   homeDir,
		Files:     make([]BackupEntry, 0, len(targetPaths)),
	}
	for idx, p := range targetPaths {
		entry, err := backupTargetFile(filesDir, idx, p)
		if err != nil {
			return "", err
		}
		manifest.Files = append(manifest.Files, entry)
	}
	manifest.CreatedDirs = missingParentDirs(targetPaths)
	return snapshotID, writeManifest(snapDir, manifest)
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
	slices.SortFunc(dirs, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b))
	})
	return dirs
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

func backupTargetFile(filesDir string, idx int, targetPath string) (BackupEntry, error) {
	cleanTarget := filepath.Clean(targetPath)
	info, err := os.Stat(cleanTarget)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return BackupEntry{TargetPath: cleanTarget, Existed: false}, nil
		}
		return BackupEntry{}, fmt.Errorf("stat %s: %w", cleanTarget, err)
	}
	raw, err := os.ReadFile(cleanTarget)
	if err != nil {
		return BackupEntry{}, fmt.Errorf("read %s: %w", cleanTarget, err)
	}
	rel := filepath.Join("files", fmt.Sprintf("%02d.bak", idx))
	bakPath := filepath.Join(filepath.Dir(filesDir), rel)
	if err := writeAtomic(bakPath, raw, 0o600); err != nil {
		return BackupEntry{}, fmt.Errorf("write backup %s: %w", bakPath, err)
	}
	return BackupEntry{
		TargetPath:    cleanTarget,
		BackupRelPath: rel,
		Existed:       true,
		Mode:          uint32(info.Mode().Perm()),
	}, nil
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

// restoreSnapshot puts back what the snapshot holds. keep names the targets
// that became the user's since the snapshot was taken: they are reported and
// left as they are.
func restoreSnapshot(backupsDir, snapshotID string, dryRun bool, keep func(path string) bool) (RollbackReport, error) {
	snapDir := filepath.Join(backupsDir, snapshotID)
	m, err := readManifest(snapDir)
	if err != nil {
		return RollbackReport{}, err
	}
	rep := RollbackReport{SnapshotID: m.ID, DryRun: dryRun}
	for _, entry := range m.Files {
		if keep(entry.TargetPath) {
			rep.Actions = append(rep.Actions, ActionResult{
				Name: "file", Status: "skipped", Path: entry.TargetPath, Detail: "user-managed file preserved",
			})
			continue
		}
		act, rErr := restoreEntry(snapDir, entry, dryRun)
		rep.Actions = append(rep.Actions, act)
		if rErr != nil {
			return rep, rErr
		}
		if entry.Existed {
			rep.Restored++
		} else {
			rep.Removed++
		}
	}
	if m.OMBCloned {
		ombDir := filepath.Join(m.HomeDir, ".oh-my-bash")
		act, rmErr := removeOMBIfCloned(ombDir, dryRun)
		rep.Actions = append(rep.Actions, act)
		if rmErr != nil {
			return rep, rmErr
		}
		rep.OMBRemoved = !dryRun
	}
	if !dryRun {
		removeCreatedDirs(m.CreatedDirs)
		if err := os.RemoveAll(snapDir); err != nil {
			return rep, fmt.Errorf("cleanup snapshot %s: %w", snapshotID, err)
		}
	}
	return rep, nil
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
