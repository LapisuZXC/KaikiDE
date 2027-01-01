package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/jsonkeep"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
)

// errSoundFileMissing is an override that names no file: refused when it is
// set, because at play time it would only fall through in silence.
var errSoundFileMissing = errors.New("no such sound file")

// errSoundSettingsBroken is a settings file that must be repaired by hand
// before a command may write to it.
var errSoundSettingsBroken = errors.New("not changed, repair the file first")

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
	home, _ := os.UserHomeDir()
	return sound.Resolver{Finder: sound.Finder{DataDirs: dataDirs()}, Home: home}
}

// dataDirs are $XDG_DATA_HOME and $XDG_DATA_DIRS. A relative one does not count
// (XDG Base Directory Specification).
func dataDirs() []string {
	system := os.Getenv("XDG_DATA_DIRS")
	if system == "" {
		system = "/usr/local/share:/usr/share"
	}
	// Data is $XDG_DATA_HOME/kaiki.
	dirs := append([]string{filepath.Dir(kaikiDirs().Data)}, filepath.SplitList(system)...)
	return slices.DeleteFunc(dirs, func(d string) bool { return !filepath.IsAbs(d) })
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
// broken file or value is an error, and everything valid is still returned
// beside the defaults for what is broken.
func loadSoundSettings() (sound.Settings, error) {
	settings, errConfig, errLocal := loadSoundFiles()
	return settings, errors.Join(errConfig, errLocal)
}

// loadSoundFiles is loadSoundSettings with each file's error on its own,
// for an edit: only the file it writes has to be sound.
func loadSoundFiles() (settings sound.Settings, errConfig, errLocal error) {
	raw, errConfig := readIfExists(soundConfigPath())
	settings.Config, errConfig = parseUnlessFailed(raw, errConfig, sound.ParseConfig)
	raw, errLocal = readIfExists(soundLocalPath())
	settings.Local, errLocal = parseUnlessFailed(raw, errLocal, sound.ParseLocal)
	settings.ConfigFile, settings.LocalFile = soundConfigPath(), soundLocalPath()
	return settings, errConfig, errLocal
}

// parseUnlessFailed parses what was read; a file that could not be read
// parses as an absent one, and keeps its read error.
func parseUnlessFailed[T any](raw []byte, readErr error, parse func([]byte) (T, error)) (T, error) {
	if readErr != nil {
		v, _ := parse(nil)
		return v, readErr
	}
	return parse(raw)
}

// editSoundSettings applies one change to sounds.json, or to local.json for
// a machine-local file, and returns the new settings and the file it wrote
// (or would write). It holds the lock of that file: kaikid and any number of
// `kaiki sound` commands each write the whole file.
func editSoundSettings(ch sound.Change, dryRun bool) (sound.Settings, string, error) {
	if err := checkSoundChange(ch); err != nil {
		return sound.Settings{}, "", err
	}
	path := soundConfigPath()
	if ch.Local {
		path = soundLocalPath()
	}
	unlock, err := lockSettingsFile(path, !dryRun)
	if err != nil {
		return sound.Settings{}, "", err
	}
	defer unlock()
	settings, errConfig, errLocal := loadSoundFiles()
	// Only the file this edit writes has to be sound: a broken local.json
	// must not keep `kaiki sound off` from writing sounds.json.
	broken := errConfig
	if ch.Local {
		broken = errLocal
	}
	if broken != nil {
		// Never write over a file that could not be read. The fault is the
		// file's, so the error must not pass for a bad value of the caller's.
		return sound.Settings{}, "", fmt.Errorf("%w: %s", errSoundSettingsBroken, broken.Error())
	}
	if ch.Local {
		return editSoundLocal(settings, ch, dryRun)
	}
	return editSoundConfig(settings, ch, dryRun)
}

func editSoundConfig(settings sound.Settings, ch sound.Change, dryRun bool) (sound.Settings, string, error) {
	path := soundConfigPath()
	before, err := json.MarshalIndent(settings.Config, "", "  ")
	if err != nil {
		return settings, path, err
	}
	settings.Config = settings.Config.Apply(ch)
	out, err := json.MarshalIndent(settings.Config, "", "  ")
	// The value already in effect writes nothing: no file appears for a
	// default, and the user's own formatting stays.
	if err != nil || dryRun || bytes.Equal(before, out) {
		return settings, path, err
	}
	was, err := readIfExists(path)
	if err != nil {
		return settings, path, err
	}
	if out, err = jsonkeep.Merge(was, before, out); err != nil {
		return settings, path, err
	}
	return settings, path, writeConfigFile(path, append(out, '\n'))
}

// describeSound is the status of the settings as read; loadErr is what was
// wrong with the files, beside the valid part that is in force.
func describeSound(settings sound.Settings, loadErr error) sound.Status {
	st := soundResolver().Describe(settings)
	if loadErr != nil {
		st.Problem = loadErr.Error()
	}
	return st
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
	return atomicfile.Write(path, data, 0o600)
}
