// Package receipt records what one config pack installed: a JSON file per pack
// that names the files the pack owns, the hash of each as it was written and a
// copy of what it replaced. A snapshot can undo a run; only a receipt can say
// later which pack a file belongs to and whether the user changed it since.
package receipt

import (
	"errors"
	"os"
	"slices"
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

	// OffSuffix is added to the name of a file that is switched off. Hyprland's
	// loader takes only names that end in .lua.
	OffSuffix = ".off"
	hyprExt   = ".lua"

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
	Source string `json:"source,omitempty"`
	Pack   string `json:"pack,omitempty"`
	// Enabled is false for a pack that was switched off. While Switching is set
	// it is what the pack is being switched to.
	Enabled bool   `json:"enabled"`
	Files   []File `json:"files"`
	// CreatedDirs are the directories the pack's files needed and that did not
	// exist before, deepest first.
	CreatedDirs []string `json:"created_dirs,omitempty"`
	// ConfigSkipped are the config/<dir> directories the pack stayed out of.
	ConfigSkipped []string `json:"config_skipped,omitempty"`
	// ConfigDirs are the config/<dir> directories the pack went into although
	// the user had files there.
	ConfigDirs []ConfigDir `json:"config_dirs,omitempty"`
	// LostTo are the packs that took files of this one over.
	LostTo []string `json:"lost_to,omitempty"`
	// ListsRecorded says Lists is complete. A receipt from before it existed
	// cannot tell which package names the pack brought.
	ListsRecorded bool   `json:"lists_recorded,omitempty"`
	Lists         []List `json:"lists,omitempty"`
	// Offers are the versions of the pack kept for files the user had changed.
	Offers []Offer `json:"offers,omitempty"`
	// Removing is the snapshot of a removal that has started. Until it is done
	// the receipt is pending.
	Removing string `json:"removing,omitempty"`
	// Switching is the snapshot of a switch on or off that has started. Until it
	// is done a file with Off set may stand in either place.
	Switching string `json:"switching,omitempty"`
	// Open are the modules that an apply has started on and not finished.
	Open []string `json:"open,omitempty"`
}

// Offer is the pack's version of a file that was not written, as the user had
// changed theirs. It is kept as As in the pack's own directory of new versions.
type Offer struct {
	Path   string `json:"path"`
	Module string `json:"module"`
	As     string `json:"as"`
	SHA256 string `json:"sha256"`
}

// ConfigDir is a directory the pack shares with files of the user's.
type ConfigDir struct {
	Path string `json:"path"`
	// Beside are the files that were there before the pack and that it did not
	// replace, relative to Path.
	Beside []string `json:"beside,omitempty"`
}

// List is what the pack did to a package list, which no pack owns. Lines are
// kept as they stand in the file, comments included.
type List struct {
	Path string `json:"path"`
	// Lines is all the pack brought, Added the part that was not there before.
	Lines []string `json:"lines"`
	Added []string `json:"added,omitempty"`
	// Dropped are the lines a pack with "strategy": "replace" took out.
	Dropped []string `json:"dropped,omitempty"`
}

// File is one file a pack owns.
type File struct {
	Path   string `json:"path"`
	Module string `json:"module"`
	// SHA256 is the content the pack wrote; another hash on disk means the
	// file was changed since. For a file the user had changed already it is the
	// version of the pack that was held back.
	SHA256 string `json:"sha256"`
	// Earlier are the pack's versions that an unfinished apply replaces: until it
	// is done, the file may still hold one of them.
	Earlier []string `json:"earlier,omitempty"`
	// Prior is what the pack replaced; nil when there was no file.
	Prior *Prior `json:"prior,omitempty"`
	// TakenFrom is the record of the pack that owned the file before, for a
	// file that was taken over. It goes back there when this pack is removed.
	TakenFrom *Taken `json:"taken_from,omitempty"`
	// Off says the file was put out of use with its pack: a Hyprland file stands
	// at Path + OffSuffix, and a plugin is in the set of disabled ones because of
	// the pack, not because the user switched it off.
	Off bool `json:"off,omitempty"`
}

// Wrote reports whether sum is content the pack put into the file.
func (f File) Wrote(sum string) bool {
	return sum == f.SHA256 || slices.Contains(f.Earlier, sum)
}

// Original reports whether sum is what stood there before the pack. While an
// apply is unfinished Wrote takes it for expected, but it is not KaikiDE's.
func (f File) Original(sum string) bool {
	return f.Prior != nil && f.Prior.SHA256 == sum && sum != f.SHA256
}

// Standing is where the file is on disk, which for a Hyprland file that is
// switched off is not Path.
func (f File) Standing() string {
	if f.Off && strings.HasSuffix(f.Path, hyprExt) {
		return f.Path + OffSuffix
	}
	return f.Path
}

// Taken is a file as the receipt of Pack had it.
type Taken struct {
	Pack string `json:"pack"`
	File File   `json:"file"`
	// Edited says the user had changed the file by the time it was taken over,
	// so what stood there was not only Pack's.
	Edited bool `json:"edited,omitempty"`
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
