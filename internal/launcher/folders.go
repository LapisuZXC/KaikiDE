package launcher

import (
	"io/fs"
	"path/filepath"
	"strings"
)

const separator = string(filepath.Separator)

// desktopFiles lists the entries below root, in linked folders too: dotfiles are
// often kept so. Each folder is read once, under its own name when it has one
// here.
func desktopFiles(root string) []string {
	place, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil
	}
	w := folders{seen: map[string]bool{}}
	w.read(root)
	for len(w.links) > 0 {
		link := w.links[0]
		w.links = w.links[1:]
		to, err := filepath.EvalSymlinks(link)
		// A link out to a folder around root is none of ours.
		if err == nil && !strings.HasPrefix(place+separator, to+separator) {
			w.read(link)
		}
	}
	return w.files
}

// folders is a walk that puts the links it meets aside.
type folders struct {
	seen         map[string]bool
	files, links []string
}

func (w *folders) read(dir string) {
	// With the separator at its end WalkDir enters a link.
	_ = filepath.WalkDir(dir+separator, w.visit)
}

func (w *folders) visit(path string, d fs.DirEntry, err error) error {
	switch {
	case err != nil: // an unreadable folder costs itself
	case d.IsDir():
		folder, err := filepath.EvalSymlinks(path)
		if err != nil || w.seen[folder] {
			return fs.SkipDir
		}
		w.seen[folder] = true
	case strings.HasSuffix(path, ".desktop"):
		w.files = append(w.files, path)
	case d.Type()&fs.ModeSymlink != 0:
		w.links = append(w.links, path)
	}
	return nil
}

// entryID is the desktop file ID: the path below applications/, with dashes.
func entryID(root, path string) string {
	rel := strings.TrimPrefix(strings.TrimPrefix(path, root), string(filepath.Separator))
	return strings.TrimSuffix(strings.ReplaceAll(rel, string(filepath.Separator), "-"), ".desktop")
}
