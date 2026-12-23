package notify

import (
	"encoding/json"
	"errors"
	"fmt"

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
}

// Settings is what notifications.json holds beside the per-app rules.
type Settings struct {
	Layout string `json:"layout"`
	// History false keeps the history in memory only.
	History bool  `json:"history"`
	Popup   Popup `json:"popup"`
}

// DefaultSettings is a notifications.json without the keys.
func DefaultSettings() Settings {
	return Settings{Layout: LayoutTalismans, History: true, Popup: Popup{LowMS: 4000, NormalMS: 7000, Max: 4}}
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
// setting is the user's when it differs from the default. file is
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
		"layout":          src(s.Layout != def.Layout),
		"history":         src(s.History != def.History),
		"popup.low_ms":    src(s.Popup.LowMS != def.Popup.LowMS),
		"popup.normal_ms": src(s.Popup.NormalMS != def.Popup.NormalMS),
		"popup.max":       src(s.Popup.Max != def.Popup.Max),
	}
}

// StatusOf wraps the settings in force for a client.
func StatusOf(s Settings) SettingsStatus {
	return SettingsStatus{
		Settings: s,
		Defaults: DefaultSettings(),
		Layouts:  []string{LayoutTalismans, LayoutStacks},
		Ranges: SettingsRanges{
			PopupMS:  Range{Min: popupMinMS, Max: popupMaxMS},
			PopupMax: Range{Min: popupMinCount, Max: popupMaxCount},
		},
	}
}

// PopupPatch names the popup settings to change; nil fields stay.
type PopupPatch struct {
	LowMS    *int `json:"low_ms,omitempty"`
	NormalMS *int `json:"normal_ms,omitempty"`
	Max      *int `json:"max,omitempty"`
}

// SettingsPatch names the settings to change; nil fields stay as they are.
// Reset first drops every setting back to its default; the rules are kept.
type SettingsPatch struct {
	Layout  *string     `json:"layout,omitempty"`
	History *bool       `json:"history,omitempty"`
	Popup   *PopupPatch `json:"popup,omitempty"`
	Reset   bool        `json:"reset,omitempty"`
}

// Empty reports whether the patch asks for nothing, which makes it a read.
func (p SettingsPatch) Empty() bool {
	return p.Layout == nil && p.History == nil && p.Popup == nil && !p.Reset
}

// ParseSettings reads the settings from the file's top-level keys. A layout
// or history value it does not know is the default, as it was before the
// popup settings; popup numbers past their range are clamped; a "popup" that
// is not an object of whole numbers is an error.
func ParseSettings(keys map[string]json.RawMessage) (Settings, error) {
	s := DefaultSettings()
	var layout string
	if json.Unmarshal(keys["layout"], &layout) == nil && layout == LayoutStacks {
		s.Layout = LayoutStacks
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
			LowMS:    clampOr(p.LowMS, s.Popup.LowMS, popupMinMS, popupMaxMS),
			NormalMS: clampOr(p.NormalMS, s.Popup.NormalMS, popupMinMS, popupMaxMS),
			Max:      clampOr(p.Max, s.Popup.Max, popupMinCount, popupMaxCount),
		}
	}
	return s, nil
}

func clampOr(v *int, def, lo, hi int) int {
	if v == nil {
		return def
	}
	return min(max(*v, lo), hi)
}

// Apply makes the change in the file's top-level keys, leaving every key and
// popup field it does not name. On an error the keys are as they were.
func (p SettingsPatch) Apply(keys map[string]json.RawMessage) error {
	if p.Layout != nil && *p.Layout != LayoutTalismans && *p.Layout != LayoutStacks {
		return fmt.Errorf("%w: layout must be %s or %s", ErrBadSettings, LayoutTalismans, LayoutStacks)
	}
	popup, err := p.popupKey(keys["popup"])
	if err != nil {
		return err
	}
	if p.Reset {
		delete(keys, "layout")
		delete(keys, "history")
		delete(keys, "popup")
	}
	if p.Layout != nil {
		keys["layout"], _ = json.Marshal(*p.Layout)
	}
	if p.History != nil {
		keys["history"], _ = json.Marshal(*p.History)
	}
	if popup != nil {
		keys["popup"] = popup
	}
	return nil
}

// popupKey is the file's "popup" value with the patch merged in, or nil when
// the patch does not touch it.
func (p SettingsPatch) popupKey(old json.RawMessage) (json.RawMessage, error) {
	if p.Popup == nil {
		return nil, nil
	}
	fields := map[string]json.RawMessage{}
	if !p.Reset && len(old) > 0 && string(old) != "null" {
		if err := json.Unmarshal(old, &fields); err != nil {
			return nil, fmt.Errorf("%w: popup is not an object", ErrBadSettings)
		}
	}
	err := errors.Join(
		setPopupField(fields, "low_ms", p.Popup.LowMS, popupMinMS, popupMaxMS),
		setPopupField(fields, "normal_ms", p.Popup.NormalMS, popupMinMS, popupMaxMS),
		setPopupField(fields, "max", p.Popup.Max, popupMinCount, popupMaxCount),
	)
	if err != nil || len(fields) == 0 {
		return nil, err
	}
	return json.Marshal(fields)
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
