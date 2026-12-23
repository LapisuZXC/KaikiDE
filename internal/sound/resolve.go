package sound

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

// Where an event's sound file comes from.
const (
	SourceLocal  = "local"  // local.json, this machine only
	SourceConfig = "config" // sounds.json
	SourceTheme  = "theme"
	SourceNone   = ""
)

// Settings is everything the user chose: sounds.json and the machine-local
// files.
type Settings struct {
	Config Config
	Local  Local
}

// DefaultSettings is the settings without any file.
func DefaultSettings() Settings {
	return Settings{Config: DefaultConfig(), Local: Local{}}
}

// EventEnabled reports whether the event is switched on. The master switch
// is separate: see Config.Enabled.
func (s Settings) EventEnabled(e Event) bool {
	if c, ok := s.Config.Events[e.ID]; ok && c.Enabled != nil {
		return *c.Enabled
	}
	return e.Default
}

// Resolver finds the file an event plays.
type Resolver struct {
	Finder Finder
	// Home expands a leading ~/ in an override path.
	Home string
}

// File returns the event's sound file and where it came from: the
// machine-local override, then the one in sounds.json, then the theme. An
// override whose file is missing falls through to the next level. A sound
// the theme disables has no file; err is ErrDisabled then, and ErrNotFound
// when no level has one.
func (r Resolver) File(s Settings, event string) (path, source string, err error) {
	for _, o := range []struct{ file, source string }{
		{s.Local[event], SourceLocal},
		{s.Config.Events[event].File, SourceConfig},
	} {
		if p := r.Expand(o.file); p != "" && isFile(p) {
			return p, o.source, nil
		}
	}
	p, err := r.Finder.Find(s.Config.Theme, event)
	if err != nil {
		return "", SourceNone, err
	}
	return p, SourceTheme, nil
}

// MissingOverrides lists the override files of the event that do not exist,
// so the caller can say so once instead of failing silently.
func (r Resolver) MissingOverrides(s Settings, event string) []string {
	var missing []string
	for _, file := range []string{s.Local[event], s.Config.Events[event].File} {
		if p := r.Expand(file); p != "" && !isFile(p) {
			missing = append(missing, p)
		}
	}
	return missing
}

// Expand turns an override as written in a settings file into a path: a
// leading ~/ becomes the home directory. A path that may not be an override
// is empty.
func (r Resolver) Expand(file string) string {
	if !ValidFile(file) {
		return ""
	}
	if rest, ok := strings.CutPrefix(file, "~/"); ok {
		if r.Home == "" {
			return ""
		}
		return filepath.Join(r.Home, rest)
	}
	return file
}

// soundName is a sound theme name; it becomes part of a path, so it holds
// no separator.
var soundName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Named returns the file for a sound that is not an event: an app rule's
// sound, which is a theme sound name or an absolute path.
func (r Resolver) Named(s Settings, sound string) (string, error) {
	if filepath.IsAbs(sound) {
		if isFile(sound) {
			return sound, nil
		}
		return "", ErrNotFound
	}
	if !soundName.MatchString(sound) {
		return "", ErrNotFound
	}
	return r.Finder.Find(s.Config.Theme, sound)
}

// EventStatus is one event as `kaiki sound status` shows it.
type EventStatus struct {
	Event
	Enabled bool `json:"enabled"`
	// File is what would play; empty when nothing would.
	File   string `json:"file"`
	Source string `json:"source"`
	// DisabledByTheme is a <name>.disabled file in the theme.
	DisabledByTheme bool `json:"disabled_by_theme"`
	// LocalFile and ConfigFile are the overrides as local.json and
	// sounds.json name them, also when the file is missing and another
	// source plays instead.
	LocalFile  string `json:"local_file,omitempty"`
	ConfigFile string `json:"config_file,omitempty"`
}

// Defaults is what the settings are without a sounds.json: what a reset
// goes back to.
type Defaults struct {
	Enabled bool   `json:"enabled"`
	Theme   string `json:"theme"`
	Volume  int    `json:"volume"`
}

// Status is the whole sound setup.
type Status struct {
	Enabled bool          `json:"enabled"`
	Theme   string        `json:"theme"`
	Volume  int           `json:"volume"`
	Events  []EventStatus `json:"events"`
	// Themes are the installed sound themes, the values Theme may take.
	Themes   []string `json:"themes"`
	Defaults Defaults `json:"defaults"`
	// Problem is what is wrong with the settings files, set by whoever read
	// them; the valid part of the files is what the status shows.
	Problem string `json:"problem,omitempty"`
}

// Describe resolves every event against the settings.
func (r Resolver) Describe(s Settings) Status {
	def := DefaultConfig()
	st := Status{
		Enabled: s.Config.Enabled, Theme: s.Config.Theme, Volume: s.Config.Volume,
		Themes:   r.Finder.Themes(),
		Defaults: Defaults{Enabled: def.Enabled, Theme: def.Theme, Volume: def.Volume},
	}
	for _, e := range Events() {
		path, source, err := r.File(s, e.ID)
		st.Events = append(st.Events, EventStatus{
			Event: e, Enabled: s.EventEnabled(e), File: path, Source: source,
			DisabledByTheme: errors.Is(err, ErrDisabled),
			LocalFile:       s.Local[e.ID], ConfigFile: s.Config.Events[e.ID].File,
		})
	}
	return st
}
