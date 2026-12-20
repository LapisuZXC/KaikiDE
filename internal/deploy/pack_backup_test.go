package deploy_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// A pack that replaces a config the user wrote keeps it as .kaiki-backup next
// to it, as theme targets do, on top of the snapshot: the user finds their
// file without knowing about kaiki deploy rollback.
func TestPackApplyKeepsUserFileAsBackup(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	cfg := filepath.Join(home, ".config")
	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfg,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateDir:  filepath.Join(home, ".local", "state", "kaiki"),
	})
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, userLua, "-- mine\n")
	pack := t.TempDir()
	mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 1, "name": "p"}`)
	mustWriteFile(t, filepath.Join(pack, "wm", "hypr", "user.lua"), "-- pack\n")
	mustWriteFile(t, filepath.Join(pack, "themes", "p.json"), `{"id":"p"}`+"\n")
	apply := func(dry bool) deploy.PackReport {
		t.Helper()
		rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: dry, ExcludeLocal: true})
		if err != nil {
			t.Fatalf("ApplyPack(dry=%v): %v", dry, err)
		}
		return rep
	}
	want := []string{userLua + ".kaiki-backup"}

	if rep := apply(true); !slices.Equal(rep.Backups, want) {
		t.Errorf("dry-run Backups = %v, want %v", rep.Backups, want)
	}
	if _, err := os.Stat(want[0]); !os.IsNotExist(err) {
		t.Fatalf("dry-run made a backup (err=%v)", err)
	}

	if rep := apply(false); !slices.Equal(rep.Backups, want) || rep.SnapshotID == "" {
		t.Errorf("apply Backups = %v snapshot=%q, want %v and a snapshot", rep.Backups, rep.SnapshotID, want)
	}
	if got, err := os.ReadFile(filepath.Clean(want[0])); err != nil || string(got) != "-- mine\n" {
		t.Errorf("backup = (%q, %v)", got, err)
	}
	// The pack's own output, applied again, is not the user's: no new copy.
	if rep := apply(false); len(rep.Backups) != 0 {
		t.Errorf("re-apply Backups = %v, want none", rep.Backups)
	}
	if _, err := os.Stat(userLua + ".kaiki-backup.1"); !os.IsNotExist(err) {
		t.Errorf("re-apply made a second backup (err=%v)", err)
	}
}
