package atomicfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := atomicfile.Write(path, []byte(data), 0o600); err != nil {
		t.Fatalf("Write %s: %v", path, err)
	}
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path) //nolint:gosec // test-owned temp path
	if err != nil || string(got) != want {
		t.Errorf("%s = %q, %v, want %q", path, got, err, want)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func wantLink(t *testing.T, link, target string) {
	t.Helper()
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Errorf("%s links to %q, %v, want %q", link, got, err, target)
	}
}

func TestWriteCreatesTheFolderAndKeepsTheMode(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "a", "b.conf")
	write(t, path, "one")
	if err := os.Chmod(path, 0o640); err != nil { //nolint:gosec // the mode is what is tested
		t.Fatal(err)
	}
	write(t, path, "two")
	wantFile(t, path, "two")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, %v, want 0640", info.Mode(), err)
	}
}

func TestWriteGoesThroughLinks(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	repo := filepath.Join(root, "dotfiles")
	write(t, filepath.Join(repo, "bashrc"), "old")

	absolute := filepath.Join(root, "home", ".bashrc")
	symlink(t, filepath.Join(repo, "bashrc"), absolute)
	write(t, absolute, "new")
	wantLink(t, absolute, filepath.Join(repo, "bashrc"))
	wantFile(t, filepath.Join(repo, "bashrc"), "new")

	// stow links the folder, and links inside it are relative to where it really is.
	symlink(t, filepath.Join(repo, "config"), filepath.Join(root, "home", ".config"))
	symlink(t, "../bashrc", filepath.Join(repo, "config", "rc"))
	write(t, filepath.Join(root, "home", ".config", "rc"), "newer")
	wantLink(t, filepath.Join(repo, "config", "rc"), "../bashrc")
	wantFile(t, filepath.Join(repo, "bashrc"), "newer")
}

func TestWriteCreatesTheMissingTargetOfALink(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	link, target := filepath.Join(root, "link"), filepath.Join(root, "repo", "file")
	symlink(t, target, link)
	write(t, link, "x")
	wantLink(t, link, target)
	wantFile(t, target, "x")
}

func TestWriteRefusesALinkLoop(t *testing.T) {
	t.Parallel()
	link := filepath.Join(t.TempDir(), "loop")
	symlink(t, link, link)
	if err := atomicfile.Write(link, []byte("x"), 0o600); !errors.Is(err, atomicfile.ErrTooManyLinks) {
		t.Errorf("Write through a loop: err = %v, want ErrTooManyLinks", err)
	}
}

func TestLeftovers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	left := filepath.Join(dir, ".a.conf.kaiki-tmp-0123456789abcdef")
	for _, path := range []string{left, filepath.Join(dir, ".b.conf.kaiki-tmp-0123456789abcdef"), filepath.Join(dir, ".a.conf123456"), filepath.Join(dir, ".a.conf.kaiki-tmp-mine")} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := atomicfile.Leftovers(filepath.Join(dir, "a.conf")); len(got) != 1 || got[0] != left {
		t.Errorf("Leftovers = %q", got)
	}
}

func TestWriteKeepsTheModeAndLeavesNothing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), strings.Repeat("n", 250))
	if err := atomicfile.Write(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil { //nolint:gosec // G302: the mode is what is tested
		t.Fatal(err)
	}
	if err := atomicfile.Write(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
		t.Errorf("entries = %v, %v", entries, err)
	}
}
