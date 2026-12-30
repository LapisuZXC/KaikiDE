package plugin_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

func lockStore(t *testing.T, plugins int) (plugin.Store, string) {
	t.Helper()
	dir := t.TempDir()
	for i := range plugins {
		folder := filepath.Join(dir, "plugins", fmt.Sprintf("p%d", i))
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := `{"api": 1, "name": "P", "bar": [{"id": "b", "icon": "x", "exec": ["true"]}]}`
		if err := os.WriteFile(filepath.Join(folder, "plugin.json"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return plugin.NewStore(dir), dir
}

// A bar written from a list read before a switch would put the cell of the
// plugin back: kaikid's settings watcher and a switch may sync at once.
func TestSyncBarReadsTheListUnderTheLock(t *testing.T) {
	store, dir := lockStore(t, 1)
	held, err := os.Open(filepath.Clean(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := store.SyncBar()
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the bar was written while another process held the settings (err %v)", err)
	case <-time.After(150 * time.Millisecond):
	}
	if err := os.WriteFile(store.Settings, []byte(`{"disabled": ["p0"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	bar, err := os.ReadFile(store.BarFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(bar), "p0_b") {
		t.Fatalf("the cell of an off plugin is on the bar:\n%s", bar)
	}
}

func TestSwitchesMadeAtOnceAreAllKept(t *testing.T) {
	const n = 12
	store, _ := lockStore(t, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			name := fmt.Sprintf("p%d", i)
			var err error
			if i%2 == 0 {
				err = store.SetEnabled(name, false)
			} else {
				err = store.Switch(nil, []string{name})
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	off, err := store.Disabled()
	if err != nil {
		t.Fatal(err)
	}
	if len(off) != n {
		t.Fatalf("%d of %d switches kept: %v", len(off), n, off)
	}
}
