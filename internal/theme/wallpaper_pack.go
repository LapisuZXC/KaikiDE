package theme

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// packFile marks a wallpaper pack: a bundle that adds wallpapers to an existing
// theme rather than defining one. It exists so art whose terms keep it out of
// this repository can live in a separate repository (as HyDE keeps its theme
// galleries) and still extend the built-in themes without copying them: a full
// copy would shadow the built-in theme and never receive its fixes.
const packFile = "pack.json"

// wallpaperPack is pack.json.
type wallpaperPack struct {
	// Theme is the id of the theme the wallpapers are for.
	Theme string `json:"theme"`
	// Default, when set, names one of the pack's wallpapers to select for Theme.
	Default string `json:"default,omitempty"`
}

func isPackRoot(root string) bool {
	return pathExists(filepath.Join(root, packFile))
}

// importWallpaperPack installs the wallpapers of a staged pack into the theme's
// wallpaper directory and selects the pack's default for that theme.
func (s *Service) importWallpaperPack(ctx context.Context, stageRoot, cleanSrc string, opts ImportOptions) (ImportReport, error) {
	pack, wallpapers, err := s.validateWallpaperPack(stageRoot)
	if err != nil {
		return ImportReport{}, err
	}
	dstDir := filepath.Join(s.deps.DataDir, "wallpapers", pack.Theme)
	conflicts := packConflicts(stageRoot, dstDir, wallpapers)
	if len(conflicts) > 0 && !opts.Force {
		return ImportReport{}, fmt.Errorf("%w: wallpaper pack for %q: %s already holds a different %s (use --force to replace)",
			ErrAlreadyExists, pack.Theme, dstDir, strings.Join(conflicts, ", "))
	}
	rep := ImportReport{
		ThemeID:    pack.Theme,
		Source:     cleanSrc,
		DryRun:     opts.DryRun,
		Pack:       true,
		Wallpapers: len(wallpapers),
	}
	if pack.Default != "" {
		rep.DefaultWallpaper = filepath.Join(dstDir, pack.Default)
	}
	if opts.DryRun {
		return rep, nil
	}
	if err := s.installFlatAssets(stageRoot, dstDir, "wallpapers", wallpapers, true); err != nil {
		return rep, err
	}
	if rep.DefaultWallpaper == "" {
		return rep, nil
	}
	return rep, s.selectPackDefault(ctx, pack.Theme, rep.DefaultWallpaper)
}

func (s *Service) validateWallpaperPack(stageRoot string) (wallpaperPack, []string, error) {
	if s.deps.DataDir == "" {
		return wallpaperPack{}, nil, fmt.Errorf("%w: data dir is not configured", ErrInvalidBundle)
	}
	pack, err := readWallpaperPack(stageRoot)
	if err != nil {
		return wallpaperPack{}, nil, err
	}
	ids, err := s.DiscoverIDs()
	if err != nil {
		return wallpaperPack{}, nil, err
	}
	if !slices.Contains(ids, pack.Theme) {
		return wallpaperPack{}, nil, fmt.Errorf("%w: wallpaper pack is for theme %q, which is not installed", ErrNotFound, pack.Theme)
	}
	wallpapers, err := scanTypedBundleDir(stageRoot, "wallpapers", isWallpaperExt, nil)
	if err != nil {
		return wallpaperPack{}, nil, err
	}
	if len(wallpapers) == 0 {
		return wallpaperPack{}, nil, fmt.Errorf("%w: wallpaper pack for %q has no wallpapers/", ErrInvalidBundle, pack.Theme)
	}
	if pack.Default != "" && !slices.Contains(wallpapers, pack.Default) {
		return wallpaperPack{}, nil, fmt.Errorf("%w: default %q is not in the pack's wallpapers/", ErrInvalidBundle, pack.Default)
	}
	return pack, wallpapers, nil
}

func readWallpaperPack(stageRoot string) (wallpaperPack, error) {
	data, err := os.ReadFile(filepath.Clean(filepath.Join(stageRoot, packFile)))
	if err != nil {
		return wallpaperPack{}, fmt.Errorf("%w: read %s: %w", ErrInvalidBundle, packFile, err)
	}
	if err := rejectConfigPack(data); err != nil {
		return wallpaperPack{}, err
	}
	var pack wallpaperPack
	if err := json.Unmarshal(data, &pack); err != nil {
		return wallpaperPack{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidBundle, packFile, err)
	}
	pack.Theme = strings.TrimSpace(pack.Theme)
	if pack.Theme == "" {
		return wallpaperPack{}, fmt.Errorf("%w: %s names no theme", ErrInvalidBundle, packFile)
	}
	return pack, nil
}

// rejectConfigPack refuses the pack.json of a config pack. Both kinds of pack
// use that file name; a config pack's has "version" (and "modules"), a
// wallpaper pack's has "theme" and neither of those, so a directory meant for
// kaiki pack apply never installs as a wallpaper pack by accident.
func rejectConfigPack(data []byte) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return fmt.Errorf("%w: parse %s: %w", ErrInvalidBundle, packFile, err)
	}
	for _, key := range []string{"version", "modules"} {
		if _, ok := keys[key]; ok {
			return fmt.Errorf("%w: %s has %q, so it is a config pack: apply it with kaiki pack apply (a wallpaper pack has only \"theme\" and \"default\")", ErrInvalidBundle, packFile, key)
		}
	}
	return nil
}

// packConflicts lists the wallpapers whose name is taken in dstDir by a file with
// other content: that file is the user's, so it is replaced only with --force.
// The same file again (re-importing a pack) is not a conflict.
func packConflicts(stageRoot, dstDir string, names []string) []string {
	var out []string
	for _, name := range names {
		have, err := os.ReadFile(filepath.Clean(filepath.Join(dstDir, name)))
		if err != nil {
			continue
		}
		want, err := os.ReadFile(filepath.Clean(filepath.Join(stageRoot, "wallpapers", name)))
		if err != nil || !bytes.Equal(have, want) {
			out = append(out, name)
		}
	}
	return out
}

// selectPackDefault makes path the theme's wallpaper. When the theme is the one
// the user has active, it is applied live, as picking it in the panel would.
func (s *Service) selectPackDefault(ctx context.Context, themeID, path string) error {
	st := s.LoadState()
	if st.Theme == themeID {
		_, err := s.SetWallpaper(ctx, path, true)
		return err
	}
	if st.Wallpapers == nil {
		st.Wallpapers = make(map[string]string)
	}
	st.Wallpapers[themeID] = path
	return s.SaveState(st)
}
