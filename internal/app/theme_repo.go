package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// errThemeRepoClone wraps a failed clone of a theme repository.
var errThemeRepoClone = errors.New("clone theme repository")

// A theme repository keeps bundles whose art cannot ship with KaikiDE (HyDE
// keeps its theme galleries the same way): `kaiki theme import <url>` clones it
// and installs every bundle in it. Only URL forms git itself fetches are taken,
// so a local path is never mistaken for one.
func isThemeRepoURL(src string) bool {
	for _, prefix := range []string{"https://", "ssh://", "git@", "file://"} {
		if strings.HasPrefix(src, prefix) {
			return true
		}
	}
	return false
}

// cloneThemeRepo makes a shallow clone in a temporary directory. Prompts are
// off, so a private repository without credentials fails instead of hanging.
func cloneThemeRepo(ctx context.Context, url string) (string, func(), error) {
	tmp, err := os.MkdirTemp("", "kaiki-theme-repo-*")
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", errThemeRepoClone, err)
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	dir := filepath.Join(tmp, "repo")
	//nolint:gosec // G204: fixed git binary, no shell; "--" keeps the URL from being read as an option.
	cmd := exec.CommandContext(ctx, "git", "clone", "--quiet", "--depth=1", "--", url, dir)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("%w %s: %w: %s", errThemeRepoClone, url, err, strings.TrimSpace(string(out)))
	}
	return dir, cleanup, nil
}

// findThemeBundles returns what to import from src: src itself when it is an
// archive or a bundle directory, else each bundle directory directly inside it
// (a theme repository). Themes come before wallpaper packs, so a pack for a
// theme from the same repository finds that theme installed.
func findThemeBundles(src string) []string {
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() || isBundleDir(src) {
		return []string{src}
	}
	themes, packs := bundleSubdirs(src)
	if len(themes)+len(packs) == 0 {
		return []string{src}
	}
	slices.Sort(themes)
	slices.Sort(packs)
	return append(themes, packs...)
}

// bundleSubdirs splits the visible directories directly inside src into theme
// bundles and wallpaper packs; anything else (README, .git) is ignored.
func bundleSubdirs(src string) (themes, packs []string) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return nil, nil
	}
	for _, e := range entries {
		dir := filepath.Join(src, e.Name())
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		switch {
		case fileExists(filepath.Join(dir, "theme.json")):
			themes = append(themes, dir)
		case fileExists(filepath.Join(dir, "pack.json")):
			packs = append(packs, dir)
		}
	}
	return themes, packs
}

func isBundleDir(dir string) bool {
	return fileExists(filepath.Join(dir, "theme.json")) || fileExists(filepath.Join(dir, "pack.json"))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
