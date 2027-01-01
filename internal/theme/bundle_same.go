package theme

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/configs"
)

// isInstalledTheme reports whether the theme in effect under id is the one a
// bundle carries, so that importing the bundle has nothing of the user's to
// replace. The default wallpaper does not count: an import sets it itself when
// the bundle names none of its own files. Nor does a field the bundle is too
// old to have.
func (s *Service) isInstalledTheme(id string, bundled RawTheme) bool {
	all, err := s.loadAllRaw()
	if err != nil {
		return false
	}
	installed, ok := all.themes[id]
	return ok && themeContent(id, withoutNews(installed, bundled)) == themeContent(id, bundled)
}

// withoutNews is t without the fields themes got later, where other lacks them.
func withoutNews(t, other RawTheme) RawTheme {
	if other.Oddities == nil {
		t.Oddities = nil
	}
	if other.Reading == nil {
		t.Reading = nil
	}
	if launcherOf(other) == "" {
		t = withLauncher(t, "")
	}
	return t
}

func launcherOf(t RawTheme) string {
	if t.UI == nil {
		return ""
	}
	return t.UI.Launcher
}

// withLauncher is t with that launcher; the UI block it shares with others stays as it is.
func withLauncher(t RawTheme, launcher string) RawTheme {
	if launcherOf(t) == launcher {
		return t
	}
	ui := UIConfig{}
	if t.UI != nil {
		ui = *t.UI
	}
	ui.Launcher = launcher
	t.UI = &ui
	if ui == (UIConfig{}) {
		t.UI = nil
	}
	return t
}

// isThemeUpdate reports whether the bundle has a newer version of an installed
// theme that nobody edited.
func (s *Service) isThemeUpdate(id string, bundled RawTheme) bool {
	if s.isInstalledTheme(id, bundled) {
		return false
	}
	all, err := s.loadAllRaw()
	if err != nil {
		return false
	}
	installed, ok := all.themes[id]
	// Either may have been made before the theme had one of these fields.
	return ok && themeContent(id, withoutNews(installed, bundled)) == themeContent(id, withoutNews(bundled, installed)) || s.isBaseThemeUpdate(id, bundled)
}

// isBaseThemeUpdate reports whether the installed theme is an unedited base theme
// of an earlier release and the bundle carries the present one. Any other
// difference may be the user's work.
func (s *Service) isBaseThemeUpdate(id string, bundled RawTheme) bool {
	now, err := readRawTheme(configs.Moved, movedThemes+id+".json", id+".json")
	if err != nil || themeContent(id, withoutNews(now, bundled)) != themeContent(id, bundled) {
		return false
	}
	former, err := readRawTheme(configs.Moved, formerThemes+id+".json", id+".json")
	if err != nil {
		return false
	}
	all, err := s.loadAllRaw()
	// To the letter: a field the former one lacks is the user's.
	return err == nil && themeContent(id, all.themes[id]) == themeContent(id, former)
}

// updateTheme replaces the definition and keeps what the user chose for the
// theme, which an overwrite would clear.
func (s *Service) updateTheme(ctx context.Context, stageRoot string, rep ImportReport, raw RawTheme, assets stagedBundleAssets) (ImportReport, error) {
	rep.Updated = true
	rep, err := s.addToInstalledTheme(ctx, stageRoot, rep, assets)
	if err != nil || rep.DryRun {
		return rep, err
	}
	all, err := s.loadAllRaw()
	if err != nil {
		return rep, err
	}
	raw.ID = rep.ThemeID
	installed := all.themes[rep.ThemeID]
	raw.DefaultWallpaper = installed.DefaultWallpaper
	// What the bundle is too old to have stays.
	if raw.Oddities == nil {
		raw.Oddities = installed.Oddities
	}
	if raw.Reading == nil {
		raw.Reading = installed.Reading
	}
	if launcherOf(raw) == "" {
		raw = withLauncher(raw, launcherOf(installed))
	}
	body, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return rep, err
	}
	return rep, writeFileAtomic(filepath.Join(s.deps.UserThemesDir, rep.ThemeID+".json"), append(body, '\n'))
}

func themeContent(id string, t RawTheme) string {
	t.ID = id
	t.DefaultWallpaper = ""
	raw, err := json.Marshal(t)
	if err != nil {
		return ""
	}
	return string(raw)
}

// addToInstalledTheme brings the files of a bundle whose theme is there already.
// The theme file and what the user chose for the theme stay as they are, and a
// built-in theme gets no copy that would hide it.
func (s *Service) addToInstalledTheme(ctx context.Context, stageRoot string, rep ImportReport, assets stagedBundleAssets) (ImportReport, error) {
	rep.Kept = true
	wallpaperDir := filepath.Join(s.deps.DataDir, "wallpapers", rep.ThemeID)
	if conflicts := packConflicts(stageRoot, wallpaperDir, assets.wallpapers); len(conflicts) > 0 {
		return ImportReport{}, fmt.Errorf("%w: theme %q: %s already holds a different %s (use --force to replace)",
			ErrAlreadyExists, rep.ThemeID, wallpaperDir, strings.Join(conflicts, ", "))
	}
	if rep.DryRun {
		return rep, nil
	}
	bare := s.lacksWallpaper(rep.ThemeID)
	before := s.loadBundleManifest(rep.ThemeID)
	if err := s.installAllAssetsAndManifest(ctx, stageRoot, rep.ThemeID, assets); err != nil {
		return rep, err
	}
	// The manifest now lists this bundle's files only. Those of an earlier import
	// are still installed and must still go with the theme.
	after := s.loadBundleManifest(rep.ThemeID)
	after.ThemeID = rep.ThemeID
	after.Logos = union(before.Logos, after.Logos)
	after.Fonts = union(before.Fonts, after.Fonts)
	after.Cursors = union(before.Cursors, after.Cursors)
	if err := s.saveBundleManifest(after); err != nil || !bare {
		return rep, err
	}
	return rep, s.showImportedWallpaper(ctx, rep.ThemeID)
}

func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}
