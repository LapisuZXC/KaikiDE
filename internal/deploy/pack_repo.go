package deploy

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// repoPacksDir is where a shared repository keeps its packs, one per folder.
// The top level stays free for what else the repository carries, such as the
// theme bundles kaiki theme import takes from it.
const repoPacksDir = "packs"

// PackInfo describes one pack of a shared repository: the folder name that
// --pack takes, and what its pack.json says about it.
type PackInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	PackVersion string `json:"pack_version,omitempty"`
}

// ValidatePackName accepts only a name that is one plain path segment. The
// name comes from the command line and is joined to the path of a clone, so
// separators, dots and anything a shell or a terminal could read differently
// are refused outright rather than cleaned.
func ValidatePackName(name string) error {
	if !isPackName(name) {
		return fmt.Errorf("%w: pack name %q: use lowercase letters, digits and '-', starting with a letter or a digit", ErrInvalidPack, name)
	}
	return nil
}

func isPackName(name string) bool {
	if name == "" || name[0] == '-' {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// ListPacks reads the packs of a shared repository at path (a directory or an
// archive), sorted by name. A source without packs/ has none.
func ListPacks(path string) ([]PackInfo, error) {
	rootReal, _, _, cleanup, err := preparePackRoot(path)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	names, _, err := repoPackNames(rootReal)
	if err != nil {
		return nil, err
	}
	packs := make([]PackInfo, 0, len(names))
	for _, name := range names {
		packRoot, err := repoPackRoot(rootReal, name)
		if err != nil {
			return nil, err
		}
		manifest, _, err := loadPackManifest(packRoot)
		if err != nil {
			return nil, fmt.Errorf("%s/%s: %w", repoPacksDir, name, err)
		}
		packs = append(packs, PackInfo{Name: name, Description: manifest.Description, PackVersion: manifest.PackVersion})
	}
	return packs, nil
}

// repoPackNames lists the folders of packs/ that hold a pack.json and have a
// name --pack accepts, and reports whether packs/ exists at all. Requiring the
// manifest keeps a stray folder from being applied as a legacy pack.
func repoPackNames(rootReal string) ([]string, bool, error) {
	_, entries, ok, err := readSafePackDir(rootReal, repoPacksDir)
	if err != nil || !ok {
		return nil, false, err
	}
	var names []string
	for _, e := range entries {
		if !isPackName(e.Name()) {
			continue
		}
		_, found, err := safePackFile(rootReal, filepath.Join(rootReal, repoPacksDir, e.Name(), "pack.json"))
		if err != nil {
			return nil, false, err
		}
		if found {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names, true, nil
}

// repoPackRoot resolves packs/<name> inside the repository. The result becomes
// the pack root for every later check, so the selected pack can reach neither
// its neighbours nor the rest of the clone through a symlink.
func repoPackRoot(rootReal, name string) (string, error) {
	if err := ValidatePackName(name); err != nil {
		return "", err
	}
	names, hasDir, err := repoPackNames(rootReal)
	if err != nil {
		return "", err
	}
	if !hasDir {
		return "", fmt.Errorf("%w: no pack %q: the source has no %s/ directory, so it is a single pack; apply it without --pack", ErrInvalidPack, name, repoPacksDir)
	}
	if !slices.Contains(names, name) {
		return "", fmt.Errorf("%w: no pack %q in %s/ (%s)", ErrInvalidPack, name, repoPacksDir, availablePacks(names))
	}
	packRoot, ok, err := safePackDir(rootReal, filepath.Join(rootReal, repoPacksDir, name))
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%w: %s/%s is not a directory", ErrInvalidPack, repoPacksDir, name)
	}
	return packRoot, nil
}

// requirePackChoice refuses a shared repository applied as a whole. Without
// it such a source would pass as an empty legacy pack and "apply" nothing,
// which reads as success.
func requirePackChoice(rootReal string) error {
	names, _, err := repoPackNames(rootReal)
	if err != nil || len(names) == 0 {
		return err
	}
	return fmt.Errorf("%w: no pack.json at the root, but %s/ holds packs: choose one with --pack <name> (%s)", ErrInvalidPack, repoPacksDir, availablePacks(names))
}

func availablePacks(names []string) string {
	if len(names) == 0 {
		return "it holds no packs"
	}
	return "available: " + strings.Join(names, ", ")
}
