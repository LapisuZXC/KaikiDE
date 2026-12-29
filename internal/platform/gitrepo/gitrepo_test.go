package gitrepo_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/gitrepo"
)

func TestIsURL(t *testing.T) {
	cases := map[string]bool{
		"https://github.com/o/kaiki-nvim":     true,
		"ssh://git@example.com/o/r.git":       true,
		"git@github.com:o/kaiki-nvim.git":     true,
		"file:///srv/git/pack":                true,
		"./my-pack":                           false,
		"/abs/pack.tar.gz":                    false,
		"http://example.com/o/r":              false,
		"pack-https://not-a-url":              false,
		"":                                    false,
		"github.com/o/kaiki-nvim":             false,
		"https-local-dir/with/https://inside": false,
	}
	for src, want := range cases {
		if got := gitrepo.IsURL(src); got != want {
			t.Errorf("IsURL(%q) = %v, want %v", src, got, want)
		}
	}
}

// The clone directory carries the repository's name, so whatever labels a
// pack or a bundle by its directory shows "kaiki-nvim", not a temp name.
func TestCloneNamesDirAfterRepo(t *testing.T) {
	repo := makeRepo(t, "kaiki-nvim.git")
	dir, cleanup, err := gitrepo.Clone(context.Background(), "file://"+repo+"/")
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if filepath.Base(dir) != "kaiki-nvim" {
		t.Errorf("clone dir = %q, want base kaiki-nvim", dir)
	}
	if got, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "pack.yaml"))); err != nil || string(got) != "version: 1\n" {
		t.Errorf("cloned pack.yaml = (%q, %v)", got, err)
	}
	cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("cleanup left %s behind (err=%v)", dir, err)
	}
}

func TestCloneMissingRepoFails(t *testing.T) {
	requireGit(t)
	missing := "file://" + filepath.Join(t.TempDir(), "missing")
	_, _, err := gitrepo.Clone(context.Background(), missing)
	if !errors.Is(err, gitrepo.ErrClone) {
		t.Fatalf("Clone(missing) err = %v, want ErrClone", err)
	}
}

func TestRepoName(t *testing.T) {
	cases := map[string]string{
		"https://github.com/o/kaiki-nvim":      "kaiki-nvim",
		"https://github.com/o/kaiki-nvim.git/": "kaiki-nvim",
		"git@github.com:o/kaiki-jp.git":        "kaiki-jp",
		"git@host:solo.git":                    "solo",
		"file:///":                             "repo",
		"https://example.com/..":               "repo",
	}
	for url, want := range cases {
		if got := gitrepo.RepoName(url); got != want {
			t.Errorf("RepoName(%q) = %q, want %q", url, got, want)
		}
	}
}

func requireGit(t *testing.T) {
	t.Helper()
	// makepkg's check() runs the tests in a clean chroot without git.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func makeRepo(t *testing.T, name string) string {
	t.Helper()
	requireGit(t)
	repo := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pack.yaml"), []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "init"},
	} {
		//nolint:gosec // G204: fixed git binary and test-owned arguments.
		cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return repo
}

// People put access tokens in https URLs; an error is printed and pasted.
func TestCloneErrorHidesTheCredentialsInTheURL(t *testing.T) {
	for _, src := range []string{
		"https://me:sEcret@127.0.0.1:1/o/r.git",
		"https://sEcret@127.0.0.1:1/o/r.git",
		"https://me:sEcret%zz@127.0.0.1:1/o/r.git",
	} {
		_, _, err := gitrepo.Clone(context.Background(), src)
		if !errors.Is(err, gitrepo.ErrClone) {
			t.Fatalf("Clone(%q) = %v, want ErrClone", src, err)
		}
		if strings.Contains(err.Error(), "sEcret") || !strings.Contains(err.Error(), "127.0.0.1:1/o/r.git") {
			t.Errorf("error = %q, want the address without the credentials", err)
		}
	}
}

func TestWithoutCredentials(t *testing.T) {
	for src, want := range map[string]string{ //nolint:gosec // G101: made-up credentials, the point of the test
		"https://me:token@example.com/o/r.git": "https://example.com/o/r.git",
		"https://token@example.com/o/r":        "https://example.com/o/r",
		"https://me:bad%zz@example.com/o/r":    "https://example.com/o/r",
		"https://example.com/o/r@v1":           "https://example.com/o/r@v1",
		"ssh://git@example.com/o/r.git":        "ssh://git@example.com/o/r.git",
		"ssh://git:pw@example.com/o/r.git":     "ssh://example.com/o/r.git",
		"git@github.com:o/r.git":               "git@github.com:o/r.git",
		"./my@pack":                            "./my@pack",
	} {
		if got := gitrepo.WithoutCredentials(src); got != want {
			t.Errorf("WithoutCredentials(%q) = %q, want %q", src, got, want)
		}
	}
}
