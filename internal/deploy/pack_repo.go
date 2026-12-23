package deploy

import (
	"fmt"
	"os"
	"path/filepath"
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
	// Modules are the modules the pack has files for, ConfigDirs the
	// ~/.config directories its config module writes and Plugins the
	// plugins it installs.
	Modules    []string `json:"modules,omitempty"`
	ConfigDirs []string `json:"config_dirs,omitempty"`
	Plugins    []string `json:"plugins,omitempty"`
	// Error says why the pack cannot be applied; the rest is then empty.
	Error string `json:"error,omitempty"`
}

// PackListing is what a source offers to --pack.
type PackListing struct {
	Packs []PackInfo
	// Skipped are folders of packs/ whose names --pack would never accept.
	Skipped []string
	// SinglePack marks a source that is one pack itself, with pack.json at
	// its root and no packs/.
	SinglePack bool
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
// archive), sorted by name. A pack that cannot be applied is listed with its
// error, so one pack in a newer format does not hide the others.
func ListPacks(path string) (PackListing, error) {
	rootReal, _, _, cleanup, err := preparePackRoot(path)
	if err != nil {
		return PackListing{}, err
	}
	defer cleanup()
	repo, err := scanRepoPacks(rootReal)
	if err != nil {
		return PackListing{}, err
	}
	listing := PackListing{Packs: make([]PackInfo, 0, len(repo.packs)), Skipped: repo.skipped}
	for _, p := range repo.packs {
		if p.err != nil {
			p.info.Error = p.err.Error()
		}
		listing.Packs = append(listing.Packs, p.info)
	}
	if !repo.hasDir {
		_, listing.SinglePack, _ = safePackFile(rootReal, filepath.Join(rootReal, "pack.json"))
	}
	return listing, nil
}

// repoPack is one folder of packs/ with a pack.json. root is where it lives;
// err is set when it cannot be applied.
type repoPack struct {
	info PackInfo
	root string
	err  error
}

type repoPacks struct {
	hasDir  bool
	packs   []repoPack
	skipped []string
}

// available names the packs that can be applied, for error messages.
func (r repoPacks) available() string {
	var names []string
	for _, p := range r.packs {
		if p.err == nil {
			names = append(names, p.info.Name)
		}
	}
	if len(names) == 0 {
		return "it holds no packs that can be applied"
	}
	return "available: " + strings.Join(names, ", ")
}

// scanRepoPacks reads packs/ once for every caller. Only the folder itself
// failing to read is an error: a bad entry is kept as a broken pack, because
// in a shared repository the packs belong to different people and one of them
// must not take the others down.
func scanRepoPacks(rootReal string) (repoPacks, error) {
	packsDir, entries, ok, err := readSafePackDir(rootReal, repoPacksDir)
	if err != nil || !ok {
		return repoPacks{}, err
	}
	repo := repoPacks{hasDir: true}
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasPrefix(name, "."), e.Type().IsRegular():
		case !isPackName(name):
			repo.skipped = append(repo.skipped, name)
		default:
			if p, isPack := readRepoPack(packsDir, name, e.Type()); isPack {
				repo.packs = append(repo.packs, p)
			}
		}
	}
	return repo, nil
}

// readRepoPack reads packs/<name>. The folder must be a real directory: a
// symlink could point out of the clone, at a neighbour or at the whole
// repository, and the folder then becomes the root every other check trusts.
// That root also bounds pack.json, so a manifest linked from elsewhere is
// refused like any other file of the pack. A folder without pack.json is not
// a pack, which keeps a stray one from applying as a manifest-less pack.
func readRepoPack(packsDir, name string, mode os.FileMode) (repoPack, bool) {
	p := repoPack{info: PackInfo{Name: name}, root: filepath.Join(packsDir, name)}
	if mode&os.ModeSymlink != 0 {
		p.err = fmt.Errorf("%w: %s/%s is a symlink; a pack must be a real folder", ErrInvalidPack, repoPacksDir, name)
		return p, true
	}
	if !mode.IsDir() {
		return p, false
	}
	_, found, err := safePackFile(p.root, filepath.Join(p.root, "pack.json"))
	if err == nil && !found {
		return p, false
	}
	var manifest PackManifest
	if err == nil {
		manifest, _, err = loadPackManifest(p.root)
	}
	if err != nil {
		p.err = fmt.Errorf("%s/%s: %w", repoPacksDir, name, err)
		return p, true
	}
	p.info.Description = strings.TrimSpace(manifest.Description)
	p.info.PackVersion = strings.TrimSpace(manifest.PackVersion)
	contents, err := packContents(p.root, manifest)
	if err != nil {
		p.info = PackInfo{Name: name}
		p.err = fmt.Errorf("%s/%s: %w", repoPacksDir, name, err)
		return p, true
	}
	p.info.Modules, p.info.ConfigDirs, p.info.Plugins = contents.Modules, contents.ConfigDirs, contents.Plugins
	return p, true
}

// repoPackRoot finds packs/<name> inside the repository. The result becomes
// the pack root for every later check, so the selected pack can reach neither
// its neighbours nor the rest of the clone through a symlink.
func repoPackRoot(rootReal, name string) (string, error) {
	if err := ValidatePackName(name); err != nil {
		return "", err
	}
	repo, err := scanRepoPacks(rootReal)
	if err != nil {
		return "", err
	}
	if !repo.hasDir {
		return "", fmt.Errorf("%w: no pack %q: the source has no %s/ directory, so it is a single pack; apply it without --pack", ErrInvalidPack, name, repoPacksDir)
	}
	for _, p := range repo.packs {
		if p.info.Name == name {
			return p.root, p.err
		}
	}
	return "", fmt.Errorf("%w: no pack %q in %s/ (%s)", ErrInvalidPack, name, repoPacksDir, repo.available())
}

// requirePackChoice refuses a shared repository applied as a whole. Without
// it such a source would pass as an empty legacy pack and "apply" nothing,
// which reads as success. The hint names the full command because the legacy
// kaiki deploy pack reaches here too and has no --pack.
func requirePackChoice(rootReal string) error {
	repo, err := scanRepoPacks(rootReal)
	if err != nil || len(repo.packs) == 0 {
		return err
	}
	return fmt.Errorf("%w: no pack.json at the root, but %s/ holds packs: apply one with kaiki pack apply --pack <name> (%s)", ErrInvalidPack, repoPacksDir, repo.available())
}
