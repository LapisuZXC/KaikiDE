// Package watch wraps fsnotify directory watching with trailing-edge debounce and atomic-rename support.
package watch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const defaultDebounce = 250 * time.Millisecond

// ErrInvalidDirs reports an empty or invalid watch directory list.
var ErrInvalidDirs = errors.New("invalid watch directories")

// ErrDirGone reports that a watched directory was removed or renamed.
var ErrDirGone = errors.New("watched directory is gone")

// Watcher monitors file changes under configured directories with trailing-edge debounce.
type Watcher struct {
	fs        *fsnotify.Watcher
	dirs      []string
	debounce  time.Duration
	ready     chan struct{}
	readyOnce sync.Once
	closeOnce sync.Once
	closeErr  error
}

type debounceEntry struct {
	timer *time.Timer
	seq   uint64
}

type flushEvent struct {
	path string
	seq  uint64
}

// New creates a Watcher for existing directories (directory watches survive atomic renames).
func New(dirs []string, debounce time.Duration) (*Watcher, error) {
	if len(dirs) == 0 {
		return nil, fmt.Errorf("%w: at least one directory is required", ErrInvalidDirs)
	}
	if debounce < 0 {
		return nil, fmt.Errorf("%w: debounce must be non-negative", ErrInvalidDirs)
	}
	if debounce == 0 {
		debounce = defaultDebounce
	}
	fsWatcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("create fsnotify watcher: %w", err)
	}
	watched := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		clean := filepath.Clean(dir)
		watched = append(watched, clean)
		info, statErr := os.Stat(clean)
		if statErr != nil || !info.IsDir() {
			_ = fsWatcher.Close()
			return nil, fmt.Errorf("%w: %q is not an existing directory", ErrInvalidDirs, dir)
		}
		if addErr := fsWatcher.Add(clean); addErr != nil {
			_ = fsWatcher.Close()
			return nil, fmt.Errorf("watch dir %s: %w", clean, addErr)
		}
	}
	return &Watcher{
		fs:       fsWatcher,
		dirs:     watched,
		debounce: debounce,
		ready:    make(chan struct{}),
	}, nil
}

// Close releases the underlying fsnotify descriptor (safe repeatedly or before Run).
func (w *Watcher) Close() error {
	w.closeOnce.Do(func() {
		w.closeErr = w.fs.Close()
	})
	return w.closeErr
}

// Ready returns a channel closed once Run enters its event loop.
func (w *Watcher) Ready() <-chan struct{} {
	return w.ready
}

// Run executes the event loop until ctx cancels and invokes onChange sequentially.
// It returns ErrDirGone when a watched directory is removed or renamed: the
// kernel's watch goes with it, so whatever takes its place needs a new Watcher.
func (w *Watcher) Run(ctx context.Context, onChange func(path string)) error {
	defer func() { _ = w.Close() }()

	doneCh := make(chan struct{})
	defer close(doneCh)

	flushCh := make(chan flushEvent, 64)
	timers := make(map[string]debounceEntry)
	defer stopAllTimers(timers)

	var nextSeq uint64
	w.readyOnce.Do(func() { close(w.ready) })

	for {
		done, err := w.step(ctx, doneCh, flushCh, timers, &nextSeq, onChange)
		if done || err != nil {
			return err
		}
	}
}

func (w *Watcher) step(
	ctx context.Context,
	doneCh <-chan struct{},
	flushCh chan flushEvent,
	timers map[string]debounceEntry,
	nextSeq *uint64,
	onChange func(string),
) (bool, error) {
	select {
	case <-ctx.Done():
		return true, nil
	case fe := <-flushCh:
		handleFlush(timers, fe, onChange)
	case ev, ok := <-w.fs.Events:
		if !ok {
			return true, nil
		}
		if w.lostDir(ev) {
			return true, fmt.Errorf("%w: %s", ErrDirGone, ev.Name)
		}
		if isRelevantOp(ev.Op) && ev.Name != "" {
			*nextSeq++
			scheduleDebounce(doneCh, timers, flushCh, ev.Name, *nextSeq, w.debounce)
		}
	case err, ok := <-w.fs.Errors:
		if !ok {
			return true, nil
		}
		return true, fmt.Errorf("fsnotify error: %w", err)
	}
	return false, nil
}

// lostDir reports that a watched directory itself went away.
func (w *Watcher) lostDir(ev fsnotify.Event) bool {
	return ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 && slices.Contains(w.dirs, filepath.Clean(ev.Name))
}

func handleFlush(timers map[string]debounceEntry, fe flushEvent, onChange func(string)) {
	entry, ok := timers[fe.path]
	if !ok || entry.seq != fe.seq {
		return
	}
	delete(timers, fe.path)
	if onChange != nil {
		onChange(fe.path)
	}
}

func isRelevantOp(op fsnotify.Op) bool {
	return op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename|fsnotify.Remove) != 0
}

func scheduleDebounce(
	doneCh <-chan struct{},
	timers map[string]debounceEntry,
	flushCh chan<- flushEvent,
	path string,
	seq uint64,
	d time.Duration,
) {
	if prev, ok := timers[path]; ok {
		prev.timer.Stop()
	}
	timers[path] = debounceEntry{
		seq: seq,
		timer: time.AfterFunc(d, func() {
			select {
			case flushCh <- flushEvent{path: path, seq: seq}:
			case <-doneCh:
			}
		}),
	}
}

func stopAllTimers(timers map[string]debounceEntry) {
	for _, e := range timers {
		e.timer.Stop()
	}
}
