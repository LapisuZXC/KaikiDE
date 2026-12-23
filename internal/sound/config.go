package sound

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"strings"
)

// DefaultTheme is the sound theme KaikiDE ships.
const DefaultTheme = "kaiki-shrine"

// defaultVolume leaves headroom: the theme's files are level-matched, and
// the sink volume stays the user's.
const defaultVolume = 60

// Errors a change or a config file can have.
var (
	ErrUnknownEvent = errors.New("unknown sound event")
	ErrBadVolume    = errors.New("volume must be 0 to 100")
	ErrBadTheme     = errors.New("not a sound theme name")
	ErrBadFile      = errors.New("a sound file must be an absolute or ~/ path ending in .oga, .ogg, .wav or .flac")
	ErrBadChange    = errors.New("bad sound change")
)

// EventConfig is the user's choice for one event; unset fields keep the
// default.
type EventConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
	// File replaces the theme's sound for this event.
	File string `json:"file,omitempty"`
}

// Config is sounds.json: what a config pack may carry.
type Config struct {
	Theme   string                 `json:"theme"`
	Volume  int                    `json:"volume"`
	Enabled bool                   `json:"enabled"`
	Events  map[string]EventConfig `json:"events,omitempty"`
}

// DefaultConfig is the config when there is no sounds.json.
func DefaultConfig() Config {
	return Config{Theme: DefaultTheme, Volume: defaultVolume, Enabled: true}
}

// configWire tells an absent key from a zero value.
type configWire struct {
	Theme   *string                `json:"theme"`
	Volume  *int                   `json:"volume"`
	Enabled *bool                  `json:"enabled"`
	Events  map[string]EventConfig `json:"events"`
}

// ParseConfig reads sounds.json. Absent keys keep their defaults, and empty
// input is the default config. Events this version does not know are kept,
// so a file written by a newer KaikiDE survives an edit by this one.
//
// A bad value is reported and keeps its default, while the rest of the file
// stays in force: a typo in one path must not switch back on the sounds the
// user switched off. Only a file that is not JSON is the defaults as a whole.
func ParseConfig(raw []byte) (Config, error) {
	cfg := DefaultConfig()
	if len(strings.TrimSpace(string(raw))) == 0 {
		return cfg, nil
	}
	var w configWire
	if err := json.Unmarshal(raw, &w); err != nil {
		return cfg, fmt.Errorf("sounds.json: %w", err)
	}
	var errs []error
	if w.Theme != nil {
		if validTheme(*w.Theme) {
			cfg.Theme = *w.Theme
		} else {
			errs = append(errs, fmt.Errorf("sounds.json: %w: %q", ErrBadTheme, *w.Theme))
		}
	}
	if w.Volume != nil {
		if validVolume(*w.Volume) {
			cfg.Volume = *w.Volume
		} else {
			errs = append(errs, fmt.Errorf("sounds.json: %w: %d", ErrBadVolume, *w.Volume))
		}
	}
	if w.Enabled != nil {
		cfg.Enabled = *w.Enabled
	}
	var fileErrs []error
	cfg.Events, fileErrs = dropBadFiles(w.Events)
	return cfg, errors.Join(append(errs, fileErrs...)...)
}

// dropBadFiles removes the override paths that are not valid, keeping each
// event's switch, and reports them. Nothing left is nil, as in the defaults.
func dropBadFiles(events map[string]EventConfig) (map[string]EventConfig, []error) {
	var errs []error
	for id, e := range events {
		if e.File == "" || ValidFile(e.File) {
			continue
		}
		errs = append(errs, fmt.Errorf("sounds.json: %w: %s: %q", ErrBadFile, id, e.File))
		if e.File = ""; e == (EventConfig{}) {
			delete(events, id)
		} else {
			events[id] = e
		}
	}
	if len(events) == 0 {
		return nil, errs
	}
	return events, errs
}

func validVolume(v int) bool { return v >= 0 && v <= 100 }

// themeName is a directory name: a theme is looked up as
// <data dir>/sounds/<name>, so it must not walk out of there.
var themeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func validTheme(name string) bool { return themeName.MatchString(name) }

// ValidFile reports whether path may replace an event's sound: absolute or
// under ~/, with an extension the players read.
func ValidFile(path string) bool {
	if !filepath.IsAbs(path) && !strings.HasPrefix(path, "~/") {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".oga", ".ogg", ".wav", ".flac":
		return true
	default:
		return false
	}
}

// Change is one edit to the sound settings; nil fields stay as they are.
type Change struct {
	// Enabled is the master switch.
	Enabled *bool   `json:"enabled,omitempty"`
	Volume  *int    `json:"volume,omitempty"`
	Theme   *string `json:"theme,omitempty"`
	// Event names the event that EventEnabled and EventFile change.
	Event        string `json:"event,omitempty"`
	EventEnabled *bool  `json:"event_enabled,omitempty"`
	// EventFile replaces the event's sound; empty goes back to the theme's.
	EventFile *string `json:"event_file,omitempty"`
	// Local writes EventFile to local.json, which never leaves the machine.
	Local bool `json:"local,omitempty"`
}

// Check reports what is wrong with the change, before anything is read or
// written.
func (ch Change) Check() error {
	if err := ch.checkShape(); err != nil {
		return err
	}
	switch {
	case ch.Volume != nil && !validVolume(*ch.Volume):
		return fmt.Errorf("%w: %d", ErrBadVolume, *ch.Volume)
	case ch.Theme != nil && !validTheme(*ch.Theme):
		return fmt.Errorf("%w: %q", ErrBadTheme, *ch.Theme)
	case ch.EventFile != nil && *ch.EventFile != "" && !ValidFile(*ch.EventFile):
		return fmt.Errorf("%w: %q", ErrBadFile, *ch.EventFile)
	}
	return nil
}

// checkShape reports a change whose fields do not belong together.
func (ch Change) checkShape() error {
	perEvent := ch.EventEnabled != nil || ch.EventFile != nil
	switch {
	case ch == (Change{}):
		return fmt.Errorf("%w: nothing to change", ErrBadChange)
	case perEvent != (ch.Event != ""):
		return fmt.Errorf("%w: an event and its new state go together", ErrBadChange)
	case ch.Local && ch.EventFile == nil:
		return fmt.Errorf("%w: only an event's file can be machine-local", ErrBadChange)
	}
	if _, ok := FindEvent(ch.Event); ch.Event != "" && !ok {
		return fmt.Errorf("%w: %s", ErrUnknownEvent, ch.Event)
	}
	return nil
}

// Apply returns the config with the change made. The machine-local file of
// an event is not part of the config: see Local.Apply. An event back at its
// defaults is dropped, so the file holds only what the user changed.
func (c Config) Apply(ch Change) Config {
	if ch.Enabled != nil {
		c.Enabled = *ch.Enabled
	}
	if ch.Volume != nil {
		c.Volume = *ch.Volume
	}
	if ch.Theme != nil {
		c.Theme = *ch.Theme
	}
	if ch.Event == "" {
		return c
	}
	// A copy: the caller's config must not change under it.
	events := make(map[string]EventConfig, len(c.Events)+1)
	maps.Copy(events, c.Events)
	if e := ch.applyTo(events[ch.Event]); e == (EventConfig{}) {
		delete(events, ch.Event)
	} else {
		events[ch.Event] = e
	}
	c.Events = events
	return c
}

// applyTo returns the event's settings with the change made.
func (ch Change) applyTo(e EventConfig) EventConfig {
	if ch.EventEnabled != nil {
		e.Enabled = ch.EventEnabled
		if def, _ := FindEvent(ch.Event); def.Default == *ch.EventEnabled {
			e.Enabled = nil
		}
	}
	if ch.EventFile != nil && !ch.Local {
		e.File = *ch.EventFile
	}
	return e
}

// Local holds the machine-only sound files from local.json, by event. Config
// packs never export that file, so a personal sound set here stays on this
// machine.
type Local map[string]string

// localWire is the part of local.json this package owns; the rest of the
// file belongs to other settings and is carried through edits untouched.
type localWire struct {
	Events map[string]EventConfig `json:"events,omitempty"`
}

// ParseLocal reads sounds.events.<id>.file from local.json. A bad path is
// reported and skipped; the other events keep theirs.
func ParseLocal(raw []byte) (Local, error) {
	local := Local{}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return local, nil
	}
	var doc struct {
		Sounds localWire `json:"sounds"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return local, fmt.Errorf("local.json: %w", err)
	}
	var errs []error
	for id, e := range doc.Sounds.Events {
		switch {
		case e.File == "":
		case ValidFile(e.File):
			local[id] = e.File
		default:
			errs = append(errs, fmt.Errorf("local.json: %w: %s: %q", ErrBadFile, id, e.File))
		}
	}
	return local, errors.Join(errs...)
}

// EditLocal returns local.json with one event's file set, or removed when
// file is empty. Every key outside sounds.events.<event>.file is kept.
func EditLocal(raw []byte, event, file string) ([]byte, error) {
	doc := map[string]json.RawMessage{}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("local.json: %w", err)
		}
	}
	sounds := map[string]json.RawMessage{}
	if err := unmarshalIfSet(doc["sounds"], &sounds); err != nil {
		return nil, fmt.Errorf("local.json: sounds: %w", err)
	}
	events := map[string]map[string]json.RawMessage{}
	if err := unmarshalIfSet(sounds["events"], &events); err != nil {
		return nil, fmt.Errorf("local.json: sounds.events: %w", err)
	}
	entry := events[event]
	if entry == nil {
		entry = map[string]json.RawMessage{}
	}
	delete(entry, "file")
	if file != "" {
		entry["file"], _ = json.Marshal(file)
	}
	delete(events, event)
	if len(entry) > 0 {
		events[event] = entry
	}
	// Empty objects are removed on the way up, so clearing the last
	// override leaves no trace in the file.
	setOrDelete(sounds, "events", events, len(events) == 0)
	setOrDelete(doc, "sounds", sounds, len(sounds) == 0)
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func unmarshalIfSet(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func setOrDelete(m map[string]json.RawMessage, key string, value any, empty bool) {
	if empty {
		delete(m, key)
		return
	}
	m[key], _ = json.Marshal(value)
}
