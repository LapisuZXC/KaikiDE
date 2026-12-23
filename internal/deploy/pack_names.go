package deploy

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"
)

// checkPackNames refuses a pack that has a control character in the name of
// any file or directory. The paths are printed in the plan the user agrees to,
// where an escape sequence or a carriage return could hide a line of it, so
// this runs before anything else reads the pack. It covers the whole pack and
// not only what the modules read: a symlink inside the pack can point at any
// part of it.
func checkPackNames(rootReal string) error {
	return filepath.WalkDir(rootReal, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidPack, err)
		}
		if rel, relErr := filepath.Rel(rootReal, path); relErr == nil && hasControlChar(rel) {
			return controlCharError(rel)
		}
		return nil
	})
}

func hasControlChar(name string) bool {
	return strings.ContainsFunc(name, unicode.IsControl)
}

func controlCharError(name string) error {
	return fmt.Errorf("%w: %q has a control character in its name", ErrInvalidPack, name)
}
