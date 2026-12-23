package anim

import "github.com/LapisuZXC/KaikiDE/internal/origin"

// Sources names the layer each field of anim.json's effective config comes
// from. themeDefault is the active theme's preset, the one ApplyThemePreset
// merges at a theme switch, and themeSrc names the theme file behind each of
// its fields.
//
// It reads the same file and the same presets as ApplyThemePreset: a saved
// override for the theme first, then the theme, then the defaults.
func (s *Service) Sources(themeID string, themeDefault ThemePreset, themeSrc origin.Sources) (origin.Sources, error) {
	cfg, err := s.LoadConfig()
	if err != nil {
		return nil, err
	}
	layers := origin.Layers{
		Effective: origin.Fields(cfg.ToPreset()),
		Default:   origin.Fields(DefaultConfig().ToPreset()),
		Theme:     origin.Fields(themeDefault),
		ThemeID:   themeID,
		ThemeSrc:  themeSrc,
		File:      s.ConfigPath(),
		NoFile:    !fileExists(s.ConfigPath()),
	}
	if override, ok := cfg.Themes[themeID]; ok {
		layers.UserTheme = origin.Fields(override)
	}
	return layers.Sources(), nil
}
