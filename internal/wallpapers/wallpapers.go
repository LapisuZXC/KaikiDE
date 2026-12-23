// Package wallpapers is the one definition of which wallpapers a theme has, so
// the hub's list, the cycle, the theme switch and an export never disagree.
package wallpapers

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/LapisuZXC/KaikiDE/internal/platform/imgmeta"
)

// File is one wallpaper of a theme.
type File struct {
	Name string
	Path string
	// System marks a file the package installed, not the user's own.
	System bool
}

// List returns the wallpapers of a theme by name: the files the package
// installed in systemRoot/<theme> together with the user's own in
// userRoot/<theme>. Of two files with one name the user's wins. An empty root
// or a missing directory has no files.
func List(userRoot, systemRoot, themeID string) ([]File, error) {
	out, err := scan(userRoot, themeID)
	if err != nil {
		return nil, err
	}
	system, err := scan(systemRoot, themeID)
	if err != nil {
		return nil, err
	}
	for _, f := range system {
		if !slices.ContainsFunc(out, func(u File) bool { return u.Name == f.Name }) {
			f.System = true
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b File) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

func scan(root, themeID string) ([]File, error) {
	if root == "" {
		return nil, nil
	}
	dir := filepath.Join(root, themeID)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read wallpapers %s: %w", dir, err)
	}
	var out []File
	for _, e := range entries {
		if !e.IsDir() && isWallpaperName(e.Name()) {
			out = append(out, File{Name: e.Name(), Path: filepath.Join(dir, e.Name())})
		}
	}
	return out, nil
}

// isWallpaperName leaves out a name that could break out of a line: the path
// ends up in configs without quoting, such as hyprlock.conf.
func isWallpaperName(name string) bool {
	return !strings.HasPrefix(name, ".") &&
		!strings.Contains(name, `\`) &&
		!strings.ContainsFunc(name, unicode.IsControl) &&
		imgmeta.IsSupportedExt(filepath.Ext(name))
}
