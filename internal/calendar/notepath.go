package calendar

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// notePaths finds the notes of one vault for one request. Every path is checked
// against leaving the vault or entering _private; a month asks for 31 notes in
// the same few folders, so what a folder resolves to is kept. It must not
// outlive the request: a folder can become a link at any time.
type notePaths struct {
	root     string
	dir      string
	format   dailyFormat
	resolved map[string]resolvedPath
}

type resolvedPath struct {
	path string
	err  error
}

func newNotePaths(v Vault) (*notePaths, error) {
	dir, err := DailyFolderPath(v)
	if err != nil {
		return nil, err
	}
	return &notePaths{
		root:     filepath.Clean(v.Path),
		dir:      dir,
		format:   parseDailyFormat(v.DailyFormat),
		resolved: make(map[string]resolvedPath),
	}, nil
}

// find returns the path of a day's note, see DailyNotePath.
func (p *notePaths) find(date time.Time) (string, error) {
	isoPath, isoExists, err := p.safe(date.Format(isoDay))
	if err != nil {
		return "", err
	}
	name, ok := p.format.note(date)
	if !ok || isoExists {
		return isoPath, nil
	}
	path, _, err := p.safe(name)
	return path, err
}

// safe checks the note called name the way verifySafeContainedPath checks any
// path, and reports whether the note exists.
func (p *notePaths) safe(name string) (full string, found bool, err error) {
	full = filepath.Join(p.dir, name+".md")
	if !isContainedWithin(p.root, full) {
		return "", false, unsafePathError(full)
	}
	root := p.resolveFolder(p.root)
	if root.err != nil {
		return "", false, fmt.Errorf("%w: resolve vault root: %w", ErrUnsafePath, root.err)
	}
	target, found, err := p.resolveNote(full)
	if err != nil {
		return "", false, fmt.Errorf("%w: resolve target path: %w", ErrUnsafePath, err)
	}
	if !isContainedWithin(root.path, target) {
		return "", false, unsafeLinkError(full)
	}
	return full, found, nil
}

// resolveNote looks at the note itself every time, and follows it when it is a
// link: only its folder is taken from an earlier look.
func (p *notePaths) resolveNote(full string) (target string, found bool, err error) {
	folder := p.resolveFolder(filepath.Dir(full))
	if folder.err != nil {
		return "", false, folder.err
	}
	target = filepath.Join(folder.path, filepath.Base(full))
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return target, false, nil
	case err != nil:
		return "", false, err
	case info.Mode()&os.ModeSymlink != 0:
		target, err = resolveDeepestSymlinks(full)
		return target, err == nil, err
	}
	return target, true, nil
}

func (p *notePaths) resolveFolder(dir string) resolvedPath {
	r, known := p.resolved[dir]
	if !known {
		r.path, r.err = resolveDeepestSymlinks(dir)
		p.resolved[dir] = r
	}
	return r
}

func unsafePathError(target string) error {
	return fmt.Errorf("%w: %q escapes vault root or touches _private", ErrUnsafePath, target)
}

func unsafeLinkError(target string) error {
	return fmt.Errorf("%w: symlink %q escapes vault root or touches _private", ErrUnsafePath, target)
}
