package overlay

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

// Deps configures filesystem paths for Manager.
type Deps struct {
	HomeDir string
	// ConfigDir is $XDG_CONFIG_HOME (~/.config); overlay.json is a setting, so it lives under kaiki/ there.
	ConfigDir string
}

// Manager owns persistent configuration and theme defaults for the desktop-clock overlay.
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

// lockFile keeps this process's other callers and the other writers of
// overlay.json out of a read-change-write.
func (m *Manager) lockFile() (func(), error) {
	m.mu.Lock()
	unlock, err := dirlock.Lock(m.configPath())
	if err != nil {
		m.mu.Unlock()
		return nil, err
	}
	return func() {
		unlock()
		m.mu.Unlock()
	}, nil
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
func (m *Manager) Update(themeID string, p Patch) (Config, error) {
	return m.EditTheme(Edit{ThemeID: themeID, Patch: p})
}

// Edit is one change to overlay.json.
type Edit struct {
	// ThemeID is the theme the clock's look is saved for.
	ThemeID string
	// ThemeDefault is the clock look that theme sets itself: what a reset returns to.
	ThemeDefault ClockPreset
	// Inactive marks a theme other than the one in use. Only its saved look
	// changes; the clock on screen stays.
	Inactive bool
	// Patch names the fields to change.
	Patch Patch
	// Reset names the fields to return to the theme's own value, or to the
	// default for the on/off switch: "clock.style". It wins over Patch.
	Reset []string
}

// EditTheme makes the change on the file on disk and persists the result.
//
// The clock's look (style, position, size) is saved per theme, so an edit that
// changes it also records the new look under Themes. One that leaves the look
// as it is records nothing: the clock's on/off switch is global, and pinning
// the theme's clock because it changed would stop the theme from following its
// own defaults. Comparing with the current look, instead of asking which
// fields the patch names, keeps this true for a client that still sends the
// whole config.
//
// An edit that changes nothing writes nothing, so it neither creates the file
// nor reformats one the user wrote.
func (m *Manager) EditTheme(e Edit) (Config, error) {
	if err := errors.Join(e.Patch.Validate(), e.ThemeDefault.Validate()); err != nil {
		return Config{}, err
	}
	own := themedClock(DefaultConfig().Clock, e.ThemeDefault)
	back, err := own.only(e.Reset)
	if err != nil {
		return Config{}, err
	}
	unlock, err := m.lockFile()
	if err != nil {
		return Config{}, err
	}
	defer unlock()
	file, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	cur := file.Clock
	if e.Inactive {
		cur = themedClock(file.Clock, file.lookOf(e.ThemeID, e.ThemeDefault))
	}
	clock := cur.WithPreset(e.Patch.Clock).WithPreset(back)
	if clock == cur {
		return file, nil
	}
	next := file
	next.Clock.Enabled = clock.Enabled
	if !e.Inactive {
		next.Clock = clock
	}
	if clock.ToPreset() != cur.ToPreset() {
		next.Themes = e.saveLook(file.Themes, clock.ToPreset(), own.ToPreset())
	}
	return m.saveLocked(next)
}

// saveLook is the per-theme map with the edited theme's look in it.
func (e Edit) saveLook(themes map[string]ClockPreset, look, own ClockPreset) map[string]ClockPreset {
	next := maps.Clone(themes)
	if e.ThemeID == "" {
		return next
	}
	if len(e.Reset) > 0 && look == own {
		// Nothing of the user's is left: the theme is followed again.
		delete(next, e.ThemeID)
		return next
	}
	if next == nil {
		next = make(map[string]ClockPreset)
	}
	next[e.ThemeID] = look
	return next
}

// lookOf is the clock look a switch to the theme would use: the saved one, otherwise the theme's.
func (c Config) lookOf(themeID string, themeDefault ClockPreset) ClockPreset {
	if saved, ok := c.Themes[themeID]; ok {
		return saved
	}
	return themeDefault
}

// only keeps the named fields of the clock.
func (c ClockConfig) only(fields []string) (ClockPreset, error) {
	var out ClockPreset
	for _, f := range fields {
		switch f {
		case "clock.enabled":
			out.Enabled = &c.Enabled
		case "clock.style":
			out.Style = c.Style
		case "clock.position":
			out.Position = c.Position
		case "clock.size":
			out.Size = c.Size
		default:
			return ClockPreset{}, fmt.Errorf("%w: unknown field %q (one of clock.enabled, clock.style, clock.position, clock.size)", ErrInvalidConfig, f)
		}
	}
	return out, nil
}

// ApplyThemePreset applies any saved override for themeID (or themeDefault) onto active clock settings and persists overlay.json.
func (m *Manager) ApplyThemePreset(themeID string, themeDefault ClockPreset) (Config, error) {
	if err := themeDefault.Validate(); err != nil {
		return Config{}, err
	}
	unlock, err := m.lockFile()
	if err != nil {
		return Config{}, err
	}
	defer unlock()
	// Recorded before the read: if overlay.json is deleted later, the clock
	// falls back to this theme's look, not to the theme kaikid started with.
	m.setThemeClockLocked(themeDefault)
	cur, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	next := cur
	next.Clock = themedClock(cur.Clock, cur.lookOf(themeID, themeDefault))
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
	unlock, err := m.lockFile()
	if err != nil {
		return Config{}, err
	}
	defer unlock()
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
	unlock, err := m.lockFile()
	if err != nil {
		return err
	}
	defer unlock()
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

// Toggle flips the visibility of an overlay and persists the updated state.
// "clock" is the only target: the watermark that was the other one is gone.
func (m *Manager) Toggle(target string) (Config, error) {
	if target != "clock" {
		return Config{}, fmt.Errorf("%w: %q (want clock)", ErrInvalidTarget, target)
	}
	unlock, err := m.lockFile()
	if err != nil {
		return Config{}, err
	}
	defer unlock()
	cfg, err := m.configLocked()
	if err != nil {
		return Config{}, err
	}
	cfg.Clock.Enabled = !cfg.Clock.Enabled
	return m.saveLocked(cfg)
}
