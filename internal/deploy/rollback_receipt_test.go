package deploy_test

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestRollbackKeepsFilesEditedSinceThePack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	edited := filepath.Join(cfg, "hypr", "user.d", "p.lua")
	plain := filepath.Join(cfg, "waybar", "style.css")
	anim := filepath.Join(cfg, "kaiki", "anim.json")
	mustWriteFile(t, anim, `{"mine": true}`)
	mustWriteFile(t, userLua, "-- mine\n")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{
		"wm/hypr/user.lua": "-- pack\n", "wm/hypr/user.d/p.lua": "-- pack\n", "wm/waybar/style.css": "/**/\n", "wm/anim.json": "{}\n",
	})})
	mustWriteFile(t, edited, "-- edited\n")
	mustWriteFile(t, anim, `{"edited": true}`)

	dry, err := svc.Rollback(t.Context(), deploy.RollbackOptions{DryRun: true})
	if err != nil || dry.Kept != 2 {
		t.Errorf("plan = (%+v, %v), want two files kept", dry, err)
	}
	prior := ""
	for _, f := range mustReceipt(t, cfg, "p").Files {
		if f.Path == anim {
			prior = packReceipts(cfg).PriorPath("p", *f.Prior)
		}
	}
	rep := rollback(t, svc, "")
	if rep.Kept != 2 || rep.Removed != 1 || rep.Restored != 1 {
		t.Errorf("kept=%d removed=%d restored=%d, want 2, 1 and 1", rep.Kept, rep.Removed, rep.Restored)
	}
	if got := actionDetail(rep, edited); got != "skipped: changed since the pack wrote it" {
		t.Errorf("report line = %q", got)
	}
	// The snapshot is gone after the rollback, so the report says where the
	// version from before the pack still is.
	if got := actionDetail(rep, anim); !strings.Contains(got, prior) || readStr(t, prior) != `{"mine": true}` {
		t.Errorf("report line = %q, want it to name %s", got, prior)
	}
	if got := readStr(t, edited) + readStr(t, userLua) + readStr(t, anim); got != "-- edited\n-- mine\n"+`{"edited": true}` {
		t.Errorf("files = %q", got)
	}
	assertMissing(t, plain)
	assertNoReceipt(t, cfg, "p")
}

func TestRollbackOfAReapplyBringsTheOldReceiptBack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "p.lua")
	first := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": "-- v1\n"})})
	before := mustReceipt(t, cfg, "p")
	second := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": "-- v2\n", "wm/anim.json": "{}\n"})})

	// The first run cannot be undone from under the second: the files would go
	// back while the second's receipt says they are installed.
	_, err := svc.Rollback(t.Context(), deploy.RollbackOptions{SnapshotID: first.SnapshotID})
	if !errors.Is(err, deploy.ErrLaterRun) || !strings.Contains(err.Error(), second.SnapshotID) {
		t.Fatalf("err = %v, want ErrLaterRun naming %s", err, second.SnapshotID)
	}
	rollback(t, svc, second.SnapshotID)
	if got := mustReceipt(t, cfg, "p"); !reflect.DeepEqual(got.Files[0], before.Files[0]) || len(got.Files) != 1 {
		t.Errorf("receipt = %+v, want %+v", got, before)
	}
	if got := readStr(t, lua); got != "-- v1\n" {
		t.Errorf("p.lua = %q", got)
	}
	rollback(t, svc, first.SnapshotID)
	assertNoReceipt(t, cfg, "p")
	assertMissing(t, lua)
}

// Runs of packs that share no file can be undone in any order.
func TestRollbackOfAnEarlierUnrelatedPack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	one := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "one", map[string]string{"wm/hypr/user.d/one.lua": "-- 1\n"})})
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "two", map[string]string{"wm/hypr/user.d/two.lua": "-- 2\n"})})
	rollback(t, svc, one.SnapshotID)
	assertNoReceipt(t, cfg, "one")
	assertMissing(t, filepath.Join(cfg, "hypr", "user.d", "one.lua"))
	if r := mustReceipt(t, cfg, "two"); len(r.Files) != 1 {
		t.Errorf("receipt of two = %+v", r)
	}
}

func TestRollbackAllRemovesReceiptsAndKeepsEdits(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "p.lua")
	anim := filepath.Join(cfg, "kaiki", "anim.json")
	mustWriteFile(t, anim, `{"mine": true}`)
	for _, body := range []string{"-- v1\n", "-- v2\n"} {
		// RecordWritten is not called, as after a run that was killed.
		applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": body, "wm/anim.json": "{}\n", "themes/a.json": body})})
	}
	mustWriteFile(t, lua, "-- edited\n")
	rep := rollbackAll(t, svc, false)
	if got := keptPaths(rep); !slices.Equal(got, []string{lua}) {
		t.Errorf("kept %v, want the edited file", got)
	}
	if got := readStr(t, anim); got != `{"mine": true}` {
		t.Errorf("anim.json = %q, want the user's", got)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "themes"))
	assertMissing(t, packReceipts(cfg).Dir)
}

// The pack writes nothing new over a file that is the same already, so
// undoing every run must not take that file for the pack's output.
func TestRollbackAllKeepsAFileThatWasIdenticalBefore(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	anim := filepath.Join(cfg, "kaiki", "anim.json")
	mustWriteFile(t, anim, "{}\n")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/anim.json": "{}\n"})})
	rollbackAll(t, svc, false)
	if got := readStr(t, anim); got != "{}\n" {
		t.Errorf("anim.json = %q", got)
	}
}
