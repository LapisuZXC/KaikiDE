package dirlock_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

func TestLockKeepsTheNextWriterOutUntilItIsReleased(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kaiki")
	unlock, err := dirlock.Lock(filepath.Join(dir, "a.json"))
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan error, 1)
	go func() {
		// Another file of the directory: one lock covers them all.
		second, err := dirlock.Lock(filepath.Join(dir, "b.json"))
		if err == nil {
			second()
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("the second lock did not wait (%v)", err)
	case <-time.After(50 * time.Millisecond):
	}
	unlock()
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second lock was not granted after the first was released")
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("left in the directory: %v, %v", left, err)
	}
}

func TestLockOfSettingsInMemoryDoesNothing(t *testing.T) {
	for range 2 {
		if _, err := dirlock.Lock(""); err != nil {
			t.Fatal(err)
		}
	}
}
