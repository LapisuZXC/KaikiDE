// Package receipt records what one config pack installed: a JSON file per pack
// that names the files the pack owns, the hash of each as it was written and a
// copy of what it replaced. A snapshot can undo a run; only a receipt can say
// later which pack a file belongs to and whether the user changed it since.
package receipt

import (
	"errors"
	"os"
	"strings"
)

const (
	// Format is the version of the receipt file this KaikiDE writes and the
	// newest it reads.
	Format = 1

	// StatusPending marks a receipt whose apply has not finished: some of its
	// files may not be written yet.
	StatusPending = "pending"
	// StatusInstalled marks a receipt whose files were all written.
	StatusInstalled = "installed"

	// fallbackName stands for a pack whose name has no usable character.
	fallbackName = "pack"
	// maxDerivedName and maxName keep the file name well under what file
	// systems accept.
	maxDerivedName = 64
	maxName        = 128
)

var (
	// ErrInvalidName is returned for a pack name that is not one plain path segment.
	ErrInvalidName = errors.New("invalid pack receipt name")
	// ErrUnreadable is returned for a receipt this KaikiDE cannot read. Such a
	// file is left as it is: it may be from a newer KaikiDE.
	ErrUnreadable = errors.New("unreadable pack receipt")
)

// Receipt is the record of one pack.
type Receipt struct {
	Format      int    `json:"format"`
	Status      string `json:"status"`
	Name        string `json:"name"`
	PackVersion string `json:"pack_version,omitempty"`
	// Source is the directory, archive or git URL the pack came from, and Pack
	// the folder of packs/ in it when it is a shared repository.
	Source  string `json:"source,omitempty"`
	Pack    string `json:"pack,omitempty"`
	Enabled bool   `json:"enabled"`
	Files   []File `json:"files"`
	// CreatedDirs are the directories the pack's files needed and that did not
	// exist before, deepest first.
	CreatedDirs []string `json:"created_dirs,omitempty"`
	// ConfigSkipped are the config/<dir> directories the pack stayed out of.
	ConfigSkipped []string `json:"config_skipped,omitempty"`
	// LostTo are the packs that took files of this one over.
	LostTo []string `json:"lost_to,omitempty"`
}

// File is one file a pack owns.
type File struct {
	Path   string `json:"path"`
	Module string `json:"module"`
	// SHA256 is the content the pack wrote; another hash on disk means the
	// file was changed since.
	SHA256 string `json:"sha256"`
	// Prior is what the pack replaced; nil when there was no file.
	Prior *Prior `json:"prior,omitempty"`
}

// Prior names a saved copy by its content, so a receipt holds no path that
// could lead out of the pack's own directory.
type Prior struct {
	SHA256 string      `json:"sha256"`
	Mode   os.FileMode `json:"mode"`
}

// Unreadable is a receipt that exists and cannot be read.
type Unreadable struct {
	Name string
	Err  error
}

// ValidName accepts lowercase letters, digits and '-', not starting with '-'.
func ValidName(name string) bool {
	if name == "" || name[0] == '-' || len(name) > maxName {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return !isNameRune(r) })
}

func isNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-'
}

// NameFrom turns any text, such as a folder name, into a valid name.
func NameFrom(raw string) string {
	parts := strings.FieldsFunc(strings.ToLower(raw), func(r rune) bool { return r == '-' || !isNameRune(r) })
	name := strings.Join(parts, "-")
	if len(name) > maxDerivedName {
		name = strings.TrimRight(name[:maxDerivedName], "-")
	}
	if name == "" {
		return fallbackName
	}
	return name
}
