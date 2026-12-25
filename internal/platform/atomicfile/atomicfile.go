// Package atomicfile replaces a user's file in one step.
package atomicfile

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// tempMark is in the name of every file Write has not finished: a run that is
// killed leaves it behind, and it must not pass for one of the user's.
const tempMark = ".kaiki-tmp-"

// maxTempBase leaves room for the rest of the name: a file name has 255 bytes.
const maxTempBase = 200

var tempName = regexp.MustCompile(`^\..+\.kaiki-tmp-[0-9a-f]{16}$`)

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
	mode := perm
	existing, err := os.Lstat(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil {
		mode = existing.Mode().Perm()
	}
	// Created with the mode, not changed to it later, so that the umask counts.
	var id [8]byte
	_, _ = rand.Read(id[:]) // never fails
	tmp := filepath.Join(filepath.Dir(target), tempPrefix(filepath.Base(target))+hex.EncodeToString(id[:]))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode) //nolint:gosec // G304: next to the file the caller names
	if err != nil {
		return err
	}
	if err := errors.Join(fill(f, data, existing), f.Close()); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// fill writes f to the disk before it takes the place of the old file: after a
// crash a renamed file could otherwise be empty.
func fill(f *os.File, data []byte, existing fs.FileInfo) error {
	if existing != nil {
		if err := setMode(f, existing.Mode().Perm()); err != nil {
			return err
		}
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}

// setMode undoes what the umask took off the mode. Some file systems refuse any
// chmod, so there is none when the mode is right.
func setMode(f *os.File, mode fs.FileMode) error {
	info, err := f.Stat()
	if err != nil || info.Mode().Perm() == mode {
		return err
	}
	return f.Chmod(mode)
}

func tempPrefix(base string) string {
	if len(base) > maxTempBase {
		base = base[:maxTempBase]
	}
	return "." + base + tempMark
}

// IsTemp reports whether name, without a folder, is what Write calls a file it
// has not finished.
func IsTemp(name string) bool { return tempName.MatchString(name) }

// Leftovers lists the unfinished files that a Write of path which was killed left
// next to it. It goes by the name; whoever deletes one looks inside first.
func Leftovers(path string) []string {
	dir, prefix := filepath.Dir(path), tempPrefix(filepath.Base(path))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var found []string
	for _, e := range entries {
		if e.Type().IsRegular() && IsTemp(e.Name()) && strings.HasPrefix(e.Name(), prefix) {
			found = append(found, filepath.Join(dir, e.Name()))
		}
	}
	return found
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
