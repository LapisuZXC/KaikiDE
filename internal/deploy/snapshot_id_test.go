package deploy_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// Two applies within one clock tick must not share a snapshot: the second
// would overwrite the first one's backup, and rolling back the first would
// restore the wrong files.
func TestSnapshotsInTheSameTickStayApart(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	packDir := filepath.Join(tmp, "pack")
	mustWriteFile(t, filepath.Join(packDir, "pack.json"), `{"name":"p","version":1}`+"\n")
	mustWriteFile(t, filepath.Join(packDir, "hypr", "user.lua"), "-- from pack\n")

	home := filepath.Join(tmp, "home")
	cfg := filepath.Join(home, ".config")
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, userLua, "-- mine\n")
	frozen := time.Date(2026, 12, 23, 1, 2, 3, 4_000_000, time.UTC)
	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfg,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		Now:       func() time.Time { return frozen },
	})
	ctx := context.Background()
	first, err := svc.ApplyPack(ctx, deploy.PackOptions{Path: packDir})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.ApplyPack(ctx, deploy.PackOptions{Path: packDir})
	if err != nil {
		t.Fatal(err)
	}
	if first.SnapshotID == "" || first.SnapshotID == second.SnapshotID {
		t.Fatalf("snapshot ids %q and %q, want two distinct", first.SnapshotID, second.SnapshotID)
	}
	if first.SnapshotID > second.SnapshotID {
		t.Errorf("ids sort %q after %q: the latest must sort last", first.SnapshotID, second.SnapshotID)
	}
	for _, id := range []string{second.SnapshotID, first.SnapshotID} {
		if _, err := svc.Rollback(ctx, deploy.RollbackOptions{SnapshotID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if got := readStr(t, userLua); got != "-- mine\n" {
		t.Errorf("rollback of the first apply restored %q, want the user's own file", got)
	}
}
