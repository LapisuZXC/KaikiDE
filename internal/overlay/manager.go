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
	return m.configLocked()
}

// configLocked reads overlay.json on every call. The file is a setting the
// user edits by hand, so a copy read earlier may be stale, and writing from it
// would undo the edit. The in-memory copy stands in only while there is no
// file: it then holds the theme's clock defaults (ApplyThemeClockDefaults),
// or the whole config when the Manager has no path at all.
func (m *Manager) configLocked() (Config, error) {
	if m.cfgLoaded && !m.fileExists() {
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
	m.cachedCfg = cfg
	m.cfgLoaded = true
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

// themedClock returns the default clock with preset's look, shown or hidden as
// cur is. Enabled is dropped from the preset because overrides saved before
// the on/off switch became global still carry it; honoring it would bring a
// hidden clock back on every theme switch.
func themedClock(cur ClockConfig, preset ClockPreset) ClockConfig {
	preset.Enabled = nil
	base := DefaultConfig().Clock
	base.Enabled = cur.Enabled
	return base.WithPreset(preset)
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

// ApplyThemeClockDefaults updates in-memory clock defaults from the active theme when overlay.json has not been persisted by the user.
func (m *Manager) ApplyThemeClockDefaults(style ClockStyle, pos ClockPosition, size ClockSize) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fileExists() {
		return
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
	return m.saveLocked(cfg)
}
