package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// packConfigDir holds one directory per app: config/<dir>/** goes to
	// ~/.config/<dir>/**.
	packConfigDir = "config"
	// A config file is text; the cap keeps a pack from filling the disk or
	// the memory of the process that reads each file whole.
	maxConfigFileBytes = 16 << 20
	maxConfigDepth     = 32
)

// configDirName keeps a directory name to one plain path segment that prints
// safely in the plan and in --replace-config=<dir>.
var configDirName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// deniedConfigDirs are the ~/.config directories no pack may write, by
// lower-cased name, with the reason shown to the user. The user's consent
// covers an app's config, which runs when they start that app; it does not
// cover what runs or is trusted without them doing anything. --replace-config
// does not lift this.
func deniedConfigDirs() map[string]string {
	groups := []struct {
		reason string
		dirs   []string
	}{
		{"KaikiDE and its other pack modules own it", []string{"kaiki", "hypr", "waybar", "quickshell"}},
		{"it starts programs or changes the whole session", []string{
			"systemd", "autostart", "environment.d", "uwsm", "xdg-desktop-portal", "dbus-1",
			"pipewire", "wireplumber", "pulse", "dconf", "plasma-workspace",
			// systemd-tmpfiles --user applies user-tmpfiles.d at every login
			// and can create or write any file in the home directory, which
			// would reach every other directory refused here.
			"user-tmpfiles.d", "autostart-scripts", "xdg-desktop-portal-wlr",
		}},
		{"it is read by every shell that starts", []string{
			"bash", "zsh", "fish", "nushell", "elvish", "xonsh", "powershell",
			"direnv", "blesh", "mise", // hooked into the prompt of a shell that uses them
		}},
		{"it holds credentials or decides what gets installed and run", []string{
			"git", "gh", "glab", "glab-cli", "gcloud", "gnupg", "ssh", "pacman", "paru", "yay", "pikaur", "nix", "pip",
			"containers", "docker", "rclone", "keepassxc", "1password", "op", "bitwarden",
			"go", "npm", "uv", "jj", "syncthing", "kdeconnect", "sops", "age",
		}},
		{"it is a browser profile", []string{"chromium", "google-chrome", "bravesoftware", "vivaldi", "microsoft-edge", "mozilla"}},
	}
	denied := make(map[string]string)
	for _, g := range groups {
		for _, dir := range g.dirs {
			denied[dir] = g.reason
		}
	}
	return denied
}

// packConfigDirs lists the directories under config/ after checking each
// name. Anything else at that level makes the pack invalid: a loose file
// would be a write straight into ~/.config.
func packConfigDirs(rootReal string) ([]string, error) {
	info, err := os.Lstat(filepath.Join(rootReal, packConfigDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: %s/ must be a real directory, not a symlink or a file", ErrInvalidPack, packConfigDir)
	}
	_, entries, _, err := readSafePackDir(rootReal, packConfigDir)
	if err != nil {
		return nil, err
	}
	denied := deniedConfigDirs()
	var dirs []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && e.Type().IsRegular() {
			continue
		}
		if err := checkConfigDirName(e, denied); err != nil {
			return nil, err
		}
		dirs = append(dirs, name)
	}
	return dirs, nil
}

func checkConfigDirName(e fs.DirEntry, denied map[string]string) error {
	name := e.Name()
	if !e.IsDir() || !configDirName.MatchString(name) {
		return fmt.Errorf("%w: %s/%q: %s/ holds one real directory per app, named with letters, digits, '.', '_' and '-'", ErrInvalidPack, packConfigDir, name, packConfigDir)
	}
	if reason, ok := denied[strings.ToLower(name)]; ok {
		return fmt.Errorf("%w: %s/%s: a pack may not write ~/.config/%s (%s)", ErrInvalidPack, packConfigDir, name, name, reason)
	}
	return nil
}

// configFile is one file of config/<dir>: rel is its slash path inside it.
type configFile struct {
	rel string
	src string
}

// configWalk reads one config/<dir> tree. Only real directories and regular
// files pass: a symlink is refused even when it stays inside the pack,
// because the tree is copied as it is named and a link says something else.
type configWalk struct {
	rootReal string
	files    []configFile
}

func (w *configWalk) walk(relDir, relInDir string, depth int) error {
	if depth > maxConfigDepth {
		return fmt.Errorf("%w: %s is nested deeper than %d directories", ErrInvalidPack, relDir, maxConfigDepth)
	}
	entries, err := os.ReadDir(filepath.Join(w.rootReal, relDir))
	if err != nil {
		return fmt.Errorf("%w: read %s: %w", ErrInvalidPack, relDir, err)
	}
	for _, e := range entries {
		if err := w.visit(e, filepath.Join(relDir, e.Name()), filepath.Join(relInDir, e.Name()), depth); err != nil {
			return err
		}
	}
	return nil
}

func (w *configWalk) visit(e fs.DirEntry, rel, relInDir string, depth int) error {
	switch {
	case e.IsDir() && e.Name() == ".git":
		return nil
	case e.IsDir():
		return w.walk(rel, relInDir, depth+1)
	case e.Type().IsRegular():
		return w.add(rel, relInDir)
	default:
		return fmt.Errorf("%w: %s is a symlink or a special file; %s/ carries only regular files", ErrInvalidPack, rel, packConfigDir)
	}
}

func (w *configWalk) add(rel, relInDir string) error {
	src, ok, err := safePackFile(w.rootReal, filepath.Join(w.rootReal, rel))
	if err != nil || !ok {
		return err
	}
	info, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	if info.Size() > maxConfigFileBytes {
		return fmt.Errorf("%w: %s is larger than %d MiB", ErrInvalidPack, rel, maxConfigFileBytes>>20)
	}
	if len(w.files) >= maxPackEntries {
		return fmt.Errorf("%w: %s/ holds more than %d files", ErrInvalidPack, packConfigDir, maxPackEntries)
	}
	w.files = append(w.files, configFile{rel: filepath.ToSlash(relInDir), src: src})
	return nil
}

// packContents says what a pack of a shared repository carries, for kaiki
// pack list: the enabled modules it has a folder for, the ~/.config
// directories of its config module and its plugins. A config/ or a plugin
// the pack could never apply is an error here too, so the list shows it.
func packContents(rootReal string, manifest PackManifest) (PackInfo, error) {
	var info PackInfo
	if err := checkPackNames(rootReal); err != nil {
		return PackInfo{}, err
	}
	for _, mod := range canonicalPackModules() {
		_, enabled := resolveManifestModule(manifest, true, mod)
		_, has, err := safePackDir(rootReal, filepath.Join(rootReal, mod))
		if err != nil {
			return PackInfo{}, err
		}
		if enabled && has {
			info.Modules = append(info.Modules, mod)
		}
	}
	if _, enabled := resolveManifestModule(manifest, true, PackModuleApps); enabled {
		if err := checkPackTargets(rootReal); err != nil {
			return PackInfo{}, err
		}
	}
	if manifest.Version < 2 {
		return info, nil
	}
	return packV2Contents(rootReal, manifest, info)
}

// packV2Contents adds the config directories and the plugins a version 2
// pack carries.
func packV2Contents(rootReal string, manifest PackManifest, info PackInfo) (PackInfo, error) {
	var err error
	if _, enabled := resolveManifestModule(manifest, true, PackModuleConfig); enabled {
		if info.ConfigDirs, err = packConfigDirs(rootReal); err != nil {
			return PackInfo{}, err
		}
		if len(info.ConfigDirs) > 0 {
			info.Modules = append(info.Modules, PackModuleConfig)
		}
	}
	if _, enabled := resolveManifestModule(manifest, true, PackModulePlugins); enabled {
		if info.Plugins, err = packPluginNames(rootReal); err != nil {
			return PackInfo{}, err
		}
		if len(info.Plugins) > 0 {
			info.Modules = append(info.Modules, PackModulePlugins)
		}
	}
	return info, nil
}
