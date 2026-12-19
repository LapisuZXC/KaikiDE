package deploy_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func newPackTestService(t *testing.T) *deploy.Service {
	t.Helper()
	home := t.TempDir()
	return deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		CacheDir:  filepath.Join(home, ".cache", "kaiki"),
	})
}

// An add-on pack describes itself in pack.yaml, and the plan shows that, so
// the user sees what they are about to install before they agree to it.
func TestPackPlanShowsMetadataSourceAndPackages(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "kaiki-nvim")
	mustWriteFile(t, filepath.Join(root, "pack.yaml"), `version: 1
name: kaiki-nvim
description: Neovim config for KaikiDE
pack_version: 0.1.0
homepage: https://example.com/kaiki-nvim
`)
	mustWriteFile(t, filepath.Join(root, "packages", "pkg_user.lst"), "# editor\nneovim\n\n  ripgrep  # search\nneovim\n")
	mustWriteFile(t, filepath.Join(root, "wm", "hypr", "user.lua"), "-- nvim binds\n")

	rep, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{
		Path:         root,
		Source:       "https://example.com/kaiki-nvim.git",
		DryRun:       true,
		ExcludeLocal: true,
	})
	if err != nil {
		t.Fatalf("ApplyPack: %v", err)
	}
	if rep.PackPath != "https://example.com/kaiki-nvim.git" {
		t.Errorf("PackPath = %q, want the source URL", rep.PackPath)
	}
	if rep.PackName != "kaiki-nvim" || rep.Description != "Neovim config for KaikiDE" ||
		rep.PackVersion != "0.1.0" || rep.Homepage != "https://example.com/kaiki-nvim" {
		t.Errorf("metadata = %q %q %q %q", rep.PackName, rep.Description, rep.PackVersion, rep.Homepage)
	}
	if want := []string{"neovim", "ripgrep"}; !slices.Equal(rep.Packages, want) {
		t.Errorf("Packages = %v, want %v", rep.Packages, want)
	}
}

// Without the packages module there is nothing to install, so no list.
func TestPackPlanListsNoPackagesWhenModuleSkipped(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pack.yaml"), "version: 1\nname: jp\n")
	mustWriteFile(t, filepath.Join(root, "packages", "pkg_user.lst"), "fcitx5-mozc\n")
	mustWriteFile(t, filepath.Join(root, "themes", "jp.json"), `{"id":"jp"}`+"\n")

	rep, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{
		Path: root, DryRun: true, Modules: []string{"themes"}, ExcludeLocal: true,
	})
	if err != nil {
		t.Fatalf("ApplyPack: %v", err)
	}
	if len(rep.Packages) != 0 {
		t.Errorf("Packages = %v, want none", rep.Packages)
	}
}

// A pack from the network is shown in the terminal, so its text must not
// carry escape sequences, and its homepage must be a web link.
func TestPackManifestMetadataValidation(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"escape in name":       "version: 1\nname: \"evil\\e]8;;x\"\n",
		"newline in desc":      "version: 1\ndescription: \"a\\nb\"\n",
		"escape in version":    "version: 1\npack_version: \"1\\e[2J\"\n",
		"homepage not web":     "version: 1\nhomepage: file:///etc/passwd\n",
		"homepage with escape": "version: 1\nhomepage: \"https://x\\e[0m\"\n",
		"name too long":        "version: 1\nname: " + strings.Repeat("a", 65) + "\n",
	}
	for name, manifest := range cases {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "pack.yaml"), manifest)
		mustWriteFile(t, filepath.Join(root, "themes", "x.json"), `{"id":"x"}`+"\n")
		_, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{Path: root, DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) {
			t.Errorf("%s: err = %v, want ErrInvalidPack", name, err)
		}
	}
}

// The package list is printed as a command for the user to copy, so a line
// that is not an Arch package name (a shell fragment, an option) makes the
// pack invalid instead of reaching that command.
func TestPackRejectsBadPackageNames(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"neovim; rm -rf ~", "--overwrite=*", "$(curl x)", "Neovim"} {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "packages", "pkg_user.lst"), "ripgrep\n"+line+"\n")
		_, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{Path: root, DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) {
			t.Errorf("package line %q: err = %v, want ErrInvalidPack", line, err)
		}
	}
}
