package plugin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// lock holds the config directory while plugins.json is read and what follows
// from it is written, as the other settings files do: kaikid's watcher, a
// request and a command may do it at once, and the one that read first must
// not write last. Closing the directory drops the lock, and no lock file is
// left behind. It does not nest.
func (s Store) lock() (func(), error) {
	dir := filepath.Dir(s.Settings)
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
	return func() { _ = f.Close() }, nil
}
