package deploy_test

import (
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

const userHypridle = "general {\n    lock_cmd = mine\n}\n"

func hypridleAction(t *testing.T, rep deploy.RollbackReport, path string) deploy.ActionResult {
	t.Helper()
	for _, a := range rep.Actions {
		if a.Path == path {
			return a
		}
	}
	t.Fatalf("no action for %s in %+v", path, rep.Actions)
	return deploy.ActionResult{}
}

// The generated hypridle.conf tells the user to delete its first line to keep
// their edits; a rollback after that must not take the file away.
func TestRollbackKeepsHypridleTheUserTookOver(t *testing.T) {
	t.Parallel()
	for name, applies := range map[string]int{"created by the undone apply": 1, "rewritten by the undone apply": 2} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := newDefaultsService(t)
			path := filepath.Join(cfg, "hypr", "hypridle.conf")
			for range applies {
				if _, err := svc.Apply(t.Context(), deploy.ApplyOptions{SkipSystemd: true}); err != nil {
					t.Fatal(err)
				}
			}
			mustWriteFile(t, path, userHypridle)
			for _, dry := range []bool{true, false} {
				rep, err := svc.Rollback(t.Context(), deploy.RollbackOptions{DryRun: dry})
				if err != nil {
					t.Fatal(err)
				}
				if a := hypridleAction(t, rep, path); a.Status != "skipped" {
					t.Errorf("Rollback(dry=%v) hypridle.conf = %+v, want skipped", dry, a)
				}
				if got := readStr(t, path); got != userHypridle {
					t.Errorf("Rollback(dry=%v) left hypridle.conf = %q, want the user's", dry, got)
				}
			}
		})
	}
}

// A pack's hypridle.conf carries no marker, and it is still the pack's: undoing
// the pack puts the user's own file back.
func TestRollbackOfAPackRestoresHypridle(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	path := filepath.Join(cfg, "hypr", "hypridle.conf")
	mustWriteFile(t, path, userHypridle)
	pack := v2Pack(t, "p", map[string]string{"wm/hypridle.conf": "# the pack's\n"})
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	if got := readStr(t, path); got != "# the pack's\n" {
		t.Fatalf("pack wrote %q", got)
	}
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := readStr(t, path); got != userHypridle {
		t.Errorf("after rollback hypridle.conf = %q, want the user's own", got)
	}

	// Edited after the pack, it is the user's again.
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	mustWriteFile(t, path, "# edited after the pack\n")
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := readStr(t, path); got != "# edited after the pack\n" {
		t.Errorf("rollback replaced the edited hypridle.conf with %q", got)
	}
}
