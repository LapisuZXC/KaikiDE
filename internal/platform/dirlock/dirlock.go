// Package dirlock is the lock every writer of a settings file takes for its
// read-change-write: kaikid for the shell, and the commands that write a file
// themselves when it does not run. Each writes the whole file, so without the
// lock the slower of two writers puts back the file it read and the other's
// change is lost.
package dirlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Lock waits for the directory of path, creating it if needed, and holds it
// until the returned function is called. The lock is on the directory, so no
// lock file is left beside the settings; the files of one directory share it.
// An editor does not take it.
//
// It does not nest: a second Lock in the same directory waits for the first,
// in one process too. An empty path stands for settings kept in memory, which
// no other process sees, and locks nothing.
func Lock(path string) (unlock func(), err error) {
	if path == "" {
		return func() {}, nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create settings dir: %w", err)
	}
	f, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", dir, err)
	}
	// Closing the directory drops the lock.
	return func() { _ = f.Close() }, nil
}
