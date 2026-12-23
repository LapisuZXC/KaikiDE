package theme

import (
	"fmt"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
)

// FieldSources names, for every field of the theme's anim, clock, fonts and
// ui blocks that the theme sets, the theme file that set it: the theme's own
// or the nearest one it extends. Keys are "<block>.<field>", and "cursor" and
// "cursor_size" for the two that sit at the top of a theme file. A field no
// file in the chain sets is absent; it comes from the built-in defaults.
func (s *Service) FieldSources(id string) (origin.Sources, error) {
	all, err := s.loadAllRaw()
	if err != nil {
		return nil, err
	}
	merged, err := resolveInheritance(all, id, make(map[string]bool))
	if err != nil {
		return nil, err
	}
	// resolveInheritance has already refused a cycle and a missing parent,
	// so the walk below ends.
	var chain []string
	for cur := id; cur != ""; cur = all[cur].Extends {
		chain = append(chain, cur)
	}
	out := origin.Sources{}
	// Only what survives the real merge is listed: a field the merge drops
	// (the parent's glow when the child flips to a light palette) has no
	// theme source, whatever the parent's file says.
	for key := range styleFields(merged) {
		for _, themeID := range chain {
			if _, ok := styleFields(all[themeID])[key]; ok {
				out[key] = s.themeFileSource(themeID)
				break
			}
		}
	}
	return out, nil
}

// styleFields lists the fields a raw theme sets that settings files can
// override: those of its blocks as "<block>.<field>", and the cursor.
func styleFields(rt RawTheme) map[string]struct{} {
	out := map[string]struct{}{}
	if rt.Cursor != "" {
		out[uiFieldCursor] = struct{}{}
	}
	if rt.CursorSize != 0 {
		out[uiFieldCursorSize] = struct{}{}
	}
	for block, v := range map[string]any{"anim": rt.Anim, "clock": rt.Clock, "fonts": rt.Fonts, "ui": rt.UI} {
		for field := range origin.Fields(v) {
			out[block+"."+field] = struct{}{}
		}
	}
	return out
}

// themeFileSource says where theme id is defined. A user file wins over a
// built-in theme of the same id, and is flagged: the built-in one is then
// not read at all.
func (s *Service) themeFileSource(id string) origin.Source {
	src := origin.Source{Layer: origin.Theme, Theme: id}
	if path, ok := existingFile(s.deps.UserThemesDir, id+".json"); ok {
		src.File = path
		src.ShadowsBuiltin = isBuiltinTheme(id)
	}
	return src
}

// fontSources names the layer of each font field in force for theme id.
func (s *Service) fontSources(id string, ov FontConfig) (origin.Sources, error) {
	themeSrc, err := s.FieldSources(id)
	if err != nil {
		return nil, fmt.Errorf("font sources: %w", err)
	}
	out := themeSrc.Sub("fonts")
	// Packages are install hints, not a font in force.
	delete(out, "packages")
	for _, key := range []string{"ui", "mono", "cjk", "size"} {
		if _, ok := out[key]; !ok {
			out[key] = origin.Source{Layer: origin.Default}
		}
	}
	for key := range fontOverrideFields(ov) {
		out[key] = origin.Source{Layer: origin.UserTheme, Theme: id, File: filepath.Clean(s.deps.FontsFile)}
	}
	return out, nil
}

// uiSources names the layer of each look field in force for theme id.
func (s *Service) uiSources(id string, ov UIOverride) (origin.Sources, error) {
	themeSrc, err := s.FieldSources(id)
	if err != nil {
		return nil, fmt.Errorf("ui sources: %w", err)
	}
	out := themeSrc.Sub("ui")
	for _, key := range []string{uiFieldCursor, uiFieldCursorSize} {
		if src, ok := themeSrc[key]; ok {
			out[key] = src
		}
	}
	for _, key := range UIFields() {
		if _, ok := out[key]; !ok {
			out[key] = origin.Source{Layer: origin.Default}
		}
	}
	for _, key := range ov.fields() {
		out[key] = origin.Source{Layer: origin.UserTheme, Theme: id, File: filepath.Clean(s.deps.UIFile)}
	}
	return out, nil
}
