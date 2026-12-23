package overlay

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sync"
)

// Deps configures filesystem paths for Manager.
type Deps struct {
	HomeDir string
	// ConfigDir is $XDG_CONFIG_HOME (~/.config); overlay.json is a setting, so it lives under kaiki/ there.
	ConfigDir string
}

// Manager owns persistent configuration and theme defaults for desktop-clock and activate-linux overlays.
//
// It keeps no copy of overlay.json: the file is a setting the user edits and
// may delete, so every read and every write starts from the disk.
type Manager struct {
	deps Deps

	mu sync.Mutex
	// themeClock is the active theme's clock look. It is what the clock uses
	// while there is no overlay.json, and it is never the file's content.
	themeClock ClockPreset
	// mem stands in for the file when the Manager has no path (tests).
	mem *Config
}

// NewManager creates an overlay Manager with safe path defaults.
func NewManager(deps Deps) *Manager {
	if deps.ConfigDir == "" && deps.HomeDir != "" {
		deps.ConfigDir = filepath.Join(deps.HomeDir, ".config")
	}
	return &Manager{deps: deps}
}

func (m *Manager) configPath() string {
	if m.deps.ConfigDir == "" {
		return ""
	}
	return filepath.Join(m.deps.ConfigDir, "kaiki", "overlay.json")
}

// Config loads the current overlay config from disk (or returns theme-derived in-memory defaults if no file exists yet).
func (m *Manager) Config() (Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.configLocked()
}

// configLocked reads overlay.json on every call, so a hand edit is never
// undone by a write that started from an earlier read. Without a file the
// config is the built-in defaults with the active theme's clock look; a file
// that was deleted is therefore forgotten at once, overrides included.
func (m *Manager) configLocked() (Config, error) {
	if m.fileExists() {
		return loadConfigFile(m.configPath())
	}
	if m.configPath() == "" && m.mem != nil {
		return *m.mem, nil
	}
	cfg := DefaultConfig()
	cfg.Clock = cfg.Clock.WithPreset(m.themeClock)
	return cfg, nil
}

func (m *Manager) fileExists() bool {
	p := m.configPath()
	if p == "" {
		return false
	}
	_, err := os.Stat(filepath.Clean(p))
	return !errors.Is(err, os.ErrNotExist)
}

func (m *Manager) saveLocked(cfg Config) (Config, error) {
	if err := saveConfigFile(m.configPath(), cfg); err != nil {
		return Config{}, err
	}
	if m.configPath() == "" {
		m.mem = &cfg
	}
	return cfg, nil
}

// Update merges p into the config on disk and persists the result.
//
// The clock's look (style, position, size) is saved per theme, so a patch that
// changes it also records the new look under Themes[themeID]. A patch that
// leaves the look as it is records nothing: the watermark and the clock's
// on/off switch are global, and pinning the theme's clock because one of them
// changed would stop the theme from following its own defaults. Comparing with
// the current look, instead of asking which fields the patch names, keeps this
// true for a client that still sends the whole config.
//
// A patch that changes nothing writes nothing, so it neither creates the file
// nor reformats one the user wrote.
func (m *Manager) Update(themeID string, p Patch) (Config, error) {
	if err := p.Validate(); err != nil {
		return Config{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	next := cur
	next.Clock = cur.Clock.WithPreset(p.Clock)
	next.ActivateLinux = cur.ActivateLinux.withPatch(p.ActivateLinux)
	if next.Clock == cur.Clock && next.ActivateLinux == cur.ActivateLinux {
		return cur, nil
	}
	next.Themes = maps.Clone(cur.Themes)
	if themeID != "" && next.Clock.ToPreset() != cur.Clock.ToPreset() {
		if next.Themes == nil {
			next.Themes = make(map[string]ClockPreset)
		}
		next.Themes[themeID] = next.Clock.ToPreset()
	}
	return m.saveLocked(next)
}

// ApplyThemePreset applies any saved override for themeID (or themeDefault) onto active clock settings and persists overlay.json.
func (m *Manager) ApplyThemePreset(themeID string, themeDefault ClockPreset) (Config, error) {
	if err := themeDefault.Validate(); err != nil {
		return Config{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// Recorded before the read: if overlay.json is deleted later, the clock
	// falls back to this theme's look, not to the theme kaikid started with.
	m.setThemeClockLocked(themeDefault)
	cur, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	preset := themeDefault
	if override, ok := cur.Themes[themeID]; ok {
		preset = override
	}
	next := cur
	next.Clock = themedClock(cur.Clock, preset)
	next.Themes = maps.Clone(cur.Themes)
	return m.saveLocked(next)
}

// themedClock returns the default clock with preset's look, shown or hidden as cur is.
func themedClock(cur ClockConfig, preset ClockPreset) ClockConfig {
	preset.Enabled = nil
	base := DefaultConfig().Clock
	base.Enabled = cur.Enabled
	return base.WithPreset(preset)
}

func (m *Manager) setThemeClockLocked(look ClockPreset) {
	look.Enabled = nil
	m.themeClock = look
}

// ResetThemeOverride removes any custom clock override for themeID and applies themeDefault.
func (m *Manager) ResetThemeOverride(themeID string, themeDefault ClockPreset) (Config, error) {
	if err := themeDefault.Validate(); err != nil {
		return Config{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	next := cur
	next.Clock = themedClock(cur.Clock, themeDefault)
	next.Themes = maps.Clone(cur.Themes)
	delete(next.Themes, themeID)
	return m.saveLocked(next)
}

// RemoveThemeOverride deletes any saved per-theme clock override for themeID from overlay.json.
func (m *Manager) RemoveThemeOverride(themeID string) error {
	if themeID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, err := m.configLocked()
	if err != nil || len(cur.Themes) == 0 {
		return err
	}
	if _, ok := cur.Themes[themeID]; !ok {
		return nil
	}
	next := cur
	next.Themes = maps.Clone(cur.Themes)
	delete(next.Themes, themeID)
	_, err = m.saveLocked(next)
	return err
}

// ApplyThemeClockDefaults records the active theme's clock look, used while the user has no overlay.json. Fields that are not valid are skipped.
func (m *Manager) ApplyThemeClockDefaults(style ClockStyle, pos ClockPosition, size ClockSize) {
	var look ClockPreset
	if isValidStyle(style) {
		look.Style = style
	}
	if isValidPosition(pos) {
		look.Position = pos
	}
	if isValidSize(size) {
		look.Size = size
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setThemeClockLocked(look)
	if m.mem != nil {
		m.mem.Clock = m.mem.Clock.WithPreset(look)
	}
}

// Toggle flips overlay visibility ("clock" or "activate") and persists the updated state.
func (m *Manager) Toggle(target string) (Config, error) {
	if target != "clock" && target != "activate" && target != "activate-linux" {
		return Config{}, fmt.Errorf("%w: %q (want clock or activate)", ErrInvalidTarget, target)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	if target == "clock" {
		cfg.Clock.Enabled = !cfg.Clock.Enabled
	} else {
		cfg.ActivateLinux.Enabled = !cfg.ActivateLinux.Enabled
	}
	return m.saveLocked(cfg)
}
