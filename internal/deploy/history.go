package deploy

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// fileVersion is what a file held at one moment; the zero value is "no file".
type fileVersion struct {
	exists bool
	data   []byte
	mode   os.FileMode
	// In a version from a snapshot: KaikiDE wrote it; the run left it as it
	// was; the run was a pack's, which knows that for certain.
	kaikiWrote bool
	unchanged  bool
	packRun    bool
	// oldest says no recorded run is older than this version.
	oldest bool
}

func (v fileVersion) same(other fileVersion) bool {
	return v.exists == other.exists && bytes.Equal(v.data, other.data)
}

func readVersion(path string) (fileVersion, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileVersion{}, nil
	}
	if err != nil {
		return fileVersion{}, err
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fileVersion{}, err
	}
	return fileVersion{exists: true, data: raw, mode: info.Mode().Perm()}, nil
}

// runHistory is every recorded run read together.
type runHistory struct {
	ids []string // oldest first
	// earlier holds, per file, what it was before each run that wrote it, the
	// newest run first; the last one is the file as KaikiDE first met it.
	earlier map[string][]fileVersion
	// written holds the hashes of what the runs left in each file.
	written map[string][]string
	// lists holds the hashes of the package lists a pack removal left.
	lists       map[string][]string
	createdDirs []string
	// receipts holds each pack receipt as it was before the first recorded run.
	receipts  map[string]receiptStep
	clonedOMB string // the oh-my-bash directory a run cloned, or ""
}

func loadHistory(backupsDir string) (runHistory, error) {
	h := runHistory{earlier: make(map[string][]fileVersion), written: make(map[string][]string), lists: make(map[string][]string), receipts: make(map[string]receiptStep)}
	ids, err := listSnapshots(backupsDir)
	if err != nil {
		return h, err
	}
	h.ids = ids
	for _, id := range slices.Backward(ids) {
		if err := h.add(filepath.Join(backupsDir, id)); err != nil {
			return h, fmt.Errorf("snapshot %s: %w", id, err)
		}
	}
	for _, versions := range h.earlier {
		versions[len(versions)-1].oldest = true
	}
	slices.SortFunc(h.createdDirs, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b))
	})
	return h, nil
}

func (h *runHistory) add(snapDir string) error {
	m, err := readManifest(snapDir)
	if err != nil {
		return err
	}
	for _, entry := range m.Files {
		if entry.Unread {
			continue // the run left it alone
		}
		before, err := entry.before(snapDir)
		if err != nil {
			return err
		}
		if entry.Receipt {
			h.receipts[entry.TargetPath] = receiptStep{pack: entry.Pack, path: entry.TargetPath, to: before}
			continue
		}
		before.unchanged, before.packRun = m.leftAsItWas(entry), entry.Pack != ""
		h.earlier[entry.TargetPath] = append(h.earlier[entry.TargetPath], before)
		if entry.WrittenSHA256 != "" {
			h.written[entry.TargetPath] = append(h.written[entry.TargetPath], entry.WrittenSHA256)
		}
		if entry.Pack == "" && entry.RestoredSHA256 != "" {
			h.lists[entry.TargetPath] = append(h.lists[entry.TargetPath], entry.RestoredSHA256)
		}
	}
	h.createdDirs = append(h.createdDirs, m.CreatedDirs...)
	if m.OMBCloned {
		h.clonedOMB = filepath.Join(m.HomeDir, ".oh-my-bash")
	}
	return nil
}

// RecordWritten notes in the snapshot what its run left in each file, so a later
// rollback can tell KaikiDE's output from a file the user changed since. Every run
// ends with it, also one that failed halfway.
func (s *Service) RecordWritten(snapshotID string) error {
	if snapshotID == "" {
		return nil
	}
	snapDir := filepath.Join(s.backupsDir(), snapshotID)
	m, err := readManifest(snapDir)
	if err != nil {
		return err
	}
	m.Recorded = true
	for i, entry := range m.Files {
		if entry.Pack != "" || entry.RestoredSHA256 != "" {
			continue // recorded before the run, which knew what it would write
		}
		sum, err := entry.outputNow(snapDir)
		if err != nil {
			m.Recorded = false // nobody can tell what the run did to this one
			continue
		}
		m.Files[i].WrittenSHA256 = sum
	}
	return writeManifest(snapDir, m)
}

// outputNow is the hash of what the run has just left in the file, "" when
// there is no file or the run did not change it.
func (e BackupEntry) outputNow(snapDir string) (string, error) {
	now, err := readVersion(e.TargetPath)
	if err != nil || !now.exists {
		return "", err
	}
	before, err := e.before(snapDir)
	if err != nil || (before.exists && bytes.Equal(before.data, now.data)) {
		return "", err
	}
	return sha256Hex(now.data), nil
}

// leftAsItWas reports whether the run did not change the file of entry. A run
// that was killed before it noted its output says nothing about its files; one
// that noted any has gone through all of them, as KaikiDE 0.4 did without
// setting Recorded.
func (m SnapshotManifest) leftAsItWas(entry BackupEntry) bool {
	if entry.WrittenSHA256 != "" || (entry.Pack == "" && entry.RestoredSHA256 != "") {
		return false
	}
	return entry.Pack != "" || m.Recorded || slices.ContainsFunc(m.Files, func(e BackupEntry) bool {
		return e.Pack == "" && e.WrittenSHA256 != ""
	})
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
