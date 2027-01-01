package theme

import (
	"fmt"
	"maps"
	"slices"
)

// inherit returns the theme's definition merged over those it extends.
func (r *rawThemes) inherit(id string, seen map[string]bool) (RawTheme, error) {
	if seen[id] {
		return RawTheme{}, fmt.Errorf("%w: %s", ErrCyclicInheritance, id)
	}
	if err := r.broken[id]; err != nil {
		return RawTheme{}, err
	}
	child, ok := r.themes[id]
	if !ok {
		return RawTheme{}, notInstalledError(id)
	}
	if child.Extends == "" {
		return child, nil
	}
	seen[id] = true
	parent, err := r.inherit(child.Extends, seen)
	if err != nil {
		return RawTheme{}, err
	}
	return mergeWithParent(id, parent, child), nil
}

func mergeWithParent(id string, parent, child RawTheme) RawTheme {
	merged := parent
	merged.Colors = maps.Clone(parent.Colors)
	if merged.Colors == nil {
		merged.Colors = make(map[string]string)
	}
	maps.Copy(merged.Colors, child.Colors)

	parentVar := DetectVariant(parent.Colors, parent.Variant)
	childHint := child.Variant
	if childHint == "" && child.Colors["bg0"] == "" {
		childHint = parentVar
	}
	nextVar := DetectVariant(merged.Colors, childHint)
	flipped := nextVar != parentVar

	if flipped {
		dropDerivedOnFlip(merged.Colors, child.Colors)
		if len(child.IconThemes) == 0 {
			merged.IconThemes = nil
		}
		if len(child.ANSI) == 0 {
			merged.ANSI = nil
		}
	} else {
		dropDerivedOnColorOverride(merged.Colors, child.Colors)
	}

	applyChildScalars(&merged, id, child, flipped, nextVar)
	return merged
}

func dropDerivedOnFlip(merged, child map[string]string) {
	keys := []string{
		"bg0", "bg1", "bg2", "border_in", "fg0", "fg1", "muted",
		"accent2", "accent1_fg", "ok", "warn", "err", "info", "purple",
	}
	for _, k := range keys {
		if child[k] == "" {
			delete(merged, k)
		}
	}
}

func dropDerivedOnColorOverride(merged, child map[string]string) {
	if child["bg0"] != "" {
		for _, k := range []string{"bg1", "bg2", "border_in"} {
			if child[k] == "" {
				delete(merged, k)
			}
		}
	}
	if child["accent1"] != "" {
		if child["accent1_fg"] == "" {
			delete(merged, "accent1_fg")
		}
		if child["accent2"] == "" {
			delete(merged, "accent2")
		}
	}
}

func applyChildScalars(merged *RawTheme, id string, child RawTheme, flipped bool, nextVar string) {
	merged.ID = id
	merged.Extends = ""
	merged.Order = child.Order
	merged.Short = child.Short
	merged.Label = child.Label
	if flipped {
		merged.Variant = nextVar
	} else {
		merged.Variant = fallbackStr(child.Variant, merged.Variant)
	}
	merged.IconGlyph = fallbackStr(child.IconGlyph, merged.IconGlyph)
	merged.DefaultWallpaper = fallbackStr(child.DefaultWallpaper, merged.DefaultWallpaper)
	merged.Cursor = fallbackStr(child.Cursor, merged.Cursor)
	if child.CursorSize > 0 {
		merged.CursorSize = child.CursorSize
	}
	if len(child.IconThemes) > 0 {
		merged.IconThemes = child.IconThemes
	}
	if len(child.ANSI) > 0 {
		merged.ANSI = child.ANSI
	} else if len(child.Colors) > 0 {
		merged.ANSI = nil
	}
	merged.Clock = mergeClockConfig(merged.Clock, child.Clock)
	merged.UI = mergeUIConfig(merged.UI, child.UI, flipped)
	merged.Anim = mergeAnimConfig(merged.Anim, child.Anim)
	merged.Fonts = mergeFontConfig(merged.Fonts, child.Fonts)
	// Replaced whole, not merged per key: a child that brings its own colored logo
	// must not inherit the parent's "tint": true.
	if child.Fastfetch != nil {
		merged.Fastfetch = child.Fastfetch
	}
	// Chosen for one background, so a repainted child does not inherit them.
	if child.Reading != nil || len(child.Colors) > 0 {
		merged.Reading = child.Reading
	}
	if child.Oddities != nil {
		merged.Oddities = child.Oddities
	}
}

func mergeClockConfig(parent, child *ClockConfig) *ClockConfig {
	if parent == nil && child == nil {
		return nil
	}
	out := ClockConfig{}
	if parent != nil {
		out = *parent
	}
	if child != nil {
		out.Style = fallbackStr(child.Style, out.Style)
		out.Position = fallbackStr(child.Position, out.Position)
		out.Size = fallbackStr(child.Size, out.Size)
		out.Font = fallbackStr(child.Font, out.Font)
	}
	return &out
}

func mergeUIConfig(parent, child *UIConfig, flipped bool) *UIConfig {
	if parent == nil && child == nil {
		return nil
	}
	out := UIConfig{}
	if parent != nil {
		out.Radius = cloneIntPtr(parent.Radius)
		out.BorderWidth = cloneIntPtr(parent.BorderWidth)
		if !flipped {
			out.GlowIntensity = cloneFloatPtr(parent.GlowIntensity)
		}
		out.Layout = parent.Layout
		out.Launcher = parent.Launcher
	}
	if child != nil {
		if child.Radius != nil {
			out.Radius = cloneIntPtr(child.Radius)
		}
		if child.BorderWidth != nil {
			out.BorderWidth = cloneIntPtr(child.BorderWidth)
		}
		if child.GlowIntensity != nil {
			out.GlowIntensity = cloneFloatPtr(child.GlowIntensity)
		}
		out.Layout = fallbackStr(child.Layout, out.Layout)
		out.Launcher = fallbackStr(child.Launcher, out.Launcher)
	}
	return &out
}

func cloneIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func cloneFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func cloneBoolPtr(v *bool) *bool {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func mergeAnimConfig(parent, child *AnimConfig) *AnimConfig {
	if parent == nil && child == nil {
		return nil
	}
	out := AnimConfig{}
	if parent != nil {
		out.Engine = parent.Engine
		out.WindowStyle = parent.WindowStyle
		out.Intensity = parent.Intensity
		out.Speed = parent.Speed
		out.DragEnabled = cloneBoolPtr(parent.DragEnabled)
		out.BorderShimmer = cloneBoolPtr(parent.BorderShimmer)
		out.BlurEnabled = cloneBoolPtr(parent.BlurEnabled)
	}
	if child != nil {
		out.Engine = fallbackStr(child.Engine, out.Engine)
		out.WindowStyle = fallbackStr(child.WindowStyle, out.WindowStyle)
		out.Intensity = fallbackStr(child.Intensity, out.Intensity)
		out.Speed = fallbackStr(child.Speed, out.Speed)
		if child.DragEnabled != nil {
			out.DragEnabled = cloneBoolPtr(child.DragEnabled)
		}
		if child.BorderShimmer != nil {
			out.BorderShimmer = cloneBoolPtr(child.BorderShimmer)
		}
		if child.BlurEnabled != nil {
			out.BlurEnabled = cloneBoolPtr(child.BlurEnabled)
		}
	}
	return &out
}

func mergeFontConfig(parent, child *FontConfig) *FontConfig {
	if parent == nil && child == nil {
		return nil
	}
	out := FontConfig{}
	if parent != nil {
		out.UI = parent.UI
		out.Mono = parent.Mono
		out.CJK = parent.CJK
		out.Size = cloneIntPtr(parent.Size)
		out.Fallback = slices.Clone(parent.Fallback)
		out.Packages = slices.Clone(parent.Packages)
	}
	if child != nil {
		out.UI = fallbackStr(child.UI, out.UI)
		out.Mono = fallbackStr(child.Mono, out.Mono)
		out.CJK = fallbackStr(child.CJK, out.CJK)
		if child.Size != nil {
			out.Size = cloneIntPtr(child.Size)
		}
		if len(child.Fallback) > 0 {
			out.Fallback = slices.Clone(child.Fallback)
		}
		if len(child.Packages) > 0 {
			out.Packages = slices.Clone(child.Packages)
		}
	}
	return &out
}
