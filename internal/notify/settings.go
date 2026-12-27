package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
)

// ErrBadSettings is a value in notifications.json, or in a patch to it, that
// kaikid cannot follow.
var ErrBadSettings = errors.New("bad notification settings")

// The hub layouts: the paranormal talismans (the default) and the plain stacks.
const (
	LayoutTalismans = "talismans"
	LayoutStacks    = "stacks"
)

// LayoutFollow is the choice of no layout: the shell's style decides. It is
// never written; the file then has no "layout".
const LayoutFollow = "follow"

// The ranges a popup setting is held to. Six popups is what fits a 720 px
// screen; a popup shorter than a second cannot be read.
const (
	popupMinMS    = 1000
	popupMaxMS    = 60000
	popupMinCount = 1
	popupMaxCount = 6
)

// Popup is how long a popup stays without the sender's own timeout, by
// urgency (a critical one stays until dismissed), and how many show at once.
type Popup struct {
	LowMS    int `json:"low_ms"`
	NormalMS int `json:"normal_ms"`
	Max      int `json:"max"`
	// Fullscreen shows popups over a fullscreen window too. Off, they wait in
	// the hub; a critical one shows either way.
	Fullscreen bool `json:"fullscreen"`
}

// Settings is what notifications.json holds beside the per-app rules.
type Settings struct {
	// Layout is the layout in force, never LayoutFollow.
	Layout string `json:"layout"`
	// LayoutChoice is what the user chose: LayoutFollow without a choice. The
	// file has no such key; a client gets it from SettingsStatus.
	LayoutChoice string `json:"-"`
	// History false keeps the history in memory only.
	History bool  `json:"history"`
	Popup   Popup `json:"popup"`
}

// DefaultSettings is a notifications.json without the keys.
func DefaultSettings() Settings {
	return Settings{Layout: LayoutTalismans, LayoutChoice: LayoutFollow, History: true, Popup: Popup{LowMS: 4000, NormalMS: 7000, Max: 4}}
}

// Following returns the settings with the layout the style asks for, unless
// the user chose one.
func (s Settings) Following(layout string) Settings {
	if s.LayoutChoice == LayoutFollow {
		s.Layout = layout
	}
	return s
}

// ChosenLayout is the layout the file's top-level keys name, or LayoutFollow.
// A value it does not know is no choice.
func ChosenLayout(keys map[string]json.RawMessage) string {
	var layout string
	if json.Unmarshal(keys["layout"], &layout) == nil && (layout == LayoutTalismans || layout == LayoutStacks) {
		return layout
	}
	return LayoutFollow
}

// Range is the least and the greatest value a setting takes.
type Range struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// SettingsRanges are the ranges of the numeric settings.
type SettingsRanges struct {
	PopupMS  Range `json:"popup_ms"`
	PopupMax Range `json:"popup_max"`
}

// SettingsStatus is the settings in force with what a settings UI needs to
// offer a change: the defaults, the layouts and the ranges.
type SettingsStatus struct {
	Settings
	// Choice is the layout setting itself, LayoutFollow included; `layout`
	// is what it comes to.
	Choice   string         `json:"layout_choice"`
	Defaults Settings       `json:"defaults"`
	Layouts  []string       `json:"layouts"`
	Ranges   SettingsRanges `json:"ranges"`
	// Sources names the layer each setting comes from. The caller fills it
	// from Settings.Sources, which needs the file's path.
	Sources origin.Sources `json:"sources,omitempty"`
}

// Sources names the layer of each setting: "layout", "history" and
// "popup.<field>". The settings have no theme layer, and a patch writes only
// the keys it names, but a value held to its range or spelled out equal to
// the default is the default in force either way, so the value decides: a
// setting is the user's when it differs from the default. The layout is the
// user's when they chose one, the default's name included. file is
// notifications.json.
func (s Settings) Sources(file string) origin.Sources {
	def := DefaultSettings()
	src := func(differs bool) origin.Source {
		if differs {
			return origin.Source{Layer: origin.User, File: file}
		}
		return origin.Source{Layer: origin.Default}
	}
	return origin.Sources{
		"layout":           src(s.LayoutChoice != def.LayoutChoice),
		"history":          src(s.History != def.History),
		"popup.low_ms":     src(s.Popup.LowMS != def.Popup.LowMS),
		"popup.normal_ms":  src(s.Popup.NormalMS != def.Popup.NormalMS),
		"popup.max":        src(s.Popup.Max != def.Popup.Max),
		"popup.fullscreen": src(s.Popup.Fullscreen != def.Popup.Fullscreen),
	}
}

// StatusOf wraps the settings in force for a client. followed is the layout
// the style asks for: what a layout that is reset falls back to.
func StatusOf(s Settings, followed string) SettingsStatus {
	return SettingsStatus{
		Settings: s,
		Choice:   s.LayoutChoice,
		Defaults: DefaultSettings().Following(followed),
		Layouts:  Layouts(),
		Ranges: SettingsRanges{
			PopupMS:  Range{Min: popupMinMS, Max: popupMaxMS},
			PopupMax: Range{Min: popupMinCount, Max: popupMaxCount},
		},
	}
}

// PopupPatch names the popup settings to change; nil fields stay.
type PopupPatch struct {
	LowMS      *int  `json:"low_ms,omitempty"`
	NormalMS   *int  `json:"normal_ms,omitempty"`
	Max        *int  `json:"max,omitempty"`
	Fullscreen *bool `json:"fullscreen,omitempty"`
}

// SettingsPatch names the settings to change; nil fields stay as they are.
// Reset first drops every setting back to its default; the rules are kept.
type SettingsPatch struct {
	Layout  *string     `json:"layout,omitempty"`
	History *bool       `json:"history,omitempty"`
	Popup   *PopupPatch `json:"popup,omitempty"`
	Reset   Reset       `json:"reset,omitzero"`
}

// Reset names what a patch returns to the defaults. In JSON it is `true` for
// every setting, or a list of fields by the names the sources use:
// ["layout", "popup.low_ms"].
type Reset struct {
	All    bool
	Fields []string
}

// IsZero reports whether nothing is reset; encoding/json asks for omitzero.
func (r Reset) IsZero() bool { return !r.All && len(r.Fields) == 0 }

// MarshalJSON writes the form UnmarshalJSON reads.
func (r Reset) MarshalJSON() ([]byte, error) {
	if len(r.Fields) > 0 && !r.All {
		return json.Marshal(r.Fields)
	}
	return json.Marshal(r.All)
}

// UnmarshalJSON takes a boolean or a list of field names.
func (r *Reset) UnmarshalJSON(raw []byte) error {
	*r = Reset{}
	if json.Unmarshal(raw, &r.All) == nil {
		return nil
	}
	if err := json.Unmarshal(raw, &r.Fields); err != nil {
		return fmt.Errorf("%w: reset must be true or a list of fields", ErrBadSettings)
	}
	return nil
}

// drop removes the fields from the file's "popup" object or the top-level keys.
func (r Reset) drop(keys, popup map[string]json.RawMessage) error {
	for _, f := range r.Fields {
		switch f {
		case "layout", "history":
			delete(keys, f)
		case "popup.low_ms", "popup.normal_ms", "popup.max", "popup.fullscreen":
			delete(popup, strings.TrimPrefix(f, "popup."))
		default:
			return fmt.Errorf("%w: unknown field %q (one of layout, history, popup.low_ms, popup.normal_ms, popup.max, popup.fullscreen)", ErrBadSettings, f)
		}
	}
	return nil
}

// Empty reports whether the patch asks for nothing, which makes it a read.
func (p SettingsPatch) Empty() bool {
	return p.Layout == nil && p.History == nil && p.Popup == nil && p.Reset.IsZero()
}

// ParseSettings reads the settings from the file's top-level keys. Without a
// layout there the default one is in force; Following applies a style. A layout
// or history value it does not know is the default, as it was before the
// popup settings; popup numbers past their range are clamped; a "popup" that
// has another shape is an error.
func ParseSettings(keys map[string]json.RawMessage) (Settings, error) {
	s := DefaultSettings()
	if choice := ChosenLayout(keys); choice != LayoutFollow {
		s.Layout, s.LayoutChoice = choice, choice
	}
	var history bool
	if json.Unmarshal(keys["history"], &history) == nil {
		s.History = history
	}
	if raw, ok := keys["popup"]; ok {
		var p PopupPatch
		if err := json.Unmarshal(raw, &p); err != nil {
			return Settings{}, fmt.Errorf("%w: popup: %w", ErrBadSettings, err)
		}
		s.Popup = Popup{
			LowMS:      clampOr(p.LowMS, s.Popup.LowMS, popupMinMS, popupMaxMS),
			NormalMS:   clampOr(p.NormalMS, s.Popup.NormalMS, popupMinMS, popupMaxMS),
			Max:        clampOr(p.Max, s.Popup.Max, popupMinCount, popupMaxCount),
			Fullscreen: p.Fullscreen != nil && *p.Fullscreen,
		}
	}
	return s, nil
}

// Layouts lists what a layout setting takes.
func Layouts() []string { return []string{LayoutFollow, LayoutTalismans, LayoutStacks} }

// SetLayout writes a layout choice into the file's top-level keys.
func SetLayout(keys map[string]json.RawMessage, layout string) {
	if layout == LayoutFollow {
		delete(keys, "layout")
		return
	}
	keys["layout"], _ = json.Marshal(layout)
}

func clampOr(v *int, def, lo, hi int) int {
	if v == nil {
		return def
	}
	return min(max(*v, lo), hi)
}

// Apply makes the change in the file's top-level keys, leaving every key and
// popup field it does not name. A field named in Reset goes even when the
// patch sets it too; Reset.All goes first, so the patch lands on the defaults.
// On an error the keys are as they were.
func (p SettingsPatch) Apply(keys map[string]json.RawMessage) error {
	if p.Layout != nil && !slices.Contains(Layouts(), *p.Layout) {
		return fmt.Errorf("%w: layout must be one of %s", ErrBadSettings, strings.Join(Layouts(), ", "))
	}
	next := maps.Clone(keys)
	if p.Reset.All {
		for _, key := range []string{"layout", "history", "popup"} {
			delete(next, key)
		}
	}
	if p.Layout != nil {
		SetLayout(next, *p.Layout)
	}
	if p.History != nil {
		next["history"], _ = json.Marshal(*p.History)
	}
	if err := p.applyPopup(next); err != nil {
		return err
	}
	clear(keys)
	maps.Copy(keys, next)
	return nil
}

// applyPopup merges the patch into the "popup" object and drops what Reset
// names, there and in keys. An object nothing is left of goes too.
func (p SettingsPatch) applyPopup(keys map[string]json.RawMessage) error {
	popup := map[string]json.RawMessage{}
	resets := slices.ContainsFunc(p.Reset.Fields, func(f string) bool { return strings.HasPrefix(f, "popup.") })
	old := keys["popup"]
	if (p.Popup != nil || resets) && len(old) > 0 && string(old) != "null" {
		if err := json.Unmarshal(old, &popup); err != nil {
			return fmt.Errorf("%w: popup is not an object", ErrBadSettings)
		}
	}
	if err := p.Popup.merge(popup); err != nil {
		return err
	}
	if err := p.Reset.drop(keys, popup); err != nil {
		return err
	}
	switch {
	case len(popup) > 0:
		keys["popup"], _ = json.Marshal(popup)
	case resets:
		delete(keys, "popup")
	}
	return nil
}

// merge sets the fields the patch names; a nil patch names none.
func (p *PopupPatch) merge(fields map[string]json.RawMessage) error {
	if p == nil {
		return nil
	}
	if p.Fullscreen != nil {
		fields["fullscreen"], _ = json.Marshal(*p.Fullscreen)
	}
	return errors.Join(
		setPopupField(fields, "low_ms", p.LowMS, popupMinMS, popupMaxMS),
		setPopupField(fields, "normal_ms", p.NormalMS, popupMinMS, popupMaxMS),
		setPopupField(fields, "max", p.Max, popupMinCount, popupMaxCount),
	)
}

func setPopupField(fields map[string]json.RawMessage, name string, v *int, lo, hi int) error {
	if v == nil {
		return nil
	}
	if *v < lo || *v > hi {
		return fmt.Errorf("%w: popup.%s must be %d to %d", ErrBadSettings, name, lo, hi)
	}
	fields[name], _ = json.Marshal(*v)
	return nil
}
