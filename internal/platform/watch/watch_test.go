package watch_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/watch"
)

func TestWatcherCoalescesBurstAndCatchesAtomicRename(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	w, err := watch.New([]string{dir}, 60*time.Millisecond)
	if err != nil {
		t.Fatalf("watch.New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events := make(chan string, 32)
	runErrCh := make(chan error, 1)
	go func() {
		runErrCh <- w.Run(ctx, func(path string) {
			events <- path
		})
	}()
	<-w.Ready()

	// A burst of atomic-rename writes (Obsidian/fsatomic style) must coalesce into 1 target event.
	target := filepath.Join(dir, "2026-12-11.md")
	for i := range 5 {
		tmp := filepath.Join(dir, ".tmp-note")
		if err := os.WriteFile(tmp, []byte{byte('a' + i)}, 0o600); err != nil {
			t.Fatalf("write tmp: %v", err)
		}
		if err := os.Rename(tmp, target); err != nil {
			t.Fatalf("rename tmp: %v", err)
		}
	}

	// Wait for target event, then write a sentinel file and verify target arrived once.
	sentinel := filepath.Join(dir, "sentinel.md")
	targetCount := waitForCoalescedEvents(t, events, target, sentinel)
	if targetCount != 1 {
		t.Errorf("target event count = %d, want 1 (debounced burst)", targetCount)
	}

	cancel()
	if err := <-runErrCh; err != nil {
		t.Errorf("Watcher.Run shutdown err: %v", err)
	}
}

func waitForCoalescedEvents(t *testing.T, events <-chan string, target, sentinel string) int {
	t.Helper()
	deadline := time.After(3 * time.Second)
	targetCount := 0
	for {
		select {
		case p := <-events:
			if p == sentinel {
				return targetCount
			}
			if p == target {
				targetCount++
				writeSentinelOnce(t, sentinel, targetCount == 1)
			}
		case <-deadline:
			t.Fatalf("timed out waiting for events (targetCount=%d)", targetCount)
		}
	}
}

func writeSentinelOnce(t *testing.T, sentinel string, write bool) {
	t.Helper()
	if !write {
		return
	}
	if err := os.WriteFile(sentinel, []byte("done"), 0o600); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
}

func TestWatcherRejectsInvalidDirsAndCloseBeforeRun(t *testing.T) {
	t.Parallel()

	if _, err := watch.New(nil, 10*time.Millisecond); !errors.Is(err, watch.ErrInvalidDirs) {
		t.Errorf("empty dirs err = %v, want ErrInvalidDirs", err)
	}
	if _, err := watch.New([]string{filepath.Join(t.TempDir(), "missing")}, 10*time.Millisecond); !errors.Is(err, watch.ErrInvalidDirs) {
		t.Errorf("missing dir err = %v, want ErrInvalidDirs", err)
	}
	if _, err := watch.New([]string{t.TempDir()}, -time.Second); !errors.Is(err, watch.ErrInvalidDirs) {
		t.Errorf("negative debounce err = %v, want ErrInvalidDirs", err)
	}
	w, err := watch.New([]string{t.TempDir()}, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("watch.New: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Errorf("Close before Run: %v", err)
	}
}
