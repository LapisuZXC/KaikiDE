// Package anim manages Hyprland 0.57 animations (hyprimate first-class with native ABI fallback).
package anim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// Sentinel errors for the animation and hyprimate builder domain.
var (
	ErrInvalidConfig     = errors.New("invalid animation config")
	ErrMissingDependency = errors.New("missing build dependency")
	ErrBuildFailed       = errors.New("hyprimate build failed")
	ErrChecksumMismatch  = errors.New("checksum mismatch")
	ErrUnsafeURL         = errors.New("unsafe download url")
)

// Engine selects the desired or effective animation engine.
type Engine string

// Supported animation engine selection modes.
const (
	EngineAuto      Engine = "auto"
	EngineHyprimate Engine = "hyprimate"
	EngineNative    Engine = "native"
)

// WindowStyle specifies the physics window shader for hyprimate.
type WindowStyle string

// Supported hyprimate window shader styles.
const (
	StyleCloth        WindowStyle = "cloth"
	StyleLiquid       WindowStyle = "liquid"
	StylePaper        WindowStyle = "paper"
	StyleBubble       WindowStyle = "bubble"
	StyleSmoke        WindowStyle = "smoke"
	StyleSwarm        WindowStyle = "swarm"
	StyleConstruction WindowStyle = "construction"
	StyleBurn         WindowStyle = "burn"
)

// Intensity controls animation physics strength and motion phases.
type Intensity string

// Supported animation intensity presets.
const (
	IntensityFull    Intensity = "full"
	IntensityReduced Intensity = "reduced"
	IntensityMinimal Intensity = "minimal"
)

// Speed controls the animation duration multiplier.
type Speed string

// Supported animation speed presets.
const (
	SpeedFast   Speed = "fast"
	SpeedNormal Speed = "normal"
	SpeedSmooth Speed = "smooth"
)

// ThemePreset holds optional per-theme animation defaults or saved user overrides.
type ThemePreset struct {
	Engine        Engine      `json:"engine,omitempty"`
	WindowStyle   WindowStyle `json:"window_style,omitempty"`
	Intensity     Intensity   `json:"intensity,omitempty"`
	Speed         Speed       `json:"speed,omitempty"`
	DragEnabled   *bool       `json:"drag_enabled,omitempty"`
	NativeWobble  *bool       `json:"native_wobble,omitempty"`
	BorderShimmer *bool       `json:"border_shimmer,omitempty"`
	BlurEnabled   *bool       `json:"blur_enabled,omitempty"`
}

// Config describes the persistent user animation configuration (~/.config/kaiki/anim.json).
type Config struct {
	Engine        Engine                 `json:"engine"`
	WindowStyle   WindowStyle            `json:"window_style"`
	Intensity     Intensity              `json:"intensity"`
	Speed         Speed                  `json:"speed"`
	DragEnabled   bool                   `json:"drag_enabled"`
	NativeWobble  bool                   `json:"native_wobble"`
	BorderShimmer bool                   `json:"border_shimmer"`
	BlurEnabled   bool                   `json:"blur_enabled"`
	Themes        map[string]ThemePreset `json:"themes,omitempty"`
}

// DefaultConfig returns the default KaikiDE configuration (ADR-0003: auto -> hyprimate first-class).
func DefaultConfig() Config {
	return Config{
		Engine:        EngineAuto,
		WindowStyle:   StyleCloth,
		Intensity:     IntensityFull,
		Speed:         SpeedNormal,
		DragEnabled:   true,
		NativeWobble:  true,
		BorderShimmer: true,
		BlurEnabled:   true,
	}
}

// ValidStyles returns all supported hyprimate window styles.
func ValidStyles() []WindowStyle {
	return []WindowStyle{
		StyleCloth, StyleLiquid, StylePaper, StyleBubble,
		StyleSmoke, StyleSwarm, StyleConstruction, StyleBurn,
	}
}

// Validate checks every enum in Config and all saved per-theme overrides.
func (c Config) Validate() error {
	if !slices.Contains([]Engine{EngineAuto, EngineHyprimate, EngineNative}, c.Engine) {
		return fmt.Errorf("%w: engine %q", ErrInvalidConfig, c.Engine)
	}
	if !slices.Contains(ValidStyles(), c.WindowStyle) {
		return fmt.Errorf("%w: window_style %q", ErrInvalidConfig, c.WindowStyle)
	}
	if !slices.Contains([]Intensity{IntensityFull, IntensityReduced, IntensityMinimal}, c.Intensity) {
		return fmt.Errorf("%w: intensity %q", ErrInvalidConfig, c.Intensity)
	}
	if !slices.Contains([]Speed{SpeedFast, SpeedNormal, SpeedSmooth}, c.Speed) {
		return fmt.Errorf("%w: speed %q", ErrInvalidConfig, c.Speed)
	}
	for id, preset := range c.Themes {
		if err := preset.Validate(); err != nil {
			return fmt.Errorf("theme %q: %w", id, err)
		}
	}
	return nil
}

// Validate checks non-empty fields in a ThemePreset.
func (p ThemePreset) Validate() error {
	if p.Engine != "" && !slices.Contains([]Engine{EngineAuto, EngineHyprimate, EngineNative}, p.Engine) {
		return fmt.Errorf("%w: engine %q", ErrInvalidConfig, p.Engine)
	}
	if p.WindowStyle != "" && !slices.Contains(ValidStyles(), p.WindowStyle) {
		return fmt.Errorf("%w: window_style %q", ErrInvalidConfig, p.WindowStyle)
	}
	if p.Intensity != "" && !slices.Contains([]Intensity{IntensityFull, IntensityReduced, IntensityMinimal}, p.Intensity) {
		return fmt.Errorf("%w: intensity %q", ErrInvalidConfig, p.Intensity)
	}
	if p.Speed != "" && !slices.Contains([]Speed{SpeedFast, SpeedNormal, SpeedSmooth}, p.Speed) {
		return fmt.Errorf("%w: speed %q", ErrInvalidConfig, p.Speed)
	}
	return nil
}

// ToPreset captures active animation fields as a ThemePreset.
func (c Config) ToPreset() ThemePreset {
	return ThemePreset{
		Engine:        c.Engine,
		WindowStyle:   c.WindowStyle,
		Intensity:     c.Intensity,
		Speed:         c.Speed,
		DragEnabled:   boolPtr(c.DragEnabled),
		NativeWobble:  boolPtr(c.NativeWobble),
		BorderShimmer: boolPtr(c.BorderShimmer),
		BlurEnabled:   boolPtr(c.BlurEnabled),
	}
}

// WithPreset overlays non-empty fields from p onto a copy of c while preserving c.Themes.
func (c Config) WithPreset(p ThemePreset) Config {
	out := c
	if p.Engine != "" {
		out.Engine = p.Engine
	}
	if p.WindowStyle != "" {
		out.WindowStyle = p.WindowStyle
	}
	if p.Intensity != "" {
		out.Intensity = p.Intensity
	}
	if p.Speed != "" {
		out.Speed = p.Speed
	}
	if p.DragEnabled != nil {
		out.DragEnabled = *p.DragEnabled
	}
	if p.NativeWobble != nil {
		out.NativeWobble = *p.NativeWobble
	}
	if p.BorderShimmer != nil {
		out.BorderShimmer = *p.BorderShimmer
	}
	if p.BlurEnabled != nil {
		out.BlurEnabled = *p.BlurEnabled
	}
	return out
}

func boolPtr(v bool) *bool {
	return &v
}

// equal compares two presets by value; == would compare the bool pointers.
func (p ThemePreset) equal(o ThemePreset) bool {
	return p.Engine == o.Engine && p.WindowStyle == o.WindowStyle && p.Intensity == o.Intensity && p.Speed == o.Speed &&
		equalBool(p.DragEnabled, o.DragEnabled) && equalBool(p.NativeWobble, o.NativeWobble) &&
		equalBool(p.BorderShimmer, o.BorderShimmer) && equalBool(p.BlurEnabled, o.BlurEnabled)
}

func equalBool(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// HyprClient is the narrow port to Hyprland IPC for ABI checks and plugin management.
type HyprClient interface {
	Version(ctx context.Context) (hypripc.VersionInfo, error)
	PluginList(ctx context.Context) ([]hypripc.PluginInfo, error)
	PluginLoad(ctx context.Context, path string) error
	PluginUnload(ctx context.Context, path string) error
	ConfigErrors(ctx context.Context) ([]string, error)
	Reload(ctx context.Context) error
}

// CommandRunner abstracts external build tools (git, cmake, make, pkg-config, tar, Hyprland).
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

// Notifier sends optional SwayNC fallback alerts after Hyprland updates.
type Notifier interface {
	Notify(ctx context.Context, title, body string) error
}

// HTTPClient fetches allowlisted toolchain archives (WASI SDK / Wasmtime).
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Deps supplies filesystem paths and runtime adapters for Service.
type Deps struct {
	HomeDir        string
	ConfigDir      string
	CacheDir       string
	DataDir        string
	WaylandDisplay string
	Hypr           HyprClient
	Runner         CommandRunner
	Notifier       Notifier
	HTTP           HTTPClient
	LookPath       func(file string) (string, error)
	Now            func() time.Time
	MemTotalBytes  func() uint64
	NumCPU         func() int
}

// Service manages animation config, ABI checks, animations.lua generation, and hyprimate builds.
type Service struct {
	deps Deps
}

// New creates a Service with safe defaults for unset paths.
func New(deps Deps) *Service {
	if deps.HomeDir != "" {
		if deps.ConfigDir == "" {
			deps.ConfigDir = filepath.Join(deps.HomeDir, ".config")
		}
		if deps.CacheDir == "" {
			deps.CacheDir = filepath.Join(deps.HomeDir, ".cache", "kaiki")
		}
		if deps.DataDir == "" {
			deps.DataDir = filepath.Join(deps.HomeDir, ".local", "share", "kaiki")
		}
	}
	if deps.LookPath == nil {
		deps.LookPath = exec.LookPath
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.MemTotalBytes == nil {
		deps.MemTotalBytes = readLinuxMemTotalBytes
	}
	if deps.NumCPU == nil {
		deps.NumCPU = runtime.NumCPU
	}
	return &Service{deps: deps}
}

// ConfigPath returns the path to the animations JSON config.
func (s *Service) ConfigPath() string {
	if s.deps.ConfigDir == "" {
		return ""
	}
	return filepath.Join(s.deps.ConfigDir, "kaiki", "anim.json")
}

// OutputLuaPath returns the path to the generated animations.lua file.
func (s *Service) OutputLuaPath() string {
	if s.deps.CacheDir == "" {
		return ""
	}
	return filepath.Join(s.deps.CacheDir, "animations.lua")
}

// HyprimateDir returns the user directory for hyprimate artifacts and toolchains.
func (s *Service) HyprimateDir() string {
	if s.deps.DataDir == "" {
		return ""
	}
	return filepath.Join(s.deps.DataDir, "hyprimate")
}

// SOPath returns the expected path to the compiled hyprimate.so plugin.
func (s *Service) SOPath() string {
	if dir := s.HyprimateDir(); dir != "" {
		return filepath.Join(dir, "hyprimate.so")
	}
	return ""
}

// ABIStampPath returns the path to the abi.json stamp file.
func (s *Service) ABIStampPath() string {
	if dir := s.HyprimateDir(); dir != "" {
		return filepath.Join(dir, "abi.json")
	}
	return ""
}

// LoadConfig reads anim.json (returns DefaultConfig if absent; invalid JSON errors).
func (s *Service) LoadConfig() (Config, error) {
	cfg := DefaultConfig()
	path := s.ConfigPath()
	if path == "" {
		return cfg, nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read anim config: %w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Config{}, fmt.Errorf("%w: %s must contain a JSON object", ErrInvalidConfig, path)
	}
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return Config{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidConfig, path, err)
	}
	if err := cfg.Validate(); err != nil {
		// Name the file: the error reaches a user who has to open it.
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// SaveConfig validates and atomically persists anim.json.
func (s *Service) SaveConfig(cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	path := s.ConfigPath()
	if path == "" {
		return fmt.Errorf("%w: config directory is not configured", ErrInvalidConfig)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal anim config: %w", err)
	}
	return writeFileAtomic(path, append(raw, '\n'), 0o600)
}

// UpdateConfigForTheme merges patch into anim.json and records the result as
// themeID's preset, leaving the presets of other themes alone.
//
// The merge starts from the file on disk, so a caller names only what it
// changes and cannot write back a stale copy of the rest. A file that does not
// parse is an error and stays as the user left it. A patch that changes
// nothing writes nothing: choosing the value already in effect must not turn a
// theme's defaults into a saved override.
func (s *Service) UpdateConfigForTheme(themeID string, patch ThemePreset) (Config, error) {
	if err := patch.Validate(); err != nil {
		return Config{}, err
	}
	cur, err := s.LoadConfig()
	if err != nil {
		return Config{}, err
	}
	next := cur.WithPreset(patch)
	if next.ToPreset().equal(cur.ToPreset()) {
		return cur, nil
	}
	next.Themes = maps.Clone(cur.Themes)
	if themeID != "" {
		if next.Themes == nil {
			next.Themes = make(map[string]ThemePreset)
		}
		next.Themes[themeID] = next.ToPreset()
	}
	if err := s.SaveConfig(next); err != nil {
		return Config{}, err
	}
	return next, nil
}

// ResetThemeOverride removes any custom override for themeID and applies DefaultConfig overlaid with themeDefault.
func (s *Service) ResetThemeOverride(themeID string, themeDefault ThemePreset) (Config, error) {
	if err := themeDefault.Validate(); err != nil {
		return Config{}, err
	}
	cur, err := s.LoadConfig()
	if err != nil {
		return Config{}, err
	}
	themes := maps.Clone(cur.Themes)
	delete(themes, themeID)

	base := DefaultConfig()
	if themeDefault.Engine == "" && cur.Engine != "" {
		base.Engine = cur.Engine
	}
	next := base.WithPreset(themeDefault)
	next.Themes = themes
	if err := s.SaveConfig(next); err != nil {
		return Config{}, err
	}
	return next, nil
}

// RemoveThemeOverride deletes any saved per-theme override for themeID from anim.json without disturbing active settings.
func (s *Service) RemoveThemeOverride(themeID string) error {
	if themeID == "" || s.ConfigPath() == "" {
		return nil
	}
	cur, err := s.LoadConfig()
	if err != nil || len(cur.Themes) == 0 {
		return err
	}
	if _, ok := cur.Themes[themeID]; !ok {
		return nil
	}
	cur.Themes = maps.Clone(cur.Themes)
	delete(cur.Themes, themeID)
	return s.SaveConfig(cur)
}
