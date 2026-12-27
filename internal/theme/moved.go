package theme

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/configs"
)

// BaseThemesRepo is where the themes that left the binary live.
const BaseThemesRepo = "https://github.com/LapisuZXC/kaiki-theme-base"

const (
	movedThemes = "moved/themes/"
	movedLogos  = "moved/logos/"
	// builtinTheme is the theme every machine has.
	builtinTheme = "kage"
)

// movedInUse returns the themes that were built in once, are not installed, and
// that this machine still counts on: the active one, the default one and those a
// user's theme extends. Dropping them would change a desktop on an upgrade.
func (s *Service) movedInUse(all rawThemes) (map[string]RawTheme, error) {
	names, err := themeFileNames(configs.Moved, strings.TrimSuffix(movedThemes, "/"))
	if err != nil {
		return nil, err
	}
	used := []string{s.LoadState().Theme, s.LoadSettings().DefaultTheme}
	for _, t := range all.themes {
		used = append(used, t.Extends)
	}
	out := make(map[string]RawTheme)
	for _, name := range names {
		id := strings.TrimSuffix(name, ".json")
		if _, installed := all.themes[id]; installed || all.broken[id] != nil || !slices.Contains(used, id) {
			continue
		}
		if out[id], err = readRawTheme(configs.Moved, movedThemes+name, name); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// AdoptMoved writes the moved themes this machine uses among the user's themes,
// where they stay when they are no longer in use, and returns their ids.
func (s *Service) AdoptMoved() ([]string, error) {
	if s.deps.UserThemesDir == "" {
		return nil, nil
	}
	own, err := s.loadOwnRaw()
	if err != nil {
		return nil, err
	}
	moved, err := s.movedInUse(own)
	if err != nil {
		return nil, err
	}
	var ids []string
	for id, t := range moved {
		if err := s.adopt(id, t); err != nil {
			return ids, fmt.Errorf("keep theme %s: %w", id, err)
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

func (s *Service) adopt(id string, t RawTheme) error {
	if err := s.adoptLogo(id, t); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	// Last: once the file is there the theme counts as adopted.
	return writeFileAtomic(filepath.Join(s.deps.UserThemesDir, id+".json"), append(raw, '\n'))
}

// adoptLogo installs the theme's logo as an import would, so that it goes when
// the theme is deleted.
func (s *Service) adoptLogo(id string, t RawTheme) error {
	if s.deps.DataDir == "" || t.Fastfetch == nil || t.Fastfetch.Logo == "" {
		return nil
	}
	name := t.Fastfetch.Logo
	dst := filepath.Join(s.deps.DataDir, "logos", name)
	if pathExists(dst) {
		return nil
	}
	raw, err := fs.ReadFile(configs.Moved, movedLogos+name)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(dst, raw); err != nil {
		return err
	}
	m := s.loadBundleManifest(id)
	m.ThemeID = id
	m.Logos = union(m.Logos, []string{name})
	return s.saveBundleManifest(m)
}

// CoverMissingWallpaper shows the built-in theme's wallpaper when the active
// theme moved out and has none left: its own went with the package that shipped
// it, and the wallpaper daemon would come up black. The user's choice is not
// touched, so an import of the theme can bring the right one back.
func (s *Service) CoverMissingWallpaper(ctx context.Context) error {
	id, err := s.CurrentID()
	if err != nil || !isMovedTheme(id) || s.hasWallpaper(id) {
		return err
	}
	resolved, err := s.Load(id)
	if err != nil {
		return err
	}
	fallback, err := s.Load(builtinTheme)
	if err != nil {
		return err
	}
	path := s.firstWallpaper(fallback)
	if path == "" {
		return nil
	}
	s.syncWallpaperTargets(ctx, resolved, path)
	return s.applyLiveWallpaper(ctx, resolved, WallpaperResult{ThemeID: id, Path: path}, 1, true)
}

// showFirstWallpaper puts up a wallpaper that an import brought to an active
// theme that had none.
func (s *Service) showFirstWallpaper(ctx context.Context, id string) error {
	resolved, err := s.Load(id)
	if err != nil {
		return err
	}
	path := s.firstWallpaper(resolved)
	if path == "" {
		return nil
	}
	_, err = s.SetWallpaper(ctx, path, true)
	return err
}

// hasWallpaper reports whether the theme has a wallpaper to show: the chosen
// one or any of its own.
func (s *Service) hasWallpaper(id string) bool {
	if chosen := s.LoadState().Wallpapers[id]; chosen != "" && pathExists(chosen) {
		return true
	}
	own, err := s.listThemeWallpapers(id)
	return err == nil && len(own) > 0
}

func isMovedTheme(id string) bool {
	_, err := fs.Stat(configs.Moved, movedThemes+id+".json")
	return err == nil
}

// notInstalledError says where to get a theme that used to be built in.
func notInstalledError(id string) error {
	if isMovedTheme(id) {
		return fmt.Errorf("%w: %q comes with kaiki theme import %s", ErrNotFound, id, BaseThemesRepo)
	}
	return fmt.Errorf("%w: %q", ErrNotFound, id)
}
