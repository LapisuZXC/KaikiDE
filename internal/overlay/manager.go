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
type Manager struct {
	deps Deps

	mu        sync.Mutex
	cfgLoaded bool
	cachedCfg Config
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
	if p := m.configPath(); p != "" {
		if _, err := os.Stat(filepath.Clean(p)); err != nil && errors.Is(err, os.ErrNotExist) && m.cfgLoaded {
			return m.cachedCfg, nil
		}
	} else if m.cfgLoaded {
		return m.cachedCfg, nil
	}
	cfg, err := loadConfigFile(m.configPath())
	if err != nil {
		return Config{}, err
	}
	m.cachedCfg = cfg
	m.cfgLoaded = true
	return cfg, nil
}

func (m *Manager) configLocked() (Config, error) {
	if m.cfgLoaded {
		return m.cachedCfg, nil
	}
	cfg, err := loadConfigFile(m.configPath())
	if err != nil {
		return Config{}, err
	}
	m.cachedCfg = cfg
	m.cfgLoaded = true
	return cfg, nil
}

// SetConfig validates and atomically persists a new overlay configuration.
func (m *Manager) SetConfig(cfg Config) (Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := saveConfigFile(m.configPath(), cfg); err != nil {
		return Config{}, err
	}
	m.cachedCfg = cfg
	m.cfgLoaded = true
	return cfg, nil
}

// SetConfigForTheme validates and persists cfg while recording clock settings under Themes[themeID].
func (m *Manager) SetConfigForTheme(themeID string, cfg Config) (Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	if cfg.Themes == nil && cur.Themes != nil {
		cfg.Themes = maps.Clone(cur.Themes)
	}
	if themeID != "" {
		if cfg.Themes == nil {
			cfg.Themes = make(map[string]ClockPreset)
		} else {
			cfg.Themes = maps.Clone(cfg.Themes)
		}
		cfg.Themes[themeID] = cfg.Clock.ToPreset()
	}
	if err := saveConfigFile(m.configPath(), cfg); err != nil {
		return Config{}, err
	}
	m.cachedCfg = cfg
	m.cfgLoaded = true
	return cfg, nil
}

// ApplyThemePreset applies any saved override for themeID (or themeDefault) onto active clock settings and persists overlay.json.
func (m *Manager) ApplyThemePreset(themeID string, themeDefault ClockPreset) (Config, error) {
	if err := themeDefault.Validate(); err != nil {
		return Config{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	preset := themeDefault
	if override, ok := cur.Themes[themeID]; ok {
		preset = override
	}
	base := DefaultConfig().Clock
	base.Enabled = cur.Clock.Enabled
	next := cur
	next.Clock = base.WithPreset(preset)
	if cur.Themes != nil {
		next.Themes = maps.Clone(cur.Themes)
	}
	if err := saveConfigFile(m.configPath(), next); err != nil {
		return Config{}, err
	}
	m.cachedCfg = next
	m.cfgLoaded = true
	return next, nil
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
	themes := maps.Clone(cur.Themes)
	delete(themes, themeID)
	base := DefaultConfig().Clock
	base.Enabled = cur.Clock.Enabled
	next := cur
	next.Clock = base.WithPreset(themeDefault)
	next.Themes = themes
	if err := saveConfigFile(m.configPath(), next); err != nil {
		return Config{}, err
	}
	m.cachedCfg = next
	m.cfgLoaded = true
	return next, nil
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
	if err := saveConfigFile(m.configPath(), next); err != nil {
		return err
	}
	m.cachedCfg = next
	m.cfgLoaded = true
	return nil
}

// ApplyThemeClockDefaults updates in-memory clock defaults from the active theme when overlay.json has not been persisted by the user.
func (m *Manager) ApplyThemeClockDefaults(style ClockStyle, pos ClockPosition, size ClockSize) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.configPath(); p != "" {
		if _, err := os.Stat(filepath.Clean(p)); err == nil {
			return
		}
	}
	cfg, err := m.configLocked()
	if err != nil {
		return
	}
	if isValidStyle(style) {
		cfg.Clock.Style = style
	}
	if isValidPosition(pos) {
		cfg.Clock.Position = pos
	}
	if isValidSize(size) {
		cfg.Clock.Size = size
	}
	m.cachedCfg = cfg
	m.cfgLoaded = true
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
	if err := saveConfigFile(m.configPath(), cfg); err != nil {
		return Config{}, err
	}
	m.cachedCfg = cfg
	m.cfgLoaded = true
	return cfg, nil
}
