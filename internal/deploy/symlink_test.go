package deploy_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// People link ~/.bashrc out of a dotfiles repository: apply and rollback edit the
// file in the repository and leave the link alone.
func TestApplyAndRollbackKeepALinkedBashrc(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	home, repo := filepath.Join(root, "home"), filepath.Join(root, "dotfiles", "bashrc")
	const mine = "# mine\n"
	mustWriteFile(t, repo, mine)
	link := filepath.Join(home, ".bashrc")
	if err := os.MkdirAll(home, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(repo, link); err != nil {
		t.Fatal(err)
	}
	svc := deploy.New(deploy.Deps{
		HomeDir: home, ConfigDir: filepath.Join(home, ".config"), DataDir: filepath.Join(home, ".local", "share", "kaiki"),
	})
	ctx := context.Background()
	if _, err := svc.Apply(ctx, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}, SkipOMB: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := readStr(t, repo); !strings.Contains(got, "# >>> kaiki shell >>>") || !strings.Contains(got, mine) {
		t.Errorf("the linked file did not get the block:\n%s", got)
	}
	if _, err := svc.Rollback(ctx, deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if got := readStr(t, repo); got != mine {
		t.Errorf("after rollback = %q, want %q", got, mine)
	}
	if target, err := os.Readlink(link); err != nil || target != repo {
		t.Errorf("~/.bashrc is no longer the link: %q, %v", target, err)
	}
}
