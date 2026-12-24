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
// that KaikiDE did not write.
func (g *Guard) Write(path string, data []byte, perm os.FileMode) error {
	if g.isOwnDir(path) {
		return writeFile(path, data, perm)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	defer g.lockLedger()()

	existing, needed, err := g.needsBackupLocked(path, data)
	if err != nil {
		return err
	}
	if needed {
		backup, err := KeepBackup(path, existing)
		if err != nil {
			return err
		}
		g.backups = append(g.backups, backup)
	}
	if err := writeFile(path, data, perm); err != nil {
		return err
	}
	return g.recordLocked(path, data)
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

// Recorded reports whether the file at path holds exactly what the ledger says
// KaikiDE last wrote there. Unlike Owns it takes no directory and no marker for
// an answer, so an edit is seen in KaikiDE's own directories too.
func (g *Guard) Recorded(path string) bool {
	existing, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.recordedLocked(path, sha256Hex(existing))
}

// Record notes data as what KaikiDE wrote at path. Write does it itself, except
// in KaikiDE's own directories.
func (g *Guard) Record(path string, data []byte) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	defer g.lockLedger()()
	return g.recordLocked(path, data)
}

// Carry runs rewrite, which changes the file at path without the user asking
// for that change (a theme switch brings anim.json in line). If KaikiDE wrote
// what was there, or nothing was, the result is recorded as its own. An edit of
// the user's stays unrecorded, however often the file is rewritten around it.
//
// No lock is held while rewrite runs: it may take locks of its own. A nil Guard
// only runs it.
func (g *Guard) Carry(path string, rewrite func() error) error {
	if g == nil {
		return rewrite()
	}
	_, statErr := os.Lstat(path)
	ours := errors.Is(statErr, os.ErrNotExist) || g.Recorded(path)
	err := rewrite()
	if !ours {
		return err
	}
	// Also after a failure: the file may have been written before it.
	data, readErr := os.ReadFile(filepath.Clean(path))
	if readErr != nil || g.Recorded(path) {
		return err
	}
	return errors.Join(err, g.Record(path, data))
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
	if g.recordedLocked(path, sha256Hex(existing)) {
		return true
	}
	_, known := g.ledger[path]
	return !known && hasGeneratedMarker(existing)
}

func (g *Guard) recordedLocked(path, sum string) bool {
	if g.ledger[path] == sum {
		return true
	}
	// Another process may have written the file since this guard loaded the
	// ledger; its output is not the user's edit.
	if g.ledgerPath != "" {
		g.ledger = readLedger(g.ledgerPath)
	}
	return g.ledger[path] == sum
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

// recordLocked merges the entry into the ledger as it is on disk now: the
// daemon (theme switches) and the CLI (packs) share the file, and saving only
// this guard's copy would drop what the other recorded since it was loaded.
func (g *Guard) recordLocked(path string, data []byte) error {
	g.ledger[path] = sha256Hex(data)
	if g.ledgerPath == "" {
		return nil
	}
	onDisk := readLedger(g.ledgerPath)
	onDisk[path] = g.ledger[path]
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
