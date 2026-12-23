// Package atomicfile replaces a user's file in one step.
package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/google/renameio/v2"
)

// maxLinks bounds a chain of links; Linux gives up after 40 as well.
const maxLinks = 40

// ErrTooManyLinks reports a chain of symbolic links that does not end.
var ErrTooManyLinks = errors.New("too many symbolic links")

// Write replaces path with data, creating its folder. An existing file keeps its
// mode; perm is for a new one. A symbolic link stays a link and the file it points
// to is replaced: people link their config out of a dotfiles repository, and a
// rename over the link would detach it without a word.
func Write(path string, data []byte, perm os.FileMode) error {
	target, err := resolve(filepath.Clean(path))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return fmt.Errorf("create the folder of %s: %w", path, err)
	}
	return renameio.WriteFile(target, data, perm)
}

// resolve follows path while it is a link. Unlike filepath.EvalSymlinks it also
// follows a link whose target does not exist yet.
func resolve(path string) (string, error) {
	start := path
	for range maxLinks {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return path, nil
		}
		next, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(next) {
			// ".." in a link counts from the real folder, which may itself be linked.
			dir, err := filepath.EvalSymlinks(filepath.Dir(path))
			if err != nil {
				return "", err
			}
			next = filepath.Join(dir, next)
		}
		path = next
	}
	return "", fmt.Errorf("%s: %w", start, ErrTooManyLinks)
}
