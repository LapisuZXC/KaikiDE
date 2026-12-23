package theme

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
)

const defaultOrder = 100

var validThemeIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Service manages loading, validation, state persistence, and parallel application of themes.
type Service struct {
	deps Deps
}

// New creates a Service with safe defaults for unset paths.
func New(deps Deps) *Service {
	deps.ProcDir = fallbackStr(deps.ProcDir, "/proc")
	if deps.LookPath == nil {
		deps.LookPath = exec.LookPath
	}
	if deps.HomeDir != "" {
		deps.ConfigDir = fallbackStr(deps.ConfigDir, filepath.Join(deps.HomeDir, ".config"))
		deps.CacheDir = fallbackStr(deps.CacheDir, filepath.Join(deps.HomeDir, ".cache", "kaiki"))
		deps.StateDir = fallbackStr(deps.StateDir, filepath.Join(deps.HomeDir, ".local", "state", "kaiki"))
		deps.DataDir = fallbackStr(deps.DataDir, filepath.Join(deps.HomeDir, ".local", "share", "kaiki"))
		deps.SystemDataDir = fallbackStr(deps.SystemDataDir, "/usr/share/kaiki")
		deps.UserFontsDir = fallbackStr(deps.UserFontsDir, filepath.Join(deps.HomeDir, ".local", "share", "fonts", "kaiki"))
		deps.SystemIconsDir = fallbackStr(deps.SystemIconsDir, "/usr/share/icons")
	}
	if deps.ConfigDir != "" {
		kaiki := filepath.Join(deps.ConfigDir, "kaiki")
		deps.UserThemesDir = fallbackStr(deps.UserThemesDir, filepath.Join(kaiki, "themes"))
		deps.FontsFile = fallbackStr(deps.FontsFile, filepath.Join(kaiki, "fonts.json"))
		deps.UIFile = fallbackStr(deps.UIFile, filepath.Join(kaiki, "ui.json"))
		deps.SettingsFile = fallbackStr(deps.SettingsFile, filepath.Join(kaiki, "theme.json"))
	}
	if deps.StateFile == "" && deps.StateDir != "" {
		deps.StateFile = filepath.Join(deps.StateDir, "state.json")
	}
	return &Service{deps: deps}
}

// DiscoverIDs returns all available theme IDs (built-in and user) in deterministic (Order, ID) order.
func (s *Service) DiscoverIDs() ([]string, error) {
	rawMap, err := s.loadAllRaw()
	if err != nil {
		return nil, err
	}
	type item struct {
		id    string
		order int
	}
	items := make([]item, 0, len(rawMap))
	for id, raw := range rawMap {
		ord := defaultOrder
		if raw.Order != nil {
			ord = *raw.Order
		}
		items = append(items, item{id: id, order: ord})
	}
	slices.SortFunc(items, func(a, b item) int {
		if n := cmp.Compare(a.order, b.order); n != 0 {
			return n
		}
		return cmp.Compare(a.id, b.id)
	})
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.id
	}
	return out, nil
}

// Load loads a theme by ID as it is applied: the theme's own definition with
// the user's per-theme font (fonts.json) and look (ui.json) overrides on top.
func (s *Service) Load(id string) (ResolvedTheme, error) {
	resolved, err := s.loadThemeDefaults(id)
	if err != nil {
		return ResolvedTheme{}, err
	}
	if ov, ok := s.loadFontOverride(id); ok {
		resolved.Fonts = applyFontOverride(resolved.Fonts, ov)
	}
	if ov, ok := s.loadUIOverride(id); ok {
		resolved = applyUIOverride(resolved, ov)
	}
	return resolved, nil
}

// loadThemeDefaults resolves a theme without the user's overrides: `extends`
// inheritance and palette/ANSI auto-derivation only.
func (s *Service) loadThemeDefaults(id string) (ResolvedTheme, error) {
	rawMap, err := s.loadAllRaw()
	if err != nil {
		return ResolvedTheme{}, err
	}
	merged, err := resolveInheritance(rawMap, id, make(map[string]bool))
	if err != nil {
		return ResolvedTheme{}, err
	}
	return normalizeTheme(id, merged)
}

// List returns a compact summary of all themes with the active one marked.
func (s *Service) List() ([]Summary, error) {
	ids, err := s.DiscoverIDs()
	if err != nil {
		return nil, err
	}
	activeID, _ := s.CurrentID()
	out := make([]Summary, 0, len(ids))
	for _, id := range ids {
		t, err := s.Load(id)
		if err != nil {
			return nil, err
		}
		out = append(out, Summary{
			ID:        t.ID,
			Order:     t.Order,
			Short:     t.Short,
			Label:     t.Label,
			Variant:   t.Variant,
			IconGlyph: t.IconGlyph,
			Active:    t.ID == activeID,
			Builtin:   isBuiltinTheme(t.ID),
			Swatches:  []string{t.Colors.BG0, t.Colors.Accent1, t.Colors.Accent2},
		})
	}
	return out, nil
}

// ValidateAll validates all discovered themes.
func (s *Service) ValidateAll() ([]ValidationResult, error) {
	ids, err := s.DiscoverIDs()
	if err != nil {
		return nil, err
	}
	out := make([]ValidationResult, 0, len(ids))
	for _, id := range ids {
		t, err := s.Load(id)
		if err != nil {
			out = append(out, ValidationResult{ID: id, Valid: false, Errors: []string{err.Error()}, Warnings: []string{}})
			continue
		}
		res := Validate(t)
		if err := s.checkFastfetchLogo(t); err != nil {
			res.Warnings = append(res.Warnings, err.Error())
		}
		out = append(out, res)
	}
	return out, nil
}

func (s *Service) loadAllRaw() (map[string]RawTheme, error) {
	out := make(map[string]RawTheme)
	if err := loadRawFromFS(configs.Themes, "themes", out); err != nil {
		return nil, err
	}
	if s.deps.UserThemesDir != "" {
		if _, err := os.Stat(s.deps.UserThemesDir); err == nil {
			if err := loadRawFromFS(os.DirFS(s.deps.UserThemesDir), ".", out); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func loadRawFromFS(fsys fs.FS, dir string, dst map[string]RawTheme) error {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return fmt.Errorf("read themes dir %s: %w", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() || !isThemeJSONFile(e.Name()) {
			continue
		}
		if err := loadOneRawTheme(fsys, dir, e.Name(), dst); err != nil {
			return err
		}
	}
	return nil
}

func isThemeJSONFile(name string) bool {
	return strings.HasSuffix(name, ".json") && !strings.HasPrefix(name, "_") && !strings.HasSuffix(name, ".schema.json")
}

func loadOneRawTheme(fsys fs.FS, dir, name string, dst map[string]RawTheme) error {
	path := name
	if dir != "." {
		path = dir + "/" + name
	}
	rawBytes, err := fs.ReadFile(fsys, path)
	if err != nil {
		return fmt.Errorf("read theme %s: %w", path, err)
	}
	var rt RawTheme
	if err := json.Unmarshal(rawBytes, &rt); err != nil {
		return fmt.Errorf("%w: parse %s: %w", ErrInvalidTheme, path, err)
	}
	id := strings.TrimSuffix(name, ".json")
	if err := validateThemeID(id); err != nil {
		return err
	}
	if err := validateRawStrings(id, rt); err != nil {
		return err
	}
	dst[id] = rt
	return nil
}

func validateThemeID(id string) error {
	if id == "next" || id == "prev" || strings.Contains(id, "..") || !validThemeIDRe.MatchString(id) {
		return fmt.Errorf("%w: invalid theme id %q", ErrInvalidTheme, id)
	}
	return nil
}

func validateRawStrings(id string, rt RawTheme) error {
	singleLine := []struct {
		field string
		val   string
	}{
		{"short", rt.Short},
		{"label", rt.Label},
		{"icon_glyph", rt.IconGlyph},
		{"cursor", rt.Cursor},
		{"wallpaper_dir", rt.WallpaperDir},
		{"default_wallpaper", rt.DefaultWallpaper},
		{"emblem", rt.Emblem},
	}
	for _, s := range singleLine {
		if strings.ContainsAny(s.val, "\r\n") {
			return fmt.Errorf("%w: theme %q field %s contains newline", ErrInvalidTheme, id, s.field)
		}
	}
	if strings.ContainsAny(rt.Cursor, " \t") {
		return fmt.Errorf("%w: theme %q cursor %q contains whitespace", ErrInvalidTheme, id, rt.Cursor)
	}
	if rt.DefaultWallpaper != "" && !isSafeFilename(rt.DefaultWallpaper) {
		return fmt.Errorf("%w: theme %q default_wallpaper %q must be a plain filename", ErrInvalidTheme, id, rt.DefaultWallpaper)
	}
	for _, ic := range rt.IconThemes {
		if strings.ContainsAny(ic, "\r\n") {
			return fmt.Errorf("%w: theme %q icon_themes entry contains newline", ErrInvalidTheme, id)
		}
	}
	return validateStyleBundles(id, rt)
}

func validateStyleBundles(id string, rt RawTheme) error {
	if err := validateClockConfig(id, rt.Clock); err != nil {
		return err
	}
	if err := validateUIConfig(id, rt.UI); err != nil {
		return err
	}
	if err := validateFontConfig(id, rt.Fonts); err != nil {
		return err
	}
	return validateAnimConfig(id, rt.Anim)
}

func validateFontConfig(id string, f *FontConfig) error {
	if f == nil {
		return nil
	}
	fields := []struct {
		name string
		vals []string
	}{
		{"fonts.ui", []string{f.UI}},
		{"fonts.mono", []string{f.Mono}},
		{"fonts.cjk", []string{f.CJK}},
		{"fonts.fallback", f.Fallback},
		{"fonts.packages", f.Packages},
	}
	for _, grp := range fields {
		for _, v := range grp.vals {
			if strings.ContainsAny(v, "\r\n\"") {
				return fmt.Errorf("%w: theme %q %s contains forbidden characters", ErrInvalidTheme, id, grp.name)
			}
		}
	}
	return checkIntRange(id, "fonts.size", f.Size, 6, 32)
}

func validateClockConfig(id string, clk *ClockConfig) error {
	if clk == nil {
		return nil
	}
	for _, f := range []struct {
		name, val string
	}{
		{"clock.style", clk.Style},
		{"clock.position", clk.Position},
		{"clock.size", clk.Size},
		{"clock.font", clk.Font},
	} {
		if strings.ContainsAny(f.val, "\r\n") {
			return fmt.Errorf("%w: theme %q field %s contains newline", ErrInvalidTheme, id, f.name)
		}
	}
	return nil
}

func validateUIConfig(id string, ui *UIConfig) error {
	if ui == nil {
		return nil
	}
	if strings.ContainsAny(ui.Layout, "\r\n") {
		return fmt.Errorf("%w: theme %q field ui.layout contains newline", ErrInvalidTheme, id)
	}
	if err := checkIntRange(id, "ui.radius", ui.Radius, 0, uiRadiusMax); err != nil {
		return err
	}
	if err := checkIntRange(id, "ui.border_width", ui.BorderWidth, 0, uiBorderWidthMax); err != nil {
		return err
	}
	if ui.GlowIntensity != nil && (*ui.GlowIntensity < 0.0 || *ui.GlowIntensity > 1.0) {
		return fmt.Errorf("%w: theme %q ui.glow_intensity %v out of range [0,1]", ErrInvalidTheme, id, *ui.GlowIntensity)
	}
	return nil
}

func validateAnimConfig(id string, cfg *AnimConfig) error {
	if cfg == nil {
		return nil
	}
	checks := []struct {
		field, val string
		allowed    []string
	}{
		{"anim.engine", cfg.Engine, []string{"auto", "hyprimate", "native"}},
		{"anim.window_style", cfg.WindowStyle, []string{"cloth", "liquid", "paper", "bubble", "smoke", "swarm", "construction", "burn"}},
		{"anim.intensity", cfg.Intensity, []string{"full", "reduced", "minimal"}},
		{"anim.speed", cfg.Speed, []string{"fast", "normal", "smooth"}},
	}
	for _, c := range checks {
		if c.val != "" && !slices.Contains(c.allowed, c.val) {
			return fmt.Errorf("%w: theme %q invalid %s %q", ErrInvalidTheme, id, c.field, c.val)
		}
	}
	return nil
}

func checkIntRange(id, field string, val *int, minVal, maxVal int) error {
	if val != nil && (*val < minVal || *val > maxVal) {
		return fmt.Errorf("%w: theme %q %s %d out of range [%d,%d]", ErrInvalidTheme, id, field, *val, minVal, maxVal)
	}
	return nil
}

func normalizeTheme(id string, raw RawTheme) (ResolvedTheme, error) {
	palette, variant, err := DerivePalette(raw.Colors, raw.Variant)
	if err != nil {
		return ResolvedTheme{}, err
	}
	ansi, err := resolveANSI(raw.ANSI, palette, variant)
	if err != nil {
		return ResolvedTheme{}, err
	}
	ord := defaultOrder
	if raw.Order != nil {
		ord = *raw.Order
	}
	fastfetch, err := resolveFastfetchConfig(id, raw.Fastfetch)
	if err != nil {
		return ResolvedTheme{}, err
	}
	cursorSize := raw.CursorSize
	if cursorSize <= 0 {
		cursorSize = 24
	}
	return ResolvedTheme{
		ID:               id,
		Order:            ord,
		Short:            fallbackStr(raw.Short, autoShort(id)),
		Label:            fallbackStr(raw.Label, autoLabel(id)),
		Variant:          variant,
		IconGlyph:        fallbackStr(raw.IconGlyph, "󰏘"),
		WallpaperDir:     raw.WallpaperDir,
		DefaultWallpaper: raw.DefaultWallpaper,
		Emblem:           raw.Emblem,
		Cursor:           fallbackStr(raw.Cursor, "Bibata-Modern-Classic"),
		CursorSize:       cursorSize,
		IconThemes:       defaultIconThemes(raw.IconThemes, variant),
		Colors:           palette,
		ANSI:             ansi,
		Clock:            resolveClockConfig(raw.Clock),
		UI:               resolveUIConfig(raw.UI, variant),
		Anim:             resolveAnimConfig(raw.Anim),
		Fonts:            resolveFontConfig(raw.Fonts),
		Fastfetch:        fastfetch,
	}, nil
}

func resolveFontConfig(raw *FontConfig) ResolvedFonts {
	out := ResolvedFonts{
		UI:   "JetBrainsMono Nerd Font",
		Mono: "JetBrainsMono Nerd Font",
		CJK:  "Noto Sans CJK JP",
		Size: 10,
	}
	if raw == nil {
		return out
	}
	out.UI = fallbackStr(raw.UI, out.UI)
	out.Mono = fallbackStr(raw.Mono, out.Mono)
	out.CJK = fallbackStr(raw.CJK, out.CJK)
	if raw.Size != nil {
		out.Size = *raw.Size
	}
	out.Fallback = slices.Clone(raw.Fallback)
	out.Packages = slices.Clone(raw.Packages)
	return out
}

func resolveClockConfig(raw *ClockConfig) ClockConfig {
	out := ClockConfig{
		Style:    "editorial",
		Position: "top-center",
		Size:     "M",
	}
	if raw == nil {
		return out
	}
	out.Style = fallbackStr(raw.Style, out.Style)
	out.Position = fallbackStr(raw.Position, out.Position)
	out.Size = fallbackStr(raw.Size, out.Size)
	out.Font = raw.Font
	return out
}

func resolveAnimConfig(raw *AnimConfig) AnimConfig {
	if raw == nil {
		return AnimConfig{}
	}
	return AnimConfig{
		Engine:        raw.Engine,
		WindowStyle:   raw.WindowStyle,
		Intensity:     raw.Intensity,
		Speed:         raw.Speed,
		DragEnabled:   cloneBoolPtr(raw.DragEnabled),
		BorderShimmer: cloneBoolPtr(raw.BorderShimmer),
		BlurEnabled:   cloneBoolPtr(raw.BlurEnabled),
	}
}

func resolveUIConfig(raw *UIConfig, variant string) ResolvedUI {
	out := ResolvedUI{
		Radius:        12,
		BorderWidth:   1,
		GlowIntensity: 0.16,
		Layout:        "glass",
	}
	if variant == "light" {
		out.GlowIntensity = 0.0
		out.Layout = "ledger"
	}
	if raw == nil {
		return out
	}
	if raw.Radius != nil {
		out.Radius = *raw.Radius
	}
	if raw.BorderWidth != nil {
		out.BorderWidth = *raw.BorderWidth
	}
	if raw.GlowIntensity != nil {
		out.GlowIntensity = *raw.GlowIntensity
	}
	out.Layout = fallbackStr(raw.Layout, out.Layout)
	return out
}

func defaultIconThemes(raw []string, variant string) []string {
	if len(raw) > 0 {
		return raw
	}
	if variant == "light" {
		return []string{"Papirus-Light", "Adwaita"}
	}
	return []string{"Papirus-Dark", "Adwaita"}
}

func fallbackStr(val, def string) string {
	if val != "" {
		return val
	}
	return def
}

func resolveANSI(raw []string, p Palette, variant string) ([]string, error) {
	if len(raw) == 0 {
		return DeriveANSI(p, variant), nil
	}
	if len(raw) != 16 {
		return nil, fmt.Errorf("%w: ansi must contain 16 colors, got %d", ErrInvalidTheme, len(raw))
	}
	out := make([]string, 16)
	for i, s := range raw {
		c, err := wcag.ParseHex(s)
		if err != nil {
			return nil, fmt.Errorf("%w: ansi[%d]: %w", ErrInvalidTheme, i, err)
		}
		out[i] = c.Hex()
	}
	return out, nil
}
