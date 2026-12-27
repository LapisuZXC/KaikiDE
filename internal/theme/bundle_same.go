package theme

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// isInstalledTheme reports whether the theme in effect under id is the one a
// bundle carries, so that importing the bundle has nothing of the user's to
// replace. The default wallpaper does not count: an import sets it itself when
// the bundle names none of its own files.
func (s *Service) isInstalledTheme(id string, bundled RawTheme) bool {
	all, err := s.loadAllRaw()
	if err != nil {
		return false
	}
	installed, ok := all.themes[id]
	return ok && themeContent(id, installed) == themeContent(id, bundled)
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
	bare := s.LoadState().Theme == rep.ThemeID && !s.hasWallpaper(rep.ThemeID)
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
	return rep, s.showFirstWallpaper(ctx, rep.ThemeID)
}

func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}
