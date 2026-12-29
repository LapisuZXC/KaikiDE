package anim

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

// Edit is one change to a theme's animation look in anim.json.
type Edit struct {
	// ThemeID is the theme the change is saved for.
	ThemeID string
	// ThemeDefault is what that theme sets itself: the value a reset returns to.
	ThemeDefault ThemePreset
	// Inactive marks a theme other than the one in use. Only its saved entry
	// changes; the look in force stays.
	Inactive bool
	// Patch names the fields to change.
	Patch ThemePreset
	// Reset names the fields, by their anim.json names, to return to the
	// theme's own value. It wins over Patch.
	Reset []string
}

// UpdateConfigForTheme merges patch into anim.json and records the result as
// themeID's preset, leaving the presets of other themes alone.
func (s *Service) UpdateConfigForTheme(themeID string, patch ThemePreset) (Config, error) {
	return s.EditTheme(Edit{ThemeID: themeID, Patch: patch})
}

// EditTheme makes the change on the file on disk, so a caller names only what
// it changes and cannot write back a stale copy of the rest. A file that does
// not parse is an error and stays as the user left it. An edit that changes
// nothing writes nothing: choosing the value already in effect must not turn a
// theme's defaults into a saved override.
func (s *Service) EditTheme(e Edit) (Config, error) {
	unlock, err := dirlock.Lock(s.ConfigPath())
	if err != nil {
		return Config{}, err
	}
	defer unlock()
	next, changed, err := s.planEdit(e)
	if err != nil || !changed {
		return next, err
	}
	if err := s.SaveConfig(next); err != nil {
		return Config{}, err
	}
	return next, nil
}

// PlanForTheme is UpdateConfigForTheme and Apply as a dry run: it reports the
// config and the engine they would lead to and writes nothing.
func (s *Service) PlanForTheme(ctx context.Context, themeID string, patch ThemePreset) (ApplyReport, error) {
	next, _, err := s.planEdit(Edit{ThemeID: themeID, Patch: patch})
	if err != nil {
		return ApplyReport{}, err
	}
	return s.planApply(ctx, next), nil
}

// planEdit is the config e leads to, and whether it differs from the one on disk.
func (s *Service) planEdit(e Edit) (next Config, changed bool, err error) {
	if err := e.Patch.Validate(); err != nil {
		return Config{}, false, err
	}
	if err := e.ThemeDefault.Validate(); err != nil {
		return Config{}, false, err
	}
	own := DefaultConfig().WithPreset(e.ThemeDefault).ToPreset()
	back, err := own.only(e.Reset)
	if err != nil {
		return Config{}, false, err
	}
	file, err := s.LoadConfig()
	if err != nil {
		return Config{}, false, err
	}
	cur := file
	if e.Inactive {
		cur = file.lookOf(e.ThemeID, e.ThemeDefault)
	}
	look := cur.WithPreset(e.Patch).WithPreset(back).ToPreset()
	if look.equal(cur.ToPreset()) {
		return file, false, nil
	}
	next = file
	if !e.Inactive {
		next = file.WithPreset(look)
	}
	next.Themes = e.saveLook(file.Themes, look, own)
	return next, true, nil
}

// saveLook is the per-theme map with the edited theme's look in it.
func (e Edit) saveLook(themes map[string]ThemePreset, look, own ThemePreset) map[string]ThemePreset {
	next := maps.Clone(themes)
	if e.ThemeID == "" {
		return next
	}
	if len(e.Reset) > 0 && look.equal(own) {
		// Nothing of the user's is left: the theme is followed again.
		delete(next, e.ThemeID)
		return next
	}
	if next == nil {
		next = make(map[string]ThemePreset)
	}
	next[e.ThemeID] = look
	return next
}

// lookOf is the config a switch to the theme would put in force: its saved
// override, otherwise its own preset, over the defaults and the engine in use.
func (c Config) lookOf(themeID string, themeDefault ThemePreset) Config {
	base := DefaultConfig()
	if c.Engine != "" {
		base.Engine = c.Engine
	}
	preset := themeDefault
	if override, ok := c.Themes[themeID]; ok {
		preset = override
	}
	next := base.WithPreset(preset)
	next.Themes = c.Themes
	return next
}

// only keeps the named fields of a full preset.
func (p ThemePreset) only(fields []string) (ThemePreset, error) {
	var out ThemePreset
	take := map[string]func(){
		"engine":         func() { out.Engine = p.Engine },
		"window_style":   func() { out.WindowStyle = p.WindowStyle },
		"intensity":      func() { out.Intensity = p.Intensity },
		"speed":          func() { out.Speed = p.Speed },
		"drag_enabled":   func() { out.DragEnabled = p.DragEnabled },
		"native_wobble":  func() { out.NativeWobble = p.NativeWobble },
		"border_shimmer": func() { out.BorderShimmer = p.BorderShimmer },
		"blur_enabled":   func() { out.BlurEnabled = p.BlurEnabled },
	}
	for _, f := range fields {
		set, ok := take[f]
		if !ok {
			return ThemePreset{}, fmt.Errorf("%w: unknown field %q (one of %s)", ErrInvalidConfig, f, strings.Join(slices.Sorted(maps.Keys(take)), ", "))
		}
		set()
	}
	return out, nil
}
