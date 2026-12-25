package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	// defaultLockWait is long enough for a pack and short enough that nobody
	// takes the command for hanging.
	defaultLockWait = 30 * time.Second
	// defaultFontCacheWait is more than fc-cache needs for thousands of fonts.
	defaultFontCacheWait = 30 * time.Second
	lockPoll             = 50 * time.Millisecond
)

// lockRuns keeps other kaiki commands from planning or changing anything until
// the returned function is called: each of them plans from the receipts and
// snapshots it reads, and one that changed in between would be written over.
//
// The lock is on the directory of the snapshots, so no lock file is left, and not
// the one writeguard takes for a single file, which is taken while this is held.
// Where a directory cannot be locked, as on some network filesystems, the run
// goes on without.
func (s *Service) lockRuns(ctx context.Context) (func(), error) {
	dir := filepath.Dir(s.backupsDir())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create the directory of the snapshots: %w", err)
	}
	f, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	unlock := func() { _ = f.Close() }
	wait := s.lockWait
	for deadline := time.Now().Add(wait); ; {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return unlock, nil
		}
		if time.Now().After(deadline) {
			unlock()
			return nil, fmt.Errorf("%w; waited %s for it, nothing was changed; try again when it is done", ErrBusy, wait)
		}
		select {
		case <-ctx.Done():
			unlock()
			return nil, ctx.Err()
		case <-time.After(lockPoll):
		}
	}
}

// Hold takes a lock of the caller's for as long as a run plans and changes files.
// That is after the wait for other kaiki commands and ends before fc-cache runs,
// so whoever needs the same lock is not held up by either. An error from it stops
// the run before it has done anything.
type Hold func() (release func(), err error)

// runLocked does what the commands that change something have in common. A dry
// run only reads, so it takes no lock and needs no write access. `hold`, when it
// is not nil, is called once nothing is left to wait for.
func runLocked[T any](ctx context.Context, s *Service, dryRun bool, shown *T, hold Hold, run func(dryRun bool) (T, error)) (T, error) {
	if dryRun {
		return run(true)
	}
	var none T
	unlock, err := s.lockRuns(ctx)
	if err != nil {
		return none, err
	}
	defer unlock()
	if hold != nil {
		release, err := hold()
		if err != nil {
			return none, err
		}
		defer release()
	}
	if err := checkShown(shown, func() (T, error) { return run(true) }); err != nil {
		return none, err
	}
	return run(false)
}

// checkShown refuses a run whose plan is no longer the one the user agreed to.
// Nobody is kept waiting while they read it, so anything may have changed.
func checkShown[T any](shown *T, plan func() (T, error)) error {
	if shown == nil {
		return nil
	}
	now, err := plan()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPlanChanged, err)
	}
	was, wasErr := json.Marshal(shown)
	is, isErr := json.Marshal(now)
	if err := errors.Join(wasErr, isErr); err != nil {
		return err
	}
	if string(was) != string(is) {
		return ErrPlanChanged
	}
	return nil
}
