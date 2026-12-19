// Package layout resolves KaikiDE's XDG directories and moves files left by
// older releases into them.
//
// The split follows the XDG Base Directory spec: settings a user edits live in
// $XDG_CONFIG_HOME/kaiki, state the desktop remembers between runs (active
// theme, timers, ledgers) in $XDG_STATE_HOME/kaiki, and only files KaikiDE can
// rebuild in $XDG_CACHE_HOME/kaiki, so clearing the cache never loses anything.
package layout

import (
	"path/filepath"
)

// Dirs holds the resolved KaikiDE directories. An empty field means the
// directory could not be resolved (no home and no XDG variable).
type Dirs struct {
	// ConfigRoot is $XDG_CONFIG_HOME (~/.config): app configs live next to kaiki's.
	ConfigRoot string
	// Config is ConfigRoot/kaiki: one JSON settings file per feature.
	Config string
	// State is $XDG_STATE_HOME/kaiki: what the desktop remembers between runs.
	State string
	// Cache is $XDG_CACHE_HOME/kaiki: rebuildable output only.
	Cache string
	// Data is $XDG_DATA_HOME/kaiki: installed assets (wallpapers, logos, hyprimate).
	Data string
}

// Resolve computes Dirs from the environment and the home directory.
func Resolve(getenv func(string) string, home string) Dirs {
	configRoot := base(getenv, "XDG_CONFIG_HOME", home, ".config")
	return Dirs{
		ConfigRoot: configRoot,
		Config:     sub(configRoot),
		State:      sub(base(getenv, "XDG_STATE_HOME", home, ".local/state")),
		Cache:      sub(base(getenv, "XDG_CACHE_HOME", home, ".cache")),
		Data:       sub(base(getenv, "XDG_DATA_HOME", home, ".local/share")),
	}
}

// base returns the XDG variable when it is absolute; the spec says relative
// values are invalid and must be ignored.
func base(getenv func(string) string, key, home, fallback string) string {
	if v := getenv(key); filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, fallback)
}

func sub(root string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(root, "kaiki")
}
