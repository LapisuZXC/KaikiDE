package app_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// A daily-notes folder that is moved away and replaced (a restored backup, a
// sync tool) is followed again. kaikid does not put an empty folder in its
// place meanwhile: the backup would then be moved into it, not over it.
func TestDaemonFollowsAReplacedNotesFolder(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	sub, err := client.Subscribe(context.Background(), []protocol.Topic{protocol.TopicCalendar})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "data", "kaiki", "calendar", "daily_notes")
	// Written again and again until the watch, which starts beside the socket,
	// has seen it.
	first := filepath.Join(dir, "2026-12-11.md")
	seen := make(chan struct{})
	writing := make(chan struct{})
	go func() {
		defer close(writing)
		tick := time.NewTicker(400 * time.Millisecond) // over the watch's debounce
		defer tick.Stop()
		for {
			_ = os.WriteFile(first, []byte("- [ ] task\n"), 0o600) // no folder yet: next time
			select {
			case <-seen:
				return
			case <-tick.C:
			}
		}
	}()
	waitForWatchedFileEvent(t, sub, first)
	close(seen)
	<-writing

	backup := filepath.Join(tmp, "backup")
	if err := os.Rename(dir, backup); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(2500 * time.Millisecond); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("the notes folder came back by itself: %v", err)
		}
	}
	if err := os.Rename(backup, dir); err != nil {
		t.Fatal(err)
	}
	// What the folder holds now is news in itself, and so is the next note.
	waitForWatchedFileEvent(t, sub, dir)
	next := filepath.Join(dir, "2026-12-12.md")
	if err := os.WriteFile(next, []byte("- [ ] task\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitForWatchedFileEvent(t, sub, next)
}
