package deploy_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

const (
	userBashrc      = "# user bashrc\nalias ll='ls -l'\n"
	userBashProfile = "# user bash_profile\n[[ -f ~/.bashrc ]] && . ~/.bashrc\n"
)

// newConsentService returns a deploy service over a home that already has user rc files,
// and the runner so tests can see whether oh-my-bash was cloned.
func newConsentService(t *testing.T) (*deploy.Service, *fakeRunner, string) {
	t.Helper()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".bashrc"), userBashrc)
	writeFile(t, filepath.Join(home, ".bash_profile"), userBashProfile)
	runner := &fakeRunner{onRun: func(args []string) (string, string, error) {
		if len(args) == 5 && args[0] == "git" && args[1] == "clone" {
			if err := os.MkdirAll(args[4], 0o700); err != nil {
				return "", "", err
			}
			return "", "", os.WriteFile(filepath.Join(args[4], "oh-my-bash.sh"), []byte("# fake omb\n"), 0o600)
		}
		return "", "", nil
	}}
	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		CacheDir:  filepath.Join(home, ".cache", "kaiki"),
		Runner:    runner,
		LookPath: func(bin string) (string, error) {
			if bin == "git" {
				return "/usr/bin/git", nil
			}
			return "", os.ErrNotExist
		},
	})
	return svc, runner, home
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func clonedOMB(runner *fakeRunner) bool {
	return slices.ContainsFunc(runner.calls, func(c []string) bool { return len(c) > 1 && c[0] == "git" && c[1] == "clone" })
}

func TestApplyLeavesShellAndAutostartAloneByDefault(t *testing.T) {
	t.Parallel()

	svc, runner, home := newConsentService(t)
	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipSystemd: true})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := readFile(t, filepath.Join(home, ".bashrc")); got != userBashrc {
		t.Errorf(".bashrc changed without --with-shell:\n%s", got)
	}
	if got := readFile(t, filepath.Join(home, ".bash_profile")); got != userBashProfile {
		t.Errorf(".bash_profile changed without --with-autostart:\n%s", got)
	}
	if clonedOMB(runner) {
		t.Errorf("oh-my-bash was cloned without --with-shell: %v", runner.calls)
	}
	for _, name := range []string{"oh-my-bash", "bashrc", "bash-profile"} {
		idx := slices.IndexFunc(rep.Actions, func(a deploy.ActionResult) bool { return a.Name == name })
		if idx < 0 || rep.Actions[idx].Status != "skipped" || !strings.Contains(rep.Actions[idx].Detail, "opt-in") {
			t.Errorf("action %q not reported as skipped opt-in: %+v", name, rep.Actions)
		}
	}
}

func TestApplyWithShellTouchesOnlyBashrc(t *testing.T) {
	t.Parallel()

	svc, runner, home := newConsentService(t)
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{Shell: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := readFile(t, filepath.Join(home, ".bashrc")); !strings.Contains(got, "# >>> kaiki shell >>>") || !strings.Contains(got, "alias ll='ls -l'") {
		t.Errorf(".bashrc missing kaiki block or lost user content:\n%s", got)
	}
	if got := readFile(t, filepath.Join(home, ".bash_profile")); got != userBashProfile {
		t.Errorf(".bash_profile changed with only --with-shell:\n%s", got)
	}
	if !clonedOMB(runner) {
		t.Errorf("oh-my-bash not cloned with --with-shell: %v", runner.calls)
	}
}

func TestApplyWithAutostartTouchesOnlyBashProfile(t *testing.T) {
	t.Parallel()

	svc, runner, home := newConsentService(t)
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{Autostart: true, SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := readFile(t, filepath.Join(home, ".bash_profile")); !strings.Contains(got, "# >>> kaiki uwsm >>>") || !strings.Contains(got, "# user bash_profile") {
		t.Errorf(".bash_profile missing autostart block or lost user content:\n%s", got)
	}
	if got := readFile(t, filepath.Join(home, ".bashrc")); got != userBashrc {
		t.Errorf(".bashrc changed with only --with-autostart:\n%s", got)
	}
	if clonedOMB(runner) {
		t.Errorf("oh-my-bash cloned with only --with-autostart: %v", runner.calls)
	}
}

func TestRollbackOfDefaultApplyKeepsLaterShellEdits(t *testing.T) {
	t.Parallel()

	svc, _, home := newConsentService(t)
	if err := os.Remove(filepath.Join(home, ".bashrc")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{SkipSystemd: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	// Edits made after a deploy that never touched the rc files must survive its rollback.
	writeFile(t, filepath.Join(home, ".bashrc"), "# created after deploy\n")
	writeFile(t, filepath.Join(home, ".bash_profile"), "# edited after deploy\n")
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if got := readFile(t, filepath.Join(home, ".bashrc")); got != "# created after deploy\n" {
		t.Errorf(".bashrc after rollback = %q, want the user's later file", got)
	}
	if got := readFile(t, filepath.Join(home, ".bash_profile")); got != "# edited after deploy\n" {
		t.Errorf(".bash_profile after rollback = %q, want the user's later edit", got)
	}
}
