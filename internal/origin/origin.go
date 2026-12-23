// Package origin is the vocabulary for where an effective setting comes from:
// the layer that set it and the file to edit. The CLI (`kaiki config
// explain`), the status RPCs, the settings hub and the docs all use these
// names and no others.
//
// Each domain fills a Sources map in the code that merges its layers; this
// package only names the layers and holds the comparison most domains share.
package origin

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Layer is one place a value can come from, lowest first.
type Layer string

// The layers, in the order a later one wins over an earlier one.
const (
	// Default is a value built into the binary.
	Default Layer = "default"
	// Theme is the active theme's file, through `extends`.
	Theme Layer = "theme"
	// User is a global key in a ~/.config/kaiki/<file>.json.
	User Layer = "user"
	// UserTheme is a themes.<id> entry in the same file.
	UserTheme Layer = "user-theme"
	// Local is ~/.config/kaiki/local.json: this machine only, never in a pack.
	Local Layer = "local"
	// Template is a file in ~/.config/kaiki/templates/ that replaces a built-in one.
	Template Layer = "template"
)

// Source says which layer set a field and what to edit to change it.
type Source struct {
	Layer Layer `json:"layer"`
	// File is the absolute path of the file that holds the value. It is
	// empty for Default and for a theme that is built in.
	File string `json:"file,omitempty"`
	// Theme is the id of the theme whose file or entry holds the value: for
	// Theme the one in the `extends` chain that set it, for UserTheme the
	// theme the override is saved for.
	Theme string `json:"theme,omitempty"`
	// ShadowsBuiltin marks a user theme file that replaces a built-in theme
	// of the same id.
	ShadowsBuiltin bool `json:"shadows_builtin,omitempty"`
}

// Overridden reports whether the value is the user's own choice, the kind
// the hub marks and Theme Default removes.
func (s Source) Overridden() bool {
	return s.Layer == User || s.Layer == UserTheme || s.Layer == Local
}

// Sources maps a field, by its JSON name, to where its value comes from.
// Nested fields join their names with a dot: "clock.style".
type Sources map[string]Source

// Sub returns the entries under prefix with the prefix removed: the theme's
// "anim.speed" becomes "speed" for the module that owns anim.json.
func (s Sources) Sub(prefix string) Sources {
	out := Sources{}
	for key, src := range s {
		if rest, ok := strings.CutPrefix(key, prefix+"."); ok {
			out[rest] = src
		}
	}
	return out
}

// Prefixed returns the entries with prefix put before every key.
func (s Sources) Prefixed(prefix string) Sources {
	out := make(Sources, len(s))
	for key, src := range s {
		out[prefix+"."+key] = src
	}
	return out
}

// Fields returns the JSON fields v sets, by name. A struct whose optional
// fields are `omitempty` therefore lists exactly what it sets, which is how
// a theme preset or a saved override says "not set".
func Fields(v any) map[string]json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// Layers holds one settings file's view of a group of fields, for the files
// that keep a global value and a per-theme override (anim.json,
// overlay.json). Every map is keyed by JSON field name.
type Layers struct {
	// Effective is the value in force for each field.
	Effective map[string]json.RawMessage
	// Default is the built-in value.
	Default map[string]json.RawMessage
	// Theme is what the active theme sets; a field it leaves alone is absent.
	Theme map[string]json.RawMessage
	// UserTheme is the override saved for the active theme, if any.
	UserTheme map[string]json.RawMessage
	// ThemeID is the active theme.
	ThemeID string
	// ThemeSrc names the theme file that set each field of Theme.
	ThemeSrc Sources
	// File is the settings file.
	File string
	// NoFile says the settings file does not exist, so no value can be the
	// user's: what the theme does not account for is a built-in default.
	NoFile bool
}

// Sources names the layer of every effective field.
//
// A theme switch writes the theme's values into the file's global keys, so a
// key being present says nothing about who chose it. The value does: a
// global key counts as the user's only when it differs from what the theme
// and the defaults would give.
func (l Layers) Sources() Sources {
	out := make(Sources, len(l.Effective))
	for key, val := range l.Effective {
		out[key] = l.source(key, val)
	}
	return out
}

func (l Layers) source(key string, val json.RawMessage) Source {
	if _, ok := l.UserTheme[key]; ok && !l.NoFile {
		return Source{Layer: UserTheme, File: l.File, Theme: l.ThemeID}
	}
	themeVal, themed := l.Theme[key]
	if themed && bytes.Equal(themeVal, val) {
		if src, ok := l.ThemeSrc[key]; ok {
			return src
		}
		return Source{Layer: Theme, Theme: l.ThemeID}
	}
	if l.NoFile {
		return Source{Layer: Default}
	}
	// A key the theme sets was written by the last theme switch, so any
	// other value there is the user's, even one equal to the default.
	if def, ok := l.Default[key]; !themed && ok && bytes.Equal(def, val) {
		return Source{Layer: Default}
	}
	return Source{Layer: User, File: l.File}
}
