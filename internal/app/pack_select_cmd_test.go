package app_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// sharedPackRepoURL makes a git repository laid out like the shared add-on
// repository: theme folders at the top level and one pack per folder of packs/.
func sharedPackRepoURL(t *testing.T) string {
	t.Helper()
	// makepkg's check() runs the tests in a clean chroot without git.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "kaiki-theme-extra.git")
	mustWriteAppFile(t, filepath.Join(repo, "README.md"), "themes and packs\n")
	mustWriteAppFile(t, filepath.Join(repo, "packs", "nvim", "pack.json"),
		`{"version": 1, "name": "kaiki-nvim", "description": "Neovim config for KaikiDE", "pack_version": "0.1.0"}`)
	mustWriteAppFile(t, filepath.Join(repo, "packs", "nvim", "packages", "pkg_user.lst"), "neovim\n")
	mustWriteAppFile(t, filepath.Join(repo, "packs", "nvim", "wm", "hypr", "user.lua"), "-- nvim binds\n")
	mustWriteAppFile(t, filepath.Join(repo, "packs", "jp-input", "pack.json"),
		`{"version": 1, "name": "kaiki-jp", "description": "Japanese input"}`)
	mustWriteAppFile(t, filepath.Join(repo, "packs", "jp-input", "wm", "hypr", "user.lua"), "-- jp binds\n")
	gitCommitAll(t, repo)
	return "file://" + repo
}

func gitCommitAll(t *testing.T, repo string) {
	t.Helper()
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
}

// The plan of one pack out of a shared repository names the pack and the URL,
// and shows that pack's files and nothing of its neighbours.
func TestRunCLIPackApplySelectedPackDryRun(t *testing.T) {
	url := sharedPackRepoURL(t)
	home := isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack", "nvim", url)
	if code != 0 {
		t.Fatalf("dry-run: code=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{
		"Dry-run pack nvim from " + url,
		"kaiki-nvim 0.1.0: Neovim config for KaikiDE",
		"hypr-user",
		"sudo pacman -S --needed neovim",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("plan lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "hypr", "user.lua")); !os.IsNotExist(err) {
		t.Errorf("dry-run wrote user.lua (err=%v)", err)
	}
}

func TestRunCLIPackApplySelectedPackWritesThatPack(t *testing.T) {
	url := sharedPackRepoURL(t)
	home := isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "--json", "apply", "--yes", "--pack=jp-input", url)
	if code != 0 {
		t.Fatalf("apply: code=%d stderr=%q", code, stderr)
	}
	var rep deploy.PackReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode report: %v\n%s", err, out)
	}
	if rep.PackPath != url || rep.Pack != "jp-input" || rep.PackName != "kaiki-jp" || rep.SnapshotID == "" {
		t.Errorf("report = %+v", rep)
	}
	if got, err := os.ReadFile(filepath.Clean(filepath.Join(home, ".config", "hypr", "user.lua"))); err != nil || string(got) != "-- jp binds\n" {
		t.Errorf("user.lua = (%q, %v), want the jp-input pack's", got, err)
	}
	// The neighbour's package list is not part of this pack.
	if _, err := os.Stat(filepath.Join(home, ".config", "kaiki", "pkg_user.lst")); !os.IsNotExist(err) {
		t.Errorf("pkg_user.lst of the nvim pack was written (err=%v)", err)
	}
}

// --pack also picks a pack out of a local checkout, for work offline.
func TestRunCLIPackApplySelectedPackFromLocalDir(t *testing.T) {
	dir := strings.TrimPrefix(sharedPackRepoURL(t), "file://")
	isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack", "nvim", dir)
	if code != 0 || !strings.Contains(out, "Dry-run pack nvim from "+dir) {
		t.Errorf("local dir = (%d, %q, %q), want the plan of nvim", code, out, stderr)
	}
}

// A bad name is refused before anything is fetched: the URL here does not
// exist, and the error is about the name, not about the clone.
func TestRunCLIPackApplyBadPackName(t *testing.T) {
	isolateThemeHome(t)
	missing := "file://" + filepath.Join(t.TempDir(), "missing")
	for _, name := range []string{"../nvim", "nvim/wm", "Nvim", ".git", "-x", ""} {
		code, _, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack="+name, missing)
		if code != 2 || !strings.Contains(stderr, "lowercase") || strings.Contains(stderr, "clone") {
			t.Errorf("--pack=%q = (%d, %q), want exit 2 explaining the allowed names", name, code, stderr)
		}
	}
}

func TestRunCLIPackApplyUnknownPackListsAvailable(t *testing.T) {
	url := sharedPackRepoURL(t)
	isolateThemeHome(t)

	code, _, stderr := runPackCLI(t, "", false, "apply", "--dry-run", "--pack", "emacs", url)
	if code != 2 || !strings.Contains(stderr, `no pack "emacs"`) || !strings.Contains(stderr, "available: jp-input, nvim") {
		t.Errorf("unknown pack = (%d, %q), want exit 2 listing jp-input and nvim", code, stderr)
	}
}

func TestRunCLIPackApplySharedRepoWithoutPackFlag(t *testing.T) {
	url := sharedPackRepoURL(t)
	home := isolateThemeHome(t)

	code, _, stderr := runPackCLI(t, "", false, "apply", "--yes", url)
	if code != 2 || !strings.Contains(stderr, "--pack") || !strings.Contains(stderr, "available: jp-input, nvim") {
		t.Errorf("no --pack = (%d, %q), want exit 2 suggesting --pack with the packs", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "hypr", "user.lua")); !os.IsNotExist(err) {
		t.Errorf("refused apply wrote user.lua (err=%v)", err)
	}
}

func TestRunCLIPackList(t *testing.T) {
	url := sharedPackRepoURL(t)
	isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "list", url)
	if code != 0 {
		t.Fatalf("list: code=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{
		"Packs in " + url,
		"jp-input  Japanese input",
		"nvim      Neovim config for KaikiDE (0.1.0)",
		"kaiki pack apply --pack <name> " + url,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}

	code, out, stderr = runPackCLI(t, "", false, "--json", "list", strings.TrimPrefix(url, "file://"))
	var packs []deploy.PackInfo
	if err := json.Unmarshal([]byte(out), &packs); code != 0 || err != nil {
		t.Fatalf("list --json = (%d, %q, %q): %v", code, out, stderr, err)
	}
	if len(packs) != 2 || packs[0].Name != "jp-input" || packs[1].Description != "Neovim config for KaikiDE" {
		t.Errorf("packs = %+v", packs)
	}
}

// A repository that is one pack has nothing to list; that is said, not an error.
func TestRunCLIPackListWithoutPacksDir(t *testing.T) {
	url := addonPackRepo(t)
	isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "list", url)
	if code != 0 || !strings.Contains(out, url+" is a single pack; apply it without --pack") {
		t.Errorf("list = (%d, %q, %q), want exit 0 saying it is a single pack", code, out, stderr)
	}
}

// A pack this kaiki cannot read and a folder --pack cannot name are shown
// next to the packs that work, so one bad entry does not hide the rest.
func TestRunCLIPackListShowsBrokenAndSkippedEntries(t *testing.T) {
	dir := strings.TrimPrefix(sharedPackRepoURL(t), "file://")
	mustWriteAppFile(t, filepath.Join(dir, "packs", "future", "pack.json"), `{"version": 7, "name": "future"}`)
	mustWriteAppFile(t, filepath.Join(dir, "packs", "Bad_Name", "pack.json"), `{"version": 1, "name": "x"}`)
	isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "list", dir)
	if code != 0 {
		t.Fatalf("list: code=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{"nvim      Neovim config for KaikiDE (0.1.0)", "future    cannot be applied:", "version 7"} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(stderr, "packs/Bad_Name") || strings.Contains(out, "Bad_Name") {
		t.Errorf("stderr = %q, want a note on packs/Bad_Name there and not in the list", stderr)
	}

	_, out, _ = runPackCLI(t, "", false, "--json", "list", dir)
	var packs []deploy.PackInfo
	if err := json.Unmarshal([]byte(out), &packs); err != nil || len(packs) != 3 ||
		packs[0].Name != "future" || !strings.Contains(packs[0].Error, "version 7") || packs[2].Error != "" {
		t.Errorf("list --json = %q (%v)", out, err)
	}
}

// Choosing a pack does not waive consent: without --yes and without a
// terminal nothing of it is written.
func TestRunCLIPackApplySelectedPackNeedsConsent(t *testing.T) {
	url := sharedPackRepoURL(t)
	home := isolateThemeHome(t)

	code, out, stderr := runPackCLI(t, "", false, "apply", "--pack", "nvim", url)
	if code != 2 || !strings.Contains(stderr, "--yes") || out != "" {
		t.Errorf("non-interactive apply = (%d, %q, %q), want exit 2 with a --yes hint", code, out, stderr)
	}
	code, _, stderr = runPackCLI(t, "n\n", true, "apply", "--pack", "nvim", url)
	if code != 1 || !strings.Contains(stderr, "Dry-run pack nvim from "+url) {
		t.Errorf("declined apply = (%d, %q), want exit 1 after the plan of nvim", code, stderr)
	}
	for _, rel := range []string{filepath.Join(".config", "hypr", "user.lua"), filepath.Join(".config", "kaiki", "pkg_user.lst")} {
		if _, err := os.Stat(filepath.Join(home, rel)); !os.IsNotExist(err) {
			t.Errorf("refused apply wrote %s (err=%v)", rel, err)
		}
	}
}
