package theme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/configs"
)

// BaseThemesRepo is where the themes that left the binary live.
const BaseThemesRepo = "https://github.com/LapisuZXC/kaiki-theme-base"

const (
	movedThemes  = "moved/themes/"
	formerThemes = "moved/former/"
	movedLogos   = "moved/logos/"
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
	var failed []error
	for id, t := range moved {
		if err := s.adopt(id, t); err != nil {
			failed = append(failed, fmt.Errorf("keep theme %s: %w", id, err))
			continue
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, errors.Join(failed...)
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

// CoverMissingWallpaper keeps the screen of an active theme that moved out from
// coming up black when the chosen wallpaper went with the package that shipped
// it. The same picture among the theme's own is recorded as the choice again.
// Any other one only stands in, and the theme's id is returned: the choice stays
// recorded, so that an import can bring the right picture back.
func (s *Service) CoverMissingWallpaper(ctx context.Context) (string, error) {
	id, err := s.CurrentID()
	if err != nil || !isMovedTheme(id) || !s.lacksWallpaper(id) {
		return "", err
	}
	resolved, err := s.Load(id)
	if err != nil {
		return "", err
	}
	chosen := s.LoadState().Wallpapers[id]
	path := s.wallpaperFor(resolved, chosen)
	found := path != "" && filepath.Base(path) == filepath.Base(chosen)
	if path == "" {
		path = s.builtinWallpaper()
	}
	if path == "" {
		return id, nil
	}
	s.syncWallpaperTargets(ctx, resolved, path)
	err = s.applyLiveWallpaper(ctx, resolved, WallpaperResult{ThemeID: id, Path: path}, 1, true)
	if !found {
		return id, err
	}
	if err != nil {
		return "", err
	}
	// Only now: a recorded choice would end the caller's retries.
	_, err = s.persistAppliedState(id, path)
	return "", err
}

func (s *Service) builtinWallpaper() string {
	t, err := s.Load(builtinTheme)
	if err != nil {
		return ""
	}
	return s.firstWallpaper(t)
}

// showImportedWallpaper puts up a wallpaper after an import into an active theme
// that lacked one.
func (s *Service) showImportedWallpaper(ctx context.Context, id string) error {
	resolved, err := s.Load(id)
	if err != nil {
		return err
	}
	path := s.wallpaperFor(resolved, s.LoadState().Wallpapers[id])
	if path == "" {
		return nil
	}
	_, err = s.SetWallpaper(ctx, path, true)
	return err
}

// lacksWallpaper reports whether id is the active theme and has nothing to show
// as chosen: the chosen file is gone, or none was chosen and the theme has none.
func (s *Service) lacksWallpaper(id string) bool {
	if cur, err := s.CurrentID(); err != nil || cur != id {
		return false
	}
	if chosen := s.LoadState().Wallpapers[id]; chosen != "" {
		return !pathExists(chosen)
	}
	own, err := s.listThemeWallpapers(id)
	return err != nil || len(own) == 0
}

// UntoldMoved returns those of ids the user was not told about yet.
func (s *Service) UntoldMoved(ids []string) []string {
	told := s.LoadState().MovedTold
	return slices.DeleteFunc(union(ids, nil), func(id string) bool { return slices.Contains(told, id) })
}

// MarkMovedTold records that the user was told where the files of ids are.
func (s *Service) MarkMovedTold(ids []string) error {
	_, err := s.updateState(func(st *State) { st.MovedTold = union(st.MovedTold, ids) })
	return err
}

// movedStillNeeded refuses to delete a moved theme that this machine names: it
// would load from the core again, and the next kaikid would write it back.
func (s *Service) movedStillNeeded(id string) error {
	if !isMovedTheme(id) {
		return nil
	}
	if s.LoadSettings().DefaultTheme == id {
		return fmt.Errorf("%w: %q is the default_theme in %s; change that first", ErrInvalidTheme, id, s.deps.SettingsFile)
	}
	own, err := s.loadOwnRaw()
	if err != nil {
		return err
	}
	for _, child := range slices.Sorted(maps.Keys(own.themes)) {
		if child != id && own.themes[child].Extends == id {
			return fmt.Errorf("%w: theme %q extends %q; delete that one first", ErrInvalidTheme, child, id)
		}
	}
	return nil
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
