package deploy_test

import (
	"archive/tar"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
	if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "kaiki pack apply --pack <name>") ||
		!strings.Contains(err.Error(), "available: jp-input, nvim") {
		t.Errorf("err = %v, want a --pack hint listing the packs", err)
	}
}

// A pack folder that is a symlink would let a repository apply files from
// outside the clone, or one pack pass for another; only a real folder counts.
func TestApplyPackRefusesSymlinkedPackFolder(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	outside := filepath.Join(t.TempDir(), "outside")
	mustWriteFile(t, filepath.Join(outside, "pack.json"), `{"version": 1, "name": "outside"}`)
	mustWriteFile(t, filepath.Join(outside, "wm", "hypr", "user.lua"), "-- outside\n")
	for name, target := range map[string]string{"evil": outside, "alias": "nvim", "up": ".."} {
		if err := os.Symlink(target, filepath.Join(root, "packs", name)); err != nil {
			t.Fatal(err)
		}
	}
	svc := newPackTestService(t)
	for _, name := range []string{"evil", "alias", "up"} {
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: name, DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "symlink") {
			t.Errorf("--pack %s: err = %v, want ErrInvalidPack naming the symlink", name, err)
		}
	}
	// The real packs next to them still apply and still list.
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: "nvim", DryRun: true}); err != nil {
		t.Errorf("--pack nvim next to symlinked folders: %v", err)
	}
	listing, err := deploy.ListPacks(root)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	for _, p := range listing.Packs {
		symlinked := p.Name == "evil" || p.Name == "alias" || p.Name == "up"
		if symlinked != strings.Contains(p.Error, "symlink") {
			t.Errorf("pack %+v: symlinked=%v", p, symlinked)
		}
	}
	if len(listing.Packs) != 5 {
		t.Errorf("packs = %+v, want 2 real and 3 broken", listing.Packs)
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
	root := sharedPackRepo(t)
	mustWriteFile(t, filepath.Join(root, "packs", "padded", "pack.json"),
		`{"version": 1, "name": "p", "description": "  spaced  ", "pack_version": " 1.0 "}`)
	listing, err := deploy.ListPacks(root)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	want := []deploy.PackInfo{
		{Name: "jp-input", Description: "Japanese input", Modules: []string{"wm"}},
		{Name: "nvim", Description: "Neovim config", PackVersion: "0.2.0", Modules: []string{"wm"}},
		{Name: "padded", Description: "spaced", PackVersion: "1.0"},
	}
	if !reflect.DeepEqual(listing.Packs, want) || listing.SinglePack {
		t.Errorf("listing = %+v, want %+v", listing, want)
	}
	// A folder --pack could never name is reported, not silently dropped.
	if !slices.Equal(listing.Skipped, []string{"Bad_Name"}) {
		t.Errorf("Skipped = %v, want [Bad_Name]", listing.Skipped)
	}
}

func TestListPacksOnASinglePack(t *testing.T) {
	t.Parallel()
	plain := filepath.Join(t.TempDir(), "plain")
	mustWriteFile(t, filepath.Join(plain, "pack.json"), `{"version": 1, "name": "plain"}`)
	listing, err := deploy.ListPacks(plain)
	if err != nil || len(listing.Packs) != 0 || !listing.SinglePack {
		t.Errorf("listing = (%+v, %v), want no packs and SinglePack", listing, err)
	}
}

// One pack the client cannot read (a newer format, a manifest linked out of
// the pack) must not hide the packs it can.
func TestListPacksReportsBrokenPacksNextToValidOnes(t *testing.T) {
	t.Parallel()
	root := sharedPackRepo(t)
	mustWriteFile(t, filepath.Join(root, "packs", "future", "pack.json"), `{"version": 7, "name": "future"}`)
	outside := filepath.Join(t.TempDir(), "pack.json")
	mustWriteFile(t, outside, `{"version": 1, "name": "outside"}`)
	if err := os.MkdirAll(filepath.Join(root, "packs", "linked"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "packs", "linked", "pack.json")); err != nil {
		t.Fatal(err)
	}

	listing, err := deploy.ListPacks(root)
	if err != nil {
		t.Fatalf("ListPacks: %v", err)
	}
	got := map[string]deploy.PackInfo{}
	for _, p := range listing.Packs {
		got[p.Name] = p
	}
	if len(got) != 4 || got["nvim"].Error != "" || got["nvim"].Description != "Neovim config" || got["jp-input"].Error != "" {
		t.Errorf("valid packs = %+v", listing.Packs)
	}
	if !strings.Contains(got["future"].Error, "version 7") || !strings.Contains(got["linked"].Error, "escapes") {
		t.Errorf("broken packs = %+v / %+v", got["future"], got["linked"])
	}

	svc := newPackTestService(t)
	// The broken ones are refused by name and are not offered as available.
	for name, want := range map[string]string{"future": "version 7", "linked": "escapes"} {
		_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: name, DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), want) {
			t.Errorf("--pack %s: err = %v, want ErrInvalidPack with %q", name, err, want)
		}
	}
	_, err = svc.ApplyPack(context.Background(), deploy.PackOptions{Path: root, Pack: "emacs", DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "available: jp-input, nvim)") {
		t.Errorf("unknown pack: err = %v", err)
	}
}

// An archive of a shared repository may hold nothing but packs/ at its top
// level; that folder is the repository's layout, not a wrapper to strip.
func TestSharedRepositoryArchiveWithOnlyPacksDir(t *testing.T) {
	t.Parallel()
	archive := filepath.Join(t.TempDir(), "extra.tar.gz")
	writeCustomTarGz(t, archive, []tarSpec{
		{name: "packs/nvim/pack.json", body: `{"version": 1, "name": "kaiki-nvim", "description": "Neovim config"}`, typ: tar.TypeReg},
		{name: "packs/nvim/wm/hypr/user.lua", body: "-- nvim binds\n", typ: tar.TypeReg},
	})
	home := t.TempDir()
	svc := deploy.New(deploy.Deps{HomeDir: home, ConfigDir: filepath.Join(home, ".config"), DataDir: filepath.Join(home, ".local", "share", "kaiki")})

	listing, err := deploy.ListPacks(archive)
	if err != nil || len(listing.Packs) != 1 || listing.Packs[0].Name != "nvim" || listing.Packs[0].Description != "Neovim config" {
		t.Errorf("ListPacks = (%+v, %v), want nvim", listing, err)
	}
	_, err = svc.ApplyPack(context.Background(), deploy.PackOptions{Path: archive, DryRun: true})
	if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "kaiki pack apply --pack <name>") ||
		!strings.Contains(err.Error(), "available: nvim") {
		t.Errorf("apply without --pack: err = %v, want the --pack hint", err)
	}
	rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: archive, Pack: "nvim"})
	if err != nil || rep.Pack != "nvim" || rep.PackName != "kaiki-nvim" || rep.Replaced != 1 {
		t.Fatalf("apply --pack nvim = (%+v, %v)", rep, err)
	}
	if got := readStr(t, filepath.Join(home, ".config", "hypr", "user.lua")); got != "-- nvim binds\n" {
		t.Errorf("user.lua = %q", got)
	}
}

// A wrapped archive (one top-level folder holding the repository) still unwraps.
func TestSharedRepositoryArchiveWrappedInAFolder(t *testing.T) {
	t.Parallel()
	archive := filepath.Join(t.TempDir(), "extra.tar.gz")
	writeCustomTarGz(t, archive, []tarSpec{
		{name: "kaiki-theme-extra/packs/nvim/pack.json", body: `{"version": 1, "name": "kaiki-nvim"}`, typ: tar.TypeReg},
	})
	listing, err := deploy.ListPacks(archive)
	if err != nil || len(listing.Packs) != 1 || listing.Packs[0].Name != "nvim" {
		t.Errorf("ListPacks = (%+v, %v), want nvim", listing, err)
	}
}
