package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/google/renameio/v2"

	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// errSoundFileMissing is an override that names no file: refused when it is
// set, because at play time it would only fall through in silence.
var errSoundFileMissing = errors.New("no such sound file")

// errSoundThemeMissing is a theme no data directory has.
var errSoundThemeMissing = errors.New("sound theme is not installed")

// isBadSoundChange reports an error that is the caller's value, not a
// failure to read or write: exit status 2, or invalid params over RPC.
func isBadSoundChange(err error) bool {
	return errorsIsAny(err, sound.ErrBadChange, sound.ErrUnknownEvent, sound.ErrBadVolume, sound.ErrBadTheme, sound.ErrBadFile, errSoundFileMissing, errSoundThemeMissing)
}

func soundConfigPath() string { return filepath.Join(kaikiDirs().Config, "sounds.json") }

// soundLocalPath is the machine-local settings file, which config packs
// never export or overwrite.
func soundLocalPath() string { return filepath.Join(kaikiDirs().Config, "local.json") }

// soundResolver looks sounds up under $XDG_DATA_HOME, then $XDG_DATA_DIRS.
func soundResolver() sound.Resolver {
	// Data is $XDG_DATA_HOME/kaiki; sound themes live beside it.
	dirs := []string{filepath.Dir(kaikiDirs().Data)}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	home, _ := os.UserHomeDir()
	return sound.Resolver{Finder: sound.Finder{DataDirs: append(dirs, filepath.SplitList(dataDirs)...)}, Home: home}
}

// readIfExists returns nil for a missing file.
func readIfExists(path string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

// loadSoundSettings reads sounds.json and the sound part of local.json. A
// broken file is an error, and the other file's settings are still
// returned beside the defaults for the broken one.
func loadSoundSettings() (sound.Settings, error) {
	settings := sound.DefaultSettings()
	var errs []error
	if raw, err := readIfExists(soundConfigPath()); err != nil {
		errs = append(errs, err)
	} else if cfg, err := sound.ParseConfig(raw); err != nil {
		errs = append(errs, err)
	} else {
		settings.Config = cfg
	}
	if raw, err := readIfExists(soundLocalPath()); err != nil {
		errs = append(errs, err)
	} else if local, err := sound.ParseLocal(raw); err != nil {
		errs = append(errs, err)
	} else {
		settings.Local = local
	}
	return settings, errors.Join(errs...)
}

// editSoundSettings applies one change to sounds.json, or to local.json for
// a machine-local file, and returns the new settings and the file it wrote
// (or would write).
func editSoundSettings(ch sound.Change, dryRun bool) (sound.Settings, string, error) {
	if err := checkSoundChange(ch); err != nil {
		return sound.Settings{}, "", err
	}
	settings, err := loadSoundSettings()
	if err != nil {
		// Never write over a file that could not be read.
		return sound.Settings{}, "", err
	}
	if ch.Local {
		return editSoundLocal(settings, ch, dryRun)
	}
	path := soundConfigPath()
	settings.Config = settings.Config.Apply(ch)
	if dryRun {
		return settings, path, nil
	}
	out, err := json.MarshalIndent(settings.Config, "", "  ")
	if err != nil {
		return settings, path, err
	}
	return settings, path, writeConfigFile(path, append(out, '\n'))
}

func editSoundLocal(settings sound.Settings, ch sound.Change, dryRun bool) (sound.Settings, string, error) {
	path := soundLocalPath()
	raw, err := readIfExists(path)
	if err != nil {
		return settings, path, err
	}
	out, err := sound.EditLocal(raw, ch.Event, *ch.EventFile)
	if err != nil {
		return settings, path, err
	}
	if settings.Local, err = sound.ParseLocal(out); err != nil || dryRun {
		return settings, path, err
	}
	return settings, path, writeConfigFile(path, out)
}

// checkSoundChange adds what only this machine can tell: whether the theme
// is installed and the file exists.
func checkSoundChange(ch sound.Change) error {
	if err := ch.Check(); err != nil {
		return err
	}
	r := soundResolver()
	if ch.Theme != nil && !r.Finder.HasTheme(*ch.Theme) {
		return fmt.Errorf("%w: %s (themes are sounds/<name>/ under the XDG data directories)", errSoundThemeMissing, *ch.Theme)
	}
	if ch.EventFile != nil && *ch.EventFile != "" {
		if info, err := os.Stat(r.Expand(*ch.EventFile)); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: %s", errSoundFileMissing, *ch.EventFile)
		}
	}
	return nil
}

// writeConfigFile replaces a settings file atomically, so kaikid watching
// it never reads half a file.
func writeConfigFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return renameio.WriteFile(path, data, 0o600)
}
