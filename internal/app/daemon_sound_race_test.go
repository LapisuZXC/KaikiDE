package app_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// kaikid reads the files again whenever they change, and once more right after
// it starts. A read that began before a change must not put the old settings
// back after it.
func TestSoundChangeIsNotUndoneByAReload(t *testing.T) {
	env := setupSoundEnv(t)
	desk := app.NewSoundDesk(env.sock)

	// local.json is read after sounds.json. As a pipe it holds the reload
	// between its read of the old sounds.json and its use.
	if err := os.MkdirAll(filepath.Dir(env.localPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(env.localPath(), 0o600); err != nil {
		t.Fatal(err)
	}
	reloaded := make(chan struct{})
	go func() {
		defer close(reloaded)
		desk.Reload()
	}()
	// Opening the pipe waits for its reader.
	hold, err := os.OpenFile(env.localPath(), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(env.localPath()); err != nil { // the change finds no local.json
		t.Fatal(err)
	}

	off := false
	changed := make(chan error, 1)
	go func() { changed <- desk.Change(sound.Change{Enabled: &off}) }()
	// A change either waits for the reload or is done long before this.
	select {
	case err = <-changed:
		changed <- err
	case <-time.After(300 * time.Millisecond):
	}
	if err := hold.Close(); err != nil {
		t.Fatal(err)
	}
	<-reloaded
	if err := <-changed; err != nil {
		t.Fatal(err)
	}
	if desk.Status().Enabled {
		t.Error("sounds are on again: the reload put back the settings it had read before the change")
	}
}
