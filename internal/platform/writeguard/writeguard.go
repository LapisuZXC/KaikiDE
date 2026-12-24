// Package writeguard writes files KaikiDE does not own outright without
// losing what the user wrote there. KaikiDE promises never to lose a config
// the user wrote (ADR-0008); theme targets rewrite files such as
// ~/.config/starship.toml on every switch, and config packs replace files such
// as ~/.config/hypr/user.lua. Before either replaces content KaikiDE did not
// write itself, the guard keeps that content next to the file as
// <file>.kaiki-backup. A ledger of what KaikiDE last wrote (path -> SHA-256)
// tells its own output from the user's, including a generated file the user
// edited afterwards.
package writeguard

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
)

// BackupSuffix names the copy of a user's file kept before it is replaced:
// starship.toml -> starship.toml.kaiki-backup.
const BackupSuffix = ".kaiki-backup"

// Guard writes through the ledger. Theme targets run in parallel, so every
// method locks.
type Guard struct {
	mu         sync.Mutex
	ledgerPath string
	ownDirs    []string
	ledger     map[string]string
	backups    []string

	// Writes that overlap share one hold of the ledger lock and one save of the
	// ledger, both done by the last of them: a theme switch writes some forty
	// files, and syncing them one after another took most of its time.
	writing int
	unlock  func()
	unsaved map[string]string
}

// New loads the ledger at ledgerPath ("" keeps it in memory only). Files under
// ownDirs are KaikiDE's own and are written directly.
func New(ledgerPath string, ownDirs []string) *Guard {
	g := &Guard{ledgerPath: ledgerPath, ledger: readLedger(ledgerPath)}
	for _, dir := range ownDirs {
		if dir != "" {
			g.ownDirs = append(g.ownDirs, filepath.Clean(dir)+string(filepath.Separator))
		}
	}
	return g
}

// Write puts data at path with perm, first keeping a copy of any content there
// that KaikiDE did not write. A file that holds data already is left alone.
// Calls may overlap when they are for different files.
func (g *Guard) Write(path string, data []byte, perm os.FileMode) error {
	if g.isOwnDir(path) {
		if existing, err := os.ReadFile(filepath.Clean(path)); err == nil && bytes.Equal(existing, data) {
			return nil
		}
		return writeFile(path, data, perm)
	}
	written, err := g.begin(path, data)
	if err == nil && !written {
		err = writeFile(path, data, perm)
	}
	return errors.Join(err, g.end(path, data, err == nil))
}

// begin makes the backup a write needs and reports whether path holds data
// already. Every begin needs its end, also after an error.
func (g *Guard) begin(path string, data []byte) (written bool, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.writing == 0 {
		g.unlock = g.lockLedger()
	}
	g.writing++
	existing, needed, err := g.needsBackupLocked(path, data)
	if err != nil {
		return false, err
	}
	if needed {
		backup, err := KeepBackup(path, existing)
		if err != nil {
			return false, err
		}
		g.backups = append(g.backups, backup)
	}
	return existing != nil && bytes.Equal(existing, data), nil
}

// end records a write that succeeded. The last of the overlapping writes saves
// the ledger and drops the lock.
func (g *Guard) end(path string, data []byte, ok bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if sum := sha256Hex(data); ok && g.ledger[path] != sum {
		g.ledger[path] = sum
		if g.unsaved == nil {
			g.unsaved = make(map[string]string)
		}
		g.unsaved[path] = sum
	}
	g.writing--
	if g.writing > 0 {
		return nil
	}
	defer g.unlock()
	return g.saveLocked()
}

// Plan returns the backup Write(path, data) would make, or "" when it would
// make none, so a dry run can show it.
func (g *Guard) Plan(path string, data []byte) string {
	if g.isOwnDir(path) {
		return ""
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, needed, err := g.needsBackupLocked(path, data); err != nil || !needed {
		return ""
	}
	return nextBackupName(path)
}

// maxMarkerFileBytes bounds what Owns reads from a file the ledger does not
// know: every file KaikiDE generates with a marker is far smaller, and the
// directory being checked is the user's, where a file can be any size.
const maxMarkerFileBytes = 1 << 20

// Owns reports whether the file at path is KaikiDE's own output and not the
// user's: what the ledger says KaikiDE last wrote there, a file with a
// generated marker, or anything in KaikiDE's own directories. A missing or
// unreadable file is not owned.
func (g *Guard) Owns(path string) bool {
	if g.isOwnDir(path) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, known := g.ledger[path]; !known {
		if info, err := os.Stat(path); err != nil || info.Size() > maxMarkerFileBytes {
			return false
		}
	}
	existing, err := os.ReadFile(filepath.Clean(path))
	return err == nil && g.ownedLocked(path, existing)
}

// TakeBackups returns the backups made so far, sorted, and forgets them. A
// nil Guard made none.
func (g *Guard) TakeBackups() []string {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	out := g.backups
	g.backups = nil
	slices.Sort(out)
	return out
}

func (g *Guard) needsBackupLocked(path string, data []byte) ([]byte, bool, error) {
	existing, err := os.ReadFile(filepath.Clean(path))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("read %s before writing: %w", path, err)
	}
	return existing, !bytes.Equal(existing, data) && !g.ownedLocked(path, existing), nil
}

func (g *Guard) isOwnDir(path string) bool {
	clean := filepath.Clean(path)
	for _, dir := range g.ownDirs {
		if strings.HasPrefix(clean, dir) {
			return true
		}
	}
	return false
}

func (g *Guard) ownedLocked(path string, existing []byte) bool {
	sum := sha256Hex(existing)
	if g.ledger[path] == sum {
		return true
	}
	// Another process may have written the file since this guard loaded the
	// ledger; its output is not the user's edit.
	if g.ledgerPath != "" {
		g.ledger = readLedger(g.ledgerPath)
		maps.Copy(g.ledger, g.unsaved)
	}
	if known, ok := g.ledger[path]; ok {
		return known == sum
	}
	return hasGeneratedMarker(existing)
}

// lockLedger keeps other processes out from the look at a file until the ledger
// names what was written there: in between, the file holds content no ledger
// knows, and another writer would back it up as the user's. The lock is on the
// directory, so no lock file is left in it. Where a directory cannot be locked
// (some network filesystems) writing goes on without it, because the worst that
// follows is a needless backup. The returned function drops the lock.
func (g *Guard) lockLedger() func() {
	unlocked := func() {}
	if g.ledgerPath == "" {
		return unlocked
	}
	dir := filepath.Dir(g.ledgerPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return unlocked
	}
	f, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return unlocked
	}
	for errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX), syscall.EINTR) {
		continue
	}
	return func() { _ = f.Close() }
}

// saveLocked merges the unsaved entries into the ledger as it is on disk now: the
// daemon (theme switches) and the CLI (packs) share the file, and saving only
// this guard's copy would drop what the other recorded since it was loaded.
func (g *Guard) saveLocked() error {
	unsaved := g.unsaved
	g.unsaved = nil
	if g.ledgerPath == "" || len(unsaved) == 0 {
		return nil
	}
	onDisk := readLedger(g.ledgerPath)
	maps.Copy(onDisk, unsaved)
	raw, err := json.MarshalIndent(onDisk, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal write ledger: %w", err)
	}
	return writeFile(g.ledgerPath, append(raw, '\n'), 0o600)
}

func readLedger(path string) map[string]string {
	ledger := make(map[string]string)
	if path == "" {
		return ledger
	}
	if raw, err := os.ReadFile(filepath.Clean(path)); err == nil {
		_ = json.Unmarshal(raw, &ledger) // a broken ledger only costs extra backups
	}
	return ledger
}

// hasGeneratedMarker looks for the headers KaikiDE's templates put on what they
// write. A file that carries one but has no ledger entry was written before the
// ledger existed, so it is KaikiDE's own output, not the user's.
func hasGeneratedMarker(content []byte) bool {
	return bytes.Contains(content, []byte("Auto-generated by kaiki")) || bytes.Contains(content, []byte("managed by KaikiDE"))
}

// KeepBackup copies content, which was found at path, to the next free backup
// name and returns that name: the first backup holds the user's original and is
// never overwritten.
func KeepBackup(path string, content []byte) (string, error) {
	backup := nextBackupName(path)
	if err := writeFile(backup, content, 0o600); err != nil {
		return "", fmt.Errorf("keep a backup of %s: %w", path, err)
	}
	return backup, nil
}

func nextBackupName(path string) string {
	backup := path + BackupSuffix
	for n := 1; exists(backup); n++ {
		backup = path + BackupSuffix + "." + strconv.Itoa(n)
	}
	return backup
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func writeFile(path string, data []byte, perm os.FileMode) error {
	if err := atomicfile.Write(path, data, perm); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
