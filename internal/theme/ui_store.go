package theme

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LapisuZXC/KaikiDE/internal/platform/jsonkeep"
)

// ErrInvalidUI reports a look value outside what KaikiDE accepts: a radius out
// of range, an unknown layout, a cursor theme that is not installed.
var ErrInvalidUI = errors.New("invalid ui setting")

// ErrInvalidUIStore reports a ui.json that does not parse or holds a value out of range.
var ErrInvalidUIStore = errors.New("invalid ui store")

// ErrTargetFailed reports that a setting was saved but an app's config could
// not be rendered from it.
var ErrTargetFailed = errors.New("saved, but an app's config was not updated")

// The ranges of the look fields, shared by theme files and ui.json.
const (
	uiRadiusMax      = 48
	uiBorderWidthMax = 8
	uiCursorSizeMin  = 16
	uiCursorSizeMax  = 128
)

// The names of the look fields, as ui.json and v1/theme.ui_set spell them.
const (
	uiFieldRadius      = "radius"
	uiFieldBorderWidth = "border_width"
	uiFieldGlow        = "glow_intensity"
	uiFieldLayout      = "layout"
	uiFieldCursor      = "cursor"
	uiFieldCursorSize  = "cursor_size"
)

// UILayouts lists the shapes the shell draws a notification card in (the
// stacks layout; talismans have one shape).
func UILayouts() []string { return []string{"glass", "ledger", "shrine"} }

// UIFields lists the look fields a user can override per theme.
func UIFields() []string {
	return []string{uiFieldRadius, uiFieldBorderWidth, uiFieldGlow, uiFieldLayout, uiFieldCursor, uiFieldCursorSize}
}

// UIOverride is one theme's entry in ui.json and the patch of ApplyUI: a field
// left out keeps the theme's own value.
type UIOverride struct {
	Radius        *int     `json:"radius,omitempty"`
	BorderWidth   *int     `json:"border_width,omitempty"`
	GlowIntensity *float64 `json:"glow_intensity,omitempty"`
	Layout        string   `json:"layout,omitempty"`
	Cursor        string   `json:"cursor,omitempty"`
	CursorSize    *int     `json:"cursor_size,omitempty"`
}

func (o UIOverride) empty() bool {
	return o.Radius == nil && o.BorderWidth == nil && o.GlowIntensity == nil && o.Layout == "" && o.Cursor == "" && o.CursorSize == nil
}

// fields names what the override sets, in the order of UIFields.
func (o UIOverride) fields() []string {
	out := []string{}
	for _, f := range []struct {
		name string
		set  bool
	}{
		{uiFieldRadius, o.Radius != nil},
		{uiFieldBorderWidth, o.BorderWidth != nil},
		{uiFieldGlow, o.GlowIntensity != nil},
		{uiFieldLayout, o.Layout != ""},
		{uiFieldCursor, o.Cursor != ""},
		{uiFieldCursorSize, o.CursorSize != nil},
	} {
		if f.set {
			out = append(out, f.name)
		}
	}
	return out
}

// drop clears one field by name.
func (o *UIOverride) drop(field string) {
	switch field {
	case uiFieldRadius:
		o.Radius = nil
	case uiFieldBorderWidth:
		o.BorderWidth = nil
	case uiFieldGlow:
		o.GlowIntensity = nil
	case uiFieldLayout:
		o.Layout = ""
	case uiFieldCursor:
		o.Cursor = ""
	case uiFieldCursorSize:
		o.CursorSize = nil
	}
}

// UISettings is the look of one theme: what its surfaces and cursor are drawn with.
type UISettings struct {
	Radius        int     `json:"radius"`
	BorderWidth   int     `json:"border_width"`
	GlowIntensity float64 `json:"glow_intensity"`
	Layout        string  `json:"layout"`
	Cursor        string  `json:"cursor"`
	CursorSize    int     `json:"cursor_size"`
}

func uiSettingsOf(t ResolvedTheme) UISettings {
	return UISettings{
		Radius:        t.UI.Radius,
		BorderWidth:   t.UI.BorderWidth,
		GlowIntensity: t.UI.GlowIntensity,
		Layout:        t.UI.Layout,
		Cursor:        t.Cursor,
		CursorSize:    t.CursorSize,
	}
}

type uiOverrideStore struct {
	Themes map[string]UIOverride `json:"themes,omitempty"`
}

func (s *Service) loadUIStore() (uiOverrideStore, error) {
	if s.deps.UIFile == "" {
		return uiOverrideStore{}, nil
	}
	raw, err := os.ReadFile(filepath.Clean(s.deps.UIFile))
	if errors.Is(err, os.ErrNotExist) {
		return uiOverrideStore{}, nil
	}
	if err != nil {
		return uiOverrideStore{}, fmt.Errorf("read ui store: %w", err)
	}
	// The file holds the entries of every theme. Reading a broken one as empty
	// would let the next save replace them all with a single entry, so it is an
	// error and the file stays as the user left it.
	var st uiOverrideStore
	if err := json.Unmarshal(raw, &st); err != nil {
		return uiOverrideStore{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidUIStore, s.deps.UIFile, err)
	}
	for _, id := range sortedKeys(st.Themes) {
		if err := validateUIOverride(st.Themes[id]); err != nil {
			return uiOverrideStore{}, fmt.Errorf("%w: %s: theme %q: %s", ErrInvalidUIStore, s.deps.UIFile, id, uiErrorDetail(err))
		}
	}
	return st, nil
}

// CheckUIStore reports why ui.json is not in effect: it does not parse, or
// holds a value out of range. A missing file is fine.
func (s *Service) CheckUIStore() error {
	_, err := s.loadUIStore()
	return err
}

func (s *Service) saveUIStore(st uiOverrideStore) error {
	if s.deps.UIFile == "" {
		return nil
	}
	was, err := os.ReadFile(filepath.Clean(s.deps.UIFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read ui store: %w", err)
	}
	raw, err := jsonkeep.Marshal[uiOverrideStore](was, st)
	if err != nil {
		return fmt.Errorf("ui store: %w", err)
	}
	return writeFileAtomic(s.deps.UIFile, raw)
}

// lockUIStore holds the one lock every writer of ui.json takes for its
// read-change-write: kaikid for the hub, and `kaiki theme ui`, a theme delete
// or an import run without it. Each writes the whole file, so without the
// lock the slower of two writers puts back the file it read and the other's
// entry is lost. The lock is on the directory, as for notifications.json, so
// no lock file is left beside the settings. An editor does not take it.
func (s *Service) lockUIStore() (func(), error) {
	dir := filepath.Dir(s.deps.UIFile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create parent dir: %w", err)
	}
	f, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", dir, err)
	}
	// Closing the directory drops the lock.
	return func() { _ = f.Close() }, nil
}

// loadUIOverride treats a store it cannot read as "no override": a theme must
// still load and apply with its own look. The error surfaces where the store
// is written (ApplyUI) and in UIStatus.
func (s *Service) loadUIOverride(themeID string) (UIOverride, bool) {
	st, err := s.loadUIStore()
	if err != nil {
		return UIOverride{}, false
	}
	ov, ok := st.Themes[themeID]
	return ov, ok
}

func applyUIOverride(t ResolvedTheme, ov UIOverride) ResolvedTheme {
	if ov.Radius != nil {
		t.UI.Radius = *ov.Radius
	}
	if ov.BorderWidth != nil {
		t.UI.BorderWidth = *ov.BorderWidth
	}
	if ov.GlowIntensity != nil {
		t.UI.GlowIntensity = *ov.GlowIntensity
	}
	t.UI.Layout = fallbackStr(ov.Layout, t.UI.Layout)
	t.Cursor = fallbackStr(ov.Cursor, t.Cursor)
	if ov.CursorSize != nil {
		t.CursorSize = *ov.CursorSize
	}
	return t
}

// validateUIOverride checks an entry's values against the ranges. It does not
// ask whether the cursor theme is installed: a file written on another machine
// may name one that is not, as a theme file may.
func validateUIOverride(ov UIOverride) error {
	for _, c := range []struct {
		field    string
		val      *int
		min, max int
	}{
		{uiFieldRadius, ov.Radius, 0, uiRadiusMax},
		{uiFieldBorderWidth, ov.BorderWidth, 0, uiBorderWidthMax},
		{uiFieldCursorSize, ov.CursorSize, uiCursorSizeMin, uiCursorSizeMax},
	} {
		if c.val != nil && (*c.val < c.min || *c.val > c.max) {
			return fmt.Errorf("%w: %s %d out of range [%d,%d]", ErrInvalidUI, c.field, *c.val, c.min, c.max)
		}
	}
	if ov.GlowIntensity != nil && (*ov.GlowIntensity < 0 || *ov.GlowIntensity > 1) {
		return fmt.Errorf("%w: %s %v out of range [0,1]", ErrInvalidUI, uiFieldGlow, *ov.GlowIntensity)
	}
	return validateUINames(ov)
}

func validateUINames(ov UIOverride) error {
	if ov.Layout != "" && !slices.Contains(UILayouts(), ov.Layout) {
		return fmt.Errorf("%w: unknown %s %q (one of %s)", ErrInvalidUI, uiFieldLayout, ov.Layout, strings.Join(UILayouts(), ", "))
	}
	// The name goes into Hyprland's and GTK's configs and is a directory name.
	if ov.Cursor != "" && (!isSafeFilename(ov.Cursor) || strings.ContainsAny(ov.Cursor, " \t\r\n\"'")) {
		return fmt.Errorf("%w: %s %q is not a cursor theme name", ErrInvalidUI, uiFieldCursor, ov.Cursor)
	}
	return nil
}

// uiErrorDetail is the error's text without the sentinel's prefix, for a
// message that already says what is wrong with which file.
func uiErrorDetail(err error) string {
	return strings.TrimPrefix(err.Error(), ErrInvalidUI.Error()+": ")
}

// clearThemeUIOverride drops a theme's entry when the theme is deleted or
// replaced by an import.
func (s *Service) clearThemeUIOverride(themeID string) error {
	// Without the file there is no entry, and nothing to lock or create.
	if _, err := os.Stat(s.deps.UIFile); err != nil {
		return nil
	}
	unlock, err := s.lockUIStore()
	if err != nil {
		return err
	}
	defer unlock()
	store, err := s.loadUIStore()
	if errors.Is(err, ErrInvalidUIStore) {
		// The last cleanup step of import and delete. A store that cannot be
		// read cannot be edited without losing its other entries, and it must
		// not fail a theme that is otherwise installed or removed.
		return nil
	}
	if err != nil {
		return err
	}
	if _, ok := store.Themes[themeID]; !ok {
		return nil
	}
	delete(store.Themes, themeID)
	return newWriteGuard(s.deps).Carry(s.deps.UIFile, func() error { return s.saveUIStore(store) })
}

// uiOverrideCursors names the cursor themes that entries of themes other than
// excludedID select, so deleting a theme keeps a cursor one of them uses.
func (s *Service) uiOverrideCursors(excludedID string) []string {
	st, err := s.loadUIStore()
	if err != nil {
		return nil
	}
	var out []string
	for id, ov := range st.Themes {
		if id != excludedID && ov.Cursor != "" {
			out = append(out, ov.Cursor)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
