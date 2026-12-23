// Package overlay owns configuration and validation for Quickshell desktop overlays (desktop-clock and activate-linux).
package overlay

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/google/renameio/v2"
)

// Domain sentinel errors for overlay configuration and state.
var (
	ErrInvalidConfig   = errors.New("invalid overlay config")
	ErrInvalidStyle    = errors.New("invalid clock style")
	ErrInvalidPosition = errors.New("invalid clock position")
	ErrInvalidSize     = errors.New("invalid clock size")
	ErrInvalidLang     = errors.New("invalid watermark language")
	ErrInvalidTarget   = errors.New("invalid overlay target")
	ErrInvalidState    = errors.New("invalid overlay state file")
)

// ClockStyle selects one of the six desktop-clock visual styles.
type ClockStyle string

// Supported desktop-clock styles.
const (
	StyleStacked   ClockStyle = "stacked"
	StyleOutline   ClockStyle = "outline"
	StyleEditorial ClockStyle = "editorial"
	StyleCyber     ClockStyle = "cyber"
	StyleAnalog    ClockStyle = "analog"
	StyleJapanese  ClockStyle = "japanese"
)

// ClockPosition anchors desktop-clock on the screen.
type ClockPosition string

// Supported desktop-clock positions.
const (
	PosTopLeft     ClockPosition = "top-left"
	PosTopCenter   ClockPosition = "top-center"
	PosTopRight    ClockPosition = "top-right"
	PosCenter      ClockPosition = "center"
	PosBottomLeft  ClockPosition = "bottom-left"
	PosBottomRight ClockPosition = "bottom-right"
)

// ClockSize selects the desktop-clock scale preset (S, M, L).
type ClockSize string

// Supported desktop-clock size presets.
const (
	SizeS ClockSize = "S"
	SizeM ClockSize = "M"
	SizeL ClockSize = "L"
)

// WatermarkLang selects the language for the activate-linux watermark overlay.
type WatermarkLang string

// Supported activate-linux languages.
const (
	LangRU WatermarkLang = "ru"
	LangEN WatermarkLang = "en"
)

// ClockConfig stores desktop-clock settings.
type ClockConfig struct {
	Enabled  bool          `json:"enabled"`
	Style    ClockStyle    `json:"style"`
	Position ClockPosition `json:"position"`
	Size     ClockSize     `json:"size"`
}

// ClockPreset holds optional clock fields: a theme's defaults, a saved per-theme
// override, or the clock part of a Patch. An empty field means "not set".
//
// Enabled is only meaningful in a Patch. Whether the clock shows is one global
// choice, so a per-theme preset never carries it (see ClockConfig.ToPreset).
type ClockPreset struct {
	Enabled  *bool         `json:"enabled,omitempty"`
	Style    ClockStyle    `json:"style,omitempty"`
	Position ClockPosition `json:"position,omitempty"`
	Size     ClockSize     `json:"size,omitempty"`
}

// ActivateConfig stores activate-linux watermark settings.
type ActivateConfig struct {
	Enabled bool          `json:"enabled"`
	Lang    WatermarkLang `json:"lang"`
}

// ActivatePatch names the watermark fields a Patch changes; an empty field is left as it is.
type ActivatePatch struct {
	Enabled *bool         `json:"enabled,omitempty"`
	Lang    WatermarkLang `json:"lang,omitempty"`
}

// Patch names the overlay fields to change. Everything it leaves empty keeps
// the value on disk, so a client never has to send back a copy of the config
// it read earlier.
type Patch struct {
	Clock         ClockPreset   `json:"clock"`
	ActivateLinux ActivatePatch `json:"activate_linux"`
}

// Validate checks the fields a Patch sets.
func (p Patch) Validate() error {
	if err := p.Clock.Validate(); err != nil {
		return err
	}
	if lang := p.ActivateLinux.Lang; lang != "" && !isValidLang(lang) {
		return fmt.Errorf("%w: %q", ErrInvalidLang, lang)
	}
	return nil
}

// Config stores persistent overlay configuration (~/.config/kaiki/overlay.json).
type Config struct {
	Clock         ClockConfig            `json:"clock"`
	ActivateLinux ActivateConfig         `json:"activate_linux"`
	Themes        map[string]ClockPreset `json:"themes,omitempty"`
}

// StyleMeta describes metadata for a clock style (for CLI and UI).
type StyleMeta struct {
	ID         ClockStyle `json:"id"`
	Name       string     `json:"name"`
	HasSeconds bool       `json:"has_seconds"`
}

// DefaultConfig returns the clean-Arch default overlay configuration (activate-linux disabled by default).
func DefaultConfig() Config {
	return Config{
		Clock: ClockConfig{
			Enabled:  true,
			Style:    StyleStacked,
			Position: PosTopRight,
			Size:     SizeM,
		},
		ActivateLinux: ActivateConfig{
			Enabled: false,
			Lang:    LangEN,
		},
	}
}

// Styles returns metadata for all six supported clock styles.
func Styles() []StyleMeta {
	return []StyleMeta{
		{ID: StyleStacked, Name: "Poster Stack", HasSeconds: false},
		{ID: StyleOutline, Name: "Neon Outline", HasSeconds: false},
		{ID: StyleEditorial, Name: "Editorial", HasSeconds: false},
		{ID: StyleCyber, Name: "Cyber HUD", HasSeconds: true},
		{ID: StyleAnalog, Name: "Analog Dial", HasSeconds: true},
		{ID: StyleJapanese, Name: "Kanji Minimal", HasSeconds: false},
	}
}

// StyleHasSeconds reports whether the clock style displays seconds.
func StyleHasSeconds(style ClockStyle) bool {
	return style == StyleCyber || style == StyleAnalog
}

// CanvasSize returns logical overlay dimensions (width, height) for a style and size preset.
func CanvasSize(style ClockStyle, size ClockSize) (int, int) {
	bw, bh := baseCanvasDimensions(style)
	scale := sizeMultiplier(size)
	return int(math.Round(float64(bw) * scale)), int(math.Round(float64(bh) * scale))
}

func baseCanvasDimensions(style ClockStyle) (int, int) {
	switch style {
	case StyleOutline:
		return 440, 200
	case StyleEditorial:
		return 430, 195
	case StyleCyber:
		return 420, 175
	case StyleAnalog:
		return 260, 295
	case StyleJapanese:
		return 410, 210
	default:
		return 320, 290
	}
}

func sizeMultiplier(size ClockSize) float64 {
	switch size {
	case SizeS:
		return 0.78
	case SizeL:
		return 1.24
	default:
		return 1.0
	}
}

// ValidateConfig checks clock style, position, size, watermark language, and per-theme presets.
func ValidateConfig(cfg Config) error {
	if !isValidStyle(cfg.Clock.Style) {
		return fmt.Errorf("%w: %q", ErrInvalidStyle, cfg.Clock.Style)
	}
	if !isValidPosition(cfg.Clock.Position) {
		return fmt.Errorf("%w: %q", ErrInvalidPosition, cfg.Clock.Position)
	}
	if !isValidSize(cfg.Clock.Size) {
		return fmt.Errorf("%w: %q", ErrInvalidSize, cfg.Clock.Size)
	}
	if !isValidLang(cfg.ActivateLinux.Lang) {
		return fmt.Errorf("%w: %q", ErrInvalidLang, cfg.ActivateLinux.Lang)
	}
	for id, preset := range cfg.Themes {
		if err := preset.Validate(); err != nil {
			return fmt.Errorf("theme %q: %w", id, err)
		}
	}
	return nil
}

// Validate checks non-empty fields in a ClockPreset.
func (p ClockPreset) Validate() error {
	if p.Style != "" && !isValidStyle(p.Style) {
		return fmt.Errorf("%w: %q", ErrInvalidStyle, p.Style)
	}
	if p.Position != "" && !isValidPosition(p.Position) {
		return fmt.Errorf("%w: %q", ErrInvalidPosition, p.Position)
	}
	if p.Size != "" && !isValidSize(p.Size) {
		return fmt.Errorf("%w: %q", ErrInvalidSize, p.Size)
	}
	return nil
}

// ToPreset captures the clock's look as a per-theme preset. Enabled is left
// out on purpose: the look follows the theme, but hiding the clock is one
// choice for the whole desktop, and a saved copy of it would switch the clock
// back on at the next theme switch.
func (c ClockConfig) ToPreset() ClockPreset {
	return ClockPreset{
		Style:    c.Style,
		Position: c.Position,
		Size:     c.Size,
	}
}

// WithPreset overlays non-empty fields from p onto a copy of c.
func (c ClockConfig) WithPreset(p ClockPreset) ClockConfig {
	out := c
	if p.Enabled != nil {
		out.Enabled = *p.Enabled
	}
	if p.Style != "" {
		out.Style = p.Style
	}
	if p.Position != "" {
		out.Position = p.Position
	}
	if p.Size != "" {
		out.Size = p.Size
	}
	return out
}

func isValidStyle(s ClockStyle) bool {
	switch s {
	case StyleStacked, StyleOutline, StyleEditorial, StyleCyber, StyleAnalog, StyleJapanese:
		return true
	default:
		return false
	}
}

func isValidPosition(p ClockPosition) bool {
	switch p {
	case PosTopLeft, PosTopCenter, PosTopRight, PosCenter, PosBottomLeft, PosBottomRight:
		return true
	default:
		return false
	}
}

func isValidSize(s ClockSize) bool {
	return s == SizeS || s == SizeM || s == SizeL
}

func isValidLang(l WatermarkLang) bool {
	return l == LangRU || l == LangEN
}

func (a ActivateConfig) withPatch(p ActivatePatch) ActivateConfig {
	if p.Enabled != nil {
		a.Enabled = *p.Enabled
	}
	if p.Lang != "" {
		a.Lang = p.Lang
	}
	return a
}

func loadConfigFile(path string) (Config, error) {
	cfg := DefaultConfig()
	if path == "" {
		return cfg, nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read overlay config: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Config{}, fmt.Errorf("%w: %s must contain a JSON object", ErrInvalidState, path)
	}
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return Config{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidState, path, err)
	}
	if err := ValidateConfig(cfg); err != nil {
		return Config{}, fmt.Errorf("%w: %s: %w", ErrInvalidState, path, err)
	}
	// Whether the clock shows was once saved per theme. Those entries do
	// nothing now; dropping them here keeps them out of every later save, so
	// the file stops showing a switch that is not one.
	for id, preset := range cfg.Themes {
		if preset.Enabled != nil {
			preset.Enabled = nil
			cfg.Themes[id] = preset
		}
	}
	return cfg, nil
}

func saveConfigFile(path string, cfg Config) error {
	if err := ValidateConfig(cfg); err != nil {
		return err
	}
	if path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal overlay config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create overlay config dir: %w", err)
	}
	return renameio.WriteFile(path, append(raw, '\n'), 0o600)
}
