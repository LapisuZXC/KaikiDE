package overlay

import "github.com/LapisuZXC/KaikiDE/internal/origin"

// Sources names the layer each clock field in force comes from, keyed
// "clock.<field>". themeSrc names the theme file behind each field of the
// active theme's clock look.
//
// It reads what Config reads: overlay.json when there is one, otherwise the
// defaults with the theme's look, and the look saved for themeID over both.
func (m *Manager) Sources(themeID string, themeSrc origin.Sources) (origin.Sources, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg, err := m.configLocked()
	if err != nil {
		return nil, err
	}
	layers := origin.Layers{
		Effective: origin.Fields(cfg.Clock),
		Default:   origin.Fields(DefaultConfig().Clock),
		Theme:     origin.Fields(m.themeClock),
		ThemeID:   themeID,
		ThemeSrc:  themeSrc,
		File:      m.configPath(),
		NoFile:    !m.fileExists() && m.mem == nil,
	}
	if override, ok := cfg.Themes[themeID]; ok {
		layers.UserTheme = origin.Fields(override)
	}
	return layers.Sources().Prefixed("clock"), nil
}
