package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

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
