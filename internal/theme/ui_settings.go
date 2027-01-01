package theme

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

// UIRange is the inclusive range of a numeric look field.
type UIRange struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// UILimits holds the ranges of the numeric look fields.
type UILimits struct {
	Radius        UIRange `json:"radius"`
	BorderWidth   UIRange `json:"border_width"`
	GlowIntensity UIRange `json:"glow_intensity"`
	CursorSize    UIRange `json:"cursor_size"`
}

// UIStatus is everything a settings surface needs to show a theme's look: the
// values in effect, the theme's own, which fields the user changed, and what
// each field accepts.
type UIStatus struct {
	ThemeID    string     `json:"theme_id"`
	Values     UISettings `json:"values"`
	Defaults   UISettings `json:"defaults"`
	Overridden []string   `json:"overridden"`
	// Sources names the layer each field of Values comes from.
	Sources origin.Sources `json:"sources,omitempty"`
	Limits  UILimits       `json:"limits"`
	Layouts []string       `json:"layouts"`
	Cursors []string       `json:"cursors"`
	// Launchers is what the launcher field accepts.
	Launchers []string `json:"launchers"`
	File      string   `json:"file"`
	// FileError says why ui.json is not in effect; Values are then the theme's own.
	FileError string `json:"file_error,omitempty"`
}

// UIReset names what ApplyUI returns to the theme's own value.
type UIReset struct {
	// Theme drops the theme's whole entry; the patch of the same call is ignored.
	Theme bool
	// Fields drops single fields, by their ui.json names.
	Fields []string
}

// UIStatus reports the look of a theme; an empty id means the active theme.
// The file is read on every call, so a hand edit shows without a restart.
func (s *Service) UIStatus(themeID string) (UIStatus, error) {
	id, _, err := s.resolveUITheme(themeID)
	if err != nil {
		return UIStatus{}, err
	}
	base, err := s.loadThemeDefaults(id)
	if err != nil {
		return UIStatus{}, err
	}
	st := UIStatus{
		ThemeID:    id,
		Defaults:   uiSettingsOf(base),
		Overridden: []string{},
		Limits: UILimits{
			Radius:        UIRange{Min: 0, Max: uiRadiusMax},
			BorderWidth:   UIRange{Min: 0, Max: uiBorderWidthMax},
			GlowIntensity: UIRange{Min: 0, Max: 1},
			CursorSize:    UIRange{Min: uiCursorSizeMin, Max: uiCursorSizeMax},
		},
		Layouts:   UILayouts(),
		Launchers: UILaunchers(),
		File:      s.deps.UIFile,
	}
	store, storeErr := s.loadUIStore()
	if storeErr != nil {
		st.FileError = storeErr.Error()
	}
	ov := store.Themes[id]
	st.Values = uiSettingsOf(applyUIOverride(base, ov))
	st.Overridden = ov.fields()
	if st.Sources, err = s.uiSources(id, ov); err != nil {
		return UIStatus{}, err
	}
	st.Cursors = s.listCursorThemes(st.Values.Cursor, st.Defaults.Cursor)
	return st, nil
}

// ApplyUI merges a patch into a theme's entry in ui.json, or resets it, and
// re-renders the targets that read the look when the theme is the active one.
func (s *Service) ApplyUI(ctx context.Context, themeID string, patch UIOverride, reset UIReset) (UIStatus, error) {
	id, active, err := s.resolveUITheme(themeID)
	if err != nil {
		return UIStatus{}, err
	}
	base, err := s.loadThemeDefaults(id)
	if err != nil {
		return UIStatus{}, err
	}
	changed, err := s.updateUIStore(base, patch, reset)
	if err != nil {
		return UIStatus{}, err
	}
	if changed && active {
		resolved, loadErr := s.Load(id)
		if loadErr != nil {
			return UIStatus{}, loadErr
		}
		if err := s.applyUITargets(ctx, resolved); err != nil {
			return UIStatus{}, err
		}
	}
	return s.UIStatus(id)
}

func (s *Service) resolveUITheme(themeID string) (id string, active bool, err error) {
	activeID, err := s.CurrentID()
	if err != nil {
		return "", false, err
	}
	id = fallbackStr(strings.TrimSpace(themeID), activeID)
	return id, id == activeID, nil
}

// checkUIRequest refuses a request any part of which is wrong, before
// anything is read or written, so its valid half never lands alone.
func (s *Service) checkUIRequest(base ResolvedTheme, patch UIOverride, reset UIReset) error {
	for _, f := range reset.Fields {
		if !slices.Contains(UIFields(), f) {
			return fmt.Errorf("%w: unknown field %q (one of %s)", ErrInvalidUI, f, strings.Join(UIFields(), ", "))
		}
	}
	if reset.Theme {
		return nil
	}
	if err := validateUIOverride(patch); err != nil {
		return err
	}
	if patch.Cursor != "" && patch.Cursor != base.Cursor && !slices.Contains(s.listCursorThemes(), patch.Cursor) {
		return fmt.Errorf("%w: cursor theme %q is not installed (looked in %s)", ErrInvalidUI, patch.Cursor, strings.Join(s.cursorRoots(), ", "))
	}
	return nil
}

// updateUIStore reports whether ui.json changed.
func (s *Service) updateUIStore(base ResolvedTheme, patch UIOverride, reset UIReset) (bool, error) {
	if err := s.checkUIRequest(base, patch, reset); err != nil {
		return false, err
	}
	if s.deps.UIFile == "" {
		return false, nil
	}
	unlock, err := dirlock.Lock(s.deps.UIFile)
	if err != nil {
		return false, err
	}
	defer unlock()
	store, err := s.loadUIStore()
	if err != nil {
		return false, err
	}
	cur, had := store.Themes[base.ID]
	next := nextUIOverride(cur, base, patch, reset)
	if uiOverridesEqual(cur, next) && had == !next.empty() {
		return false, nil
	}
	if store.Themes == nil {
		store.Themes = make(map[string]UIOverride)
	}
	if next.empty() {
		delete(store.Themes, base.ID)
	} else {
		store.Themes[base.ID] = next
	}
	return true, s.saveUIStore(store)
}

// nextUIOverride is the theme's entry after the request.
func nextUIOverride(cur UIOverride, base ResolvedTheme, patch UIOverride, reset UIReset) UIOverride {
	if reset.Theme {
		return UIOverride{}
	}
	next := mergeUIOverride(cur, patch)
	for _, f := range reset.Fields {
		next.drop(f)
	}
	return dropThemeOwnValues(next, uiSettingsOf(base))
}

func mergeUIOverride(cur, patch UIOverride) UIOverride {
	if patch.Radius != nil {
		cur.Radius = patch.Radius
	}
	if patch.BorderWidth != nil {
		cur.BorderWidth = patch.BorderWidth
	}
	if patch.GlowIntensity != nil {
		cur.GlowIntensity = patch.GlowIntensity
	}
	cur.Layout = fallbackStr(patch.Layout, cur.Layout)
	cur.Cursor = fallbackStr(patch.Cursor, cur.Cursor)
	cur.Launcher = fallbackStr(patch.Launcher, cur.Launcher)
	if patch.CursorSize != nil {
		cur.CursorSize = patch.CursorSize
	}
	return cur
}

// dropThemeOwnValues keeps ui.json to what differs from the theme: a value set
// back to the theme's own is no override, and follows the theme if it changes.
func dropThemeOwnValues(ov UIOverride, own UISettings) UIOverride {
	ov.Radius = nilIfEqual(ov.Radius, own.Radius)
	ov.BorderWidth = nilIfEqual(ov.BorderWidth, own.BorderWidth)
	ov.CursorSize = nilIfEqual(ov.CursorSize, own.CursorSize)
	if ov.GlowIntensity != nil && sameGlow(*ov.GlowIntensity, own.GlowIntensity) {
		ov.GlowIntensity = nil
	}
	if ov.Layout == own.Layout {
		ov.Layout = ""
	}
	if ov.Cursor == own.Cursor {
		ov.Cursor = ""
	}
	if ov.Launcher == own.Launcher {
		ov.Launcher = ""
	}
	return ov
}

func nilIfEqual(val *int, own int) *int {
	if val != nil && *val == own {
		return nil
	}
	return val
}

// sameGlow compares to the two decimals a settings surface steps in.
func sameGlow(a, b float64) bool { return math.Abs(a-b) < 0.005 }

func uiOverridesEqual(a, b UIOverride) bool {
	intEq := func(x, y *int) bool { return (x == nil) == (y == nil) && (x == nil || *x == *y) }
	glowEq := (a.GlowIntensity == nil) == (b.GlowIntensity == nil) && (a.GlowIntensity == nil || sameGlow(*a.GlowIntensity, *b.GlowIntensity))
	return intEq(a.Radius, b.Radius) && intEq(a.BorderWidth, b.BorderWidth) && glowEq &&
		intEq(a.CursorSize, b.CursorSize) && a.names() == b.names()
}

func (s *Service) applyUITargets(ctx context.Context, resolved ResolvedTheme) error {
	env := s.buildTargetEnv(resolved, s.LoadState())
	results := runTargets(ctx, userTargets(env, uiTargets()), resolved, env, false)
	for _, r := range results {
		if r.Status == "failed" {
			return fmt.Errorf("%w: %s: %s", ErrTargetFailed, r.Name, r.Error)
		}
	}
	return nil
}

// uiTargets are the targets whose templates read the radius, the border or
// the cursor. The shell's panels read them over kaiki.sock instead.
func uiTargets() []target {
	return []target{
		hyprlandTarget{},
		hyprlockTarget{},
		loginTarget{},
		rofiTarget{},
		gtkTarget{},
		fcitx5Target{},
	}
}

// cursorRoots are the directories the toolkits look for cursor themes in.
func (s *Service) cursorRoots() []string {
	var roots []string
	if s.deps.HomeDir != "" {
		roots = append(roots, filepath.Join(s.deps.HomeDir, ".local", "share", "icons"), filepath.Join(s.deps.HomeDir, ".icons"))
	}
	if s.deps.SystemIconsDir != "" {
		roots = append(roots, s.deps.SystemIconsDir)
	}
	return roots
}

// listCursorThemes returns the installed cursor themes, sorted, plus the given
// names, which may be in use without being installed. An icon theme counts
// only when it has a cursors/ directory.
func (s *Service) listCursorThemes(always ...string) []string {
	seen := make(map[string]bool)
	for _, root := range s.cursorRoots() {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if info, statErr := os.Stat(filepath.Join(root, e.Name(), "cursors")); statErr == nil && info.IsDir() {
				seen[e.Name()] = true
			}
		}
	}
	for _, name := range always {
		if name != "" {
			seen[name] = true
		}
	}
	names := sortedKeys(seen)
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return names
}
