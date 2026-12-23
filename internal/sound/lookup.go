package sound

import (
	"bufio"
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// fallbackTheme is the theme every lookup ends with, by the
	// specification.
	fallbackTheme = "freedesktop"
	// defaultProfile is the directory of a theme without an index.theme.
	defaultProfile = "stereo"
	disabledExt    = ".disabled"
)

// Errors of a theme lookup.
var (
	ErrNotFound = errors.New("no such sound in the theme")
	// ErrDisabled is a <name>.disabled file: the theme switches the sound
	// off, and the lookup must not fall back to another theme.
	ErrDisabled = errors.New("the theme disables this sound")
)

// Finder looks sounds up in freedesktop sound themes (Sound Theme
// Specification 0.2). DataDirs are the XDG data directories in order of
// preference; each may hold sounds/<theme>/. A relative one is skipped, as
// the base directory specification says: an empty entry of XDG_DATA_DIRS
// would otherwise search the working directory.
//
// Two parts of the specification are left out: per-locale directories, and
// choosing between output profiles (a theme's directories are searched in
// the order its index.theme lists them).
type Finder struct {
	DataDirs []string
}

// soundExts is the specification's order, after the .disabled marker.
func soundExts() []string { return []string{".oga", ".ogg", ".wav"} }

// HasTheme reports whether any data directory holds the theme.
func (f Finder) HasTheme(theme string) bool {
	return len(f.themeDirs(theme)) > 0
}

// Themes lists the installed themes by name, sorted: every directory under
// a data directory's sounds/ that has an index.theme or the stereo/
// directory a theme without one is searched in.
func (f Finder) Themes() []string {
	seen := map[string]bool{}
	for _, base := range f.DataDirs {
		if !filepath.IsAbs(base) {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(base, "sounds"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			dir := filepath.Join(base, "sounds", e.Name())
			if validTheme(e.Name()) && (isFile(filepath.Join(dir, "index.theme")) || isDir(filepath.Join(dir, defaultProfile))) {
				seen[e.Name()] = true
			}
		}
	}
	// Never nil: the list goes into the status as a JSON array.
	themes := slices.AppendSeq(make([]string, 0, len(seen)), maps.Keys(seen))
	slices.Sort(themes)
	return themes
}

// Find returns the file for a sound name in a theme. A name that is not
// found is cut at its last "-" and tried again (message-new-instant, then
// message-new, then message); each name is tried in the theme, the themes
// it inherits, and freedesktop last.
func (f Finder) Find(theme, name string) (string, error) {
	chain := f.chain(theme)
	for n := name; n != ""; n = truncate(n) {
		for _, t := range chain {
			path, err := f.inTheme(t, n)
			if !errors.Is(err, ErrNotFound) {
				return path, err
			}
		}
	}
	return "", ErrNotFound
}

// truncate cuts the name at its last "-"; a name without one is exhausted.
func truncate(name string) string {
	i := strings.LastIndex(name, "-")
	if i < 0 {
		return ""
	}
	return name[:i]
}

// chain lists the theme, then its parents depth first, then freedesktop.
// A theme that inherits itself, directly or not, is visited once.
func (f Finder) chain(theme string) []string {
	var out []string
	seen := map[string]bool{fallbackTheme: true}
	var visit func(string)
	visit = func(t string) {
		if seen[t] || !validTheme(t) {
			return
		}
		seen[t] = true
		out = append(out, t)
		for _, parent := range f.index(t).inherits {
			visit(parent)
		}
	}
	visit(theme)
	return append(out, fallbackTheme)
}

func (f Finder) themeDirs(theme string) []string {
	var dirs []string
	for _, base := range f.DataDirs {
		if !filepath.IsAbs(base) {
			continue
		}
		dir := filepath.Join(base, "sounds", theme)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// inTheme searches one theme. The .disabled marker is checked first in each
// directory, so a user's theme can switch off a sound it inherits.
func (f Finder) inTheme(theme, name string) (string, error) {
	profiles := f.index(theme).directories
	for _, dir := range f.themeDirs(theme) {
		for _, profile := range profiles {
			base := filepath.Join(dir, profile, name)
			if isFile(base + disabledExt) {
				return "", ErrDisabled
			}
			for _, ext := range soundExts() {
				if isFile(base + ext) {
					return base + ext, nil
				}
			}
		}
	}
	return "", ErrNotFound
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// themeIndex is what the lookup needs from an index.theme.
type themeIndex struct {
	inherits    []string
	directories []string
}

// index reads the first index.theme found for the theme, as the
// specification says. A theme without one is searched in stereo/ only.
func (f Finder) index(theme string) themeIndex {
	idx := themeIndex{directories: []string{defaultProfile}}
	for _, dir := range f.themeDirs(theme) {
		raw, err := os.ReadFile(filepath.Join(dir, "index.theme")) //nolint:gosec // G304: a theme directory under an XDG data dir; the name passed validTheme
		if err != nil {
			continue
		}
		parseIndex(bufio.NewScanner(bytes.NewReader(raw)), &idx)
		break
	}
	return idx
}

// parseIndex reads Inherits and Directories from the [Sound Theme] section.
func parseIndex(lines *bufio.Scanner, idx *themeIndex) {
	inSection := false
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if strings.HasPrefix(line, "[") {
			inSection = line == "[Sound Theme]"
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !inSection || !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Inherits":
			idx.inherits = splitList(value)
		case "Directories":
			if dirs := safeDirs(splitList(value)); len(dirs) > 0 {
				idx.directories = dirs
			}
		}
	}
}

func splitList(value string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' }) {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// safeDirs drops directories that would leave the theme: an index.theme is
// third-party data.
func safeDirs(dirs []string) []string {
	var out []string
	for _, d := range dirs {
		if filepath.IsLocal(d) {
			out = append(out, d)
		}
	}
	return out
}
