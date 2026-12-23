package deploy_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func newPlanService(t *testing.T) (*deploy.Service, string) {
	t.Helper()
	home := t.TempDir()
	return deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateDir:  filepath.Join(home, ".local", "state", "kaiki"),
	}), home
}

func actionDetails(rep deploy.PackReport) map[string]string {
	out := map[string]string{}
	for _, a := range rep.Actions {
		out[filepath.Base(a.Path)] = a.Detail
	}
	return out
}

// "additive" adds files of its own, but a file of the same name is still
// overwritten: the plan has to call that what it is.
func TestPackPlanSaysReplaceForAFileItOverwrites(t *testing.T) {
	t.Parallel()
	svc, home := newPlanService(t)
	themes := filepath.Join(home, ".config", "kaiki", "themes")
	mine := filepath.Join(themes, "mine.json")
	mustWriteFile(t, mine, `{"label":"my edits"}`)
	mustWriteFile(t, filepath.Join(themes, "same.json"), `{"label":"same"}`)
	list := filepath.Join(home, ".config", "kaiki", "pkg_user.lst")
	mustWriteFile(t, list, "neovim\n")
	pack := t.TempDir()
	mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 1, "name": "p"}`)
	mustWriteFile(t, filepath.Join(pack, "themes", "mine.json"), `{"label":"the pack's"}`)
	mustWriteFile(t, filepath.Join(pack, "themes", "same.json"), `{"label":"same"}`)
	mustWriteFile(t, filepath.Join(pack, "themes", "new.json"), `{"label":"new"}`)
	mustWriteFile(t, filepath.Join(pack, "packages", "pkg_user.lst"), "ripgrep\n")

	// A list that keeps every line of the user's is not a replacement.
	want := map[string]string{"mine.json": "replace", "same.json": "additive", "new.json": "additive", "pkg_user.lst": "additive"}
	for _, dry := range []bool{true, false} {
		rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: dry})
		if err != nil {
			t.Fatal(err)
		}
		if got := actionDetails(rep); len(got) != len(want) {
			t.Fatalf("dry=%v: actions = %v, want %v", dry, got, want)
		}
		for name, detail := range want {
			if got := actionDetails(rep)[name]; got != detail {
				t.Errorf("dry=%v: %s is planned as %q, want %q", dry, name, got, detail)
			}
		}
		if rep.Replaced != 1 || rep.Added != 3 {
			t.Errorf("dry=%v: replaced=%d added=%d, want 1 and 3", dry, rep.Replaced, rep.Added)
		}
	}
	if got := readStr(t, mine); got != `{"label":"the pack's"}` {
		t.Errorf("mine.json after apply = %q, want the pack's: the pack still installs it", got)
	}
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := readStr(t, mine); got != `{"label":"my edits"}` {
		t.Errorf("mine.json after rollback = %q, want the user's", got)
	}
}
