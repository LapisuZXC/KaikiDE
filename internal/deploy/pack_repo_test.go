package deploy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// sharedPackRepo lays out a checkout of the shared add-on repository: theme
// folders at the top level, which are not packs, and the packs in packs/.
func sharedPackRepo(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "kaiki-theme-extra")
	mustWriteFile(t, filepath.Join(root, "README.md"), "themes and packs\n")
	mustWriteFile(t, filepath.Join(root, "some-theme", "theme.json"), "{}\n")
	mustWriteFile(t, filepath.Join(root, "packs", "nvim", "pack.json"),
		`{"version": 1, "name": "kaiki-nvim", "description": "Neovim config", "pack_version": "0.2.0"}`)
	mustWriteFile(t, filepath.Join(root, "packs", "nvim", "wm", "hypr", "user.lua"), "-- nvim binds\n")
	mustWriteFile(t, filepath.Join(root, "packs", "jp-input", "pack.json"),
		`{"version": 1, "name": "kaiki-jp", "description": "Japanese input"}`)
	mustWriteFile(t, filepath.Join(root, "packs", "jp-input", "wm", "hypr", "user.lua"), "-- jp binds\n")
	// Not packs: no pack.json, or a name --pack would never accept.
	mustWriteFile(t, filepath.Join(root, "packs", "drafts", "notes.txt"), "wip\n")
	mustWriteFile(t, filepath.Join(root, "packs", "Bad_Name", "pack.json"), `{"version": 1, "name": "x"}`)
	return root
}

func TestApplyPackSelectsOnePackOfASharedRepository(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	home := t.TempDir()
	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
	})

	rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{
		Path:         root,
		Source:       "https://example.com/kaiki-theme-extra.git",
		Pack:         "jp-input",
		ExcludeLocal: true,
	})
	if err != nil {
		t.Fatalf("ApplyPack: %v", err)
	}
	if rep.PackPath != "https://example.com/kaiki-theme-extra.git" || rep.Pack != "jp-input" ||
		rep.PackName != "kaiki-jp" || rep.Description != "Japanese input" {
		t.Errorf("report = %+v", rep)
	}
	if got := readStr(t, filepath.Join(home, ".config", "hypr", "user.lua")); got != "-- jp binds\n" {
		t.Errorf("user.lua = %q, want the jp-input pack's", got)
	}
}

func TestApplyPackRefusesBadPackNames(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	svc := newPackTestService(t)
	for _, name := range []string{
		"..", "../nvim", "nvim/..", "nvim/wm", "/etc", ".hidden", "-rf", "Nvim", "nv im", "nvim\n", "пак", "a_b", "nvim.",
	} {
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: name, DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "lowercase") {
			t.Errorf("--pack %q: err = %v, want ErrInvalidPack explaining the allowed names", name, err)
		}
	}
}

func TestApplyPackUnknownPackListsTheAvailableOnes(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	svc := newPackTestService(t)

	// drafts/ has no pack.json, so it is as unknown as a missing folder.
	for _, name := range []string{"emacs", "drafts"} {
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: name, DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), `no pack "`+name+`"`) ||
			!strings.Contains(err.Error(), "available: jp-input, nvim") {
			t.Errorf("--pack %s: err = %v, want the available packs listed", name, err)
		}
	}

	plain := filepath.Join(t.TempDir(), "plain")
	mustWriteFile(t, filepath.Join(plain, "pack.json"), `{"version": 1, "name": "plain"}`)
	_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: plain, Pack: "nvim", DryRun: true})
	if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "no packs/") {
		t.Errorf("--pack on a single pack: err = %v, want it to say there is no packs/", err)
	}
}

func TestApplyPackWithoutRootManifestSuggestsPackFlag(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	_, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{Path: root, DryRun: true})
	if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "--pack") ||
		!strings.Contains(err.Error(), "available: jp-input, nvim") {
		t.Errorf("err = %v, want a --pack hint listing the packs", err)
	}
}

// A pack folder that is a symlink out of the clone would let a repository
// apply files it does not contain.
func TestApplyPackRefusesPackSymlinkLeavingTheRepository(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	outside := filepath.Join(t.TempDir(), "outside")
	mustWriteFile(t, filepath.Join(outside, "pack.json"), `{"version": 1, "name": "outside"}`)
	mustWriteFile(t, filepath.Join(outside, "wm", "hypr", "user.lua"), "-- outside\n")
	if err := os.Symlink(outside, filepath.Join(root, "packs", "evil")); err != nil {
		t.Fatal(err)
	}
	_, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: "evil", DryRun: true})
	if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "escapes") {
		t.Errorf("err = %v, want ErrInvalidPack for the escaping symlink", err)
	}
}

// A selected pack is its own root: it cannot reach a sibling pack's files.
func TestApplyPackSelectedPackCannotReachSiblings(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	link := filepath.Join(root, "packs", "nvim", "apps", "targets.json")
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "README.md"), link); err != nil {
		t.Fatal(err)
	}
	_, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: "nvim", DryRun: true})
	if !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("err = %v, want ErrInvalidPack", err)
	}
}

func TestListPacks(t *testing.T) {
	t.Parallel()
	packs, err := deploy.ListPacks(sharedPackRepo(t))
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	want := []deploy.PackInfo{
		{Name: "jp-input", Description: "Japanese input"},
		{Name: "nvim", Description: "Neovim config", PackVersion: "0.2.0"},
	}
	if !slices.Equal(packs, want) {
		t.Errorf("packs = %+v, want %+v", packs, want)
	}

	plain := filepath.Join(t.TempDir(), "plain")
	mustWriteFile(t, filepath.Join(plain, "pack.json"), `{"version": 1, "name": "plain"}`)
	if packs, err := deploy.ListPacks(plain); err != nil || len(packs) != 0 {
		t.Errorf("no packs/: (%v, %v), want none and no error", packs, err)
	}
}

func TestListPacksNamesThePackWithABrokenManifest(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	mustWriteFile(t, filepath.Join(root, "packs", "broken", "pack.json"), `{"version": 7}`)
	_, err := deploy.ListPacks(root)
	if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "packs/broken") {
		t.Errorf("err = %v, want ErrInvalidPack naming packs/broken", err)
	}
}
