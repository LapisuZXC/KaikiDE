package theme

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// WallpaperResult reports the newly selected wallpaper after cycling.
type WallpaperResult struct {
	ThemeID string `json:"theme_id"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Index   int    `json:"index"`
	Total   int    `json:"total"`
}

// CycleWallpaper selects the next or previous wallpaper for the active theme, persists state, and updates awww.
func (s *Service) CycleWallpaper(ctx context.Context, direction string, noNotify bool) (WallpaperResult, error) {
	step, err := parseWallpaperDirection(direction)
	if err != nil {
		return WallpaperResult{}, err
	}
	id, err := s.CurrentID()
	if err != nil {
		return WallpaperResult{}, err
	}
	resolved, err := s.Load(id)
	if err != nil {
		return WallpaperResult{}, err
	}
	wps, err := listThemeWallpapers(s.deps.DataDir, s.deps.SystemDataDir, id)
	if err != nil {
		return WallpaperResult{}, err
	}

	st := s.LoadState()
	nextIdx := pickNextWallpaperIndex(wps, st.Wallpapers[id], step)
	chosen := wps[nextIdx]
	if err := s.persistAppliedState(st, id, chosen); err != nil {
		return WallpaperResult{}, err
	}
	s.syncWallpaperTargets(ctx, resolved, chosen)

	res := WallpaperResult{
		ThemeID: id,
		Path:    chosen,
		Name:    filepath.Base(chosen),
		Index:   nextIdx,
		Total:   len(wps),
	}
	if err := s.applyLiveWallpaper(ctx, resolved, res, step, noNotify); err != nil {
		return res, err
	}
	return res, nil
}

// SetWallpaper validates and applies an explicit wallpaper file for the active theme, persisting state.
func (s *Service) SetWallpaper(ctx context.Context, path string, noNotify bool) (WallpaperResult, error) {
	cleanPath, err := validateWallpaperFile(path)
	if err != nil {
		return WallpaperResult{}, err
	}
	id, err := s.CurrentID()
	if err != nil {
		return WallpaperResult{}, err
	}
	resolved, err := s.Load(id)
	if err != nil {
		return WallpaperResult{}, err
	}
	idx, total := resolveWallpaperPosition(s.deps.DataDir, s.deps.SystemDataDir, id, cleanPath)
	st := s.LoadState()
	if err := s.persistAppliedState(st, id, cleanPath); err != nil {
		return WallpaperResult{}, err
	}
	s.syncWallpaperTargets(ctx, resolved, cleanPath)
	res := WallpaperResult{
		ThemeID: id,
		Path:    cleanPath,
		Name:    filepath.Base(cleanPath),
		Index:   idx,
		Total:   total,
	}
	if err := s.applyLiveWallpaper(ctx, resolved, res, 1, noNotify); err != nil {
		return res, err
	}
	return res, nil
}

func validateWallpaperFile(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", fmt.Errorf("%w: wallpaper path is required", ErrInvalidTheme)
	}
	cleanPath := filepath.Clean(trimmed)
	if hasControlChar(cleanPath) {
		return "", fmt.Errorf("%w: control character in wallpaper path %q", ErrInvalidTheme, cleanPath)
	}
	info, err := os.Stat(cleanPath)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: wallpaper %q not found", ErrNotFound, cleanPath)
	}
	if !isWallpaperExt(filepath.Ext(cleanPath)) {
		return "", fmt.Errorf("%w: unsupported wallpaper extension %q", ErrInvalidTheme, filepath.Ext(cleanPath))
	}
	return cleanPath, nil
}

func resolveWallpaperPosition(dataDir, systemDataDir, themeID, path string) (idx, total int) {
	wps, err := listThemeWallpapers(dataDir, systemDataDir, themeID)
	if err != nil {
		return 0, 1
	}
	if found := slices.Index(wps, path); found >= 0 {
		return found, len(wps)
	}
	return 0, 1
}

func parseWallpaperDirection(direction string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "", "next":
		return 1, nil
	case "prev":
		return -1, nil
	default:
		return 0, fmt.Errorf("%w: invalid wallpaper direction %q", ErrInvalidTheme, direction)
	}
}

func listThemeWallpapers(dataDir, systemDataDir, themeID string) ([]string, error) {
	for _, root := range []string{dataDir, systemDataDir} {
		if root == "" {
			continue
		}
		out, err := scanWallpaperFiles(filepath.Join(root, "wallpapers", themeID))
		if err != nil {
			return nil, err
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return nil, fmt.Errorf("%w: no wallpapers for theme %q", ErrNotFound, themeID)
}

func scanWallpaperFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: read wallpapers %q: %w", ErrNotFound, dir, err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && isSafeFilename(e.Name()) && !strings.HasPrefix(e.Name(), ".") && isWallpaperExt(filepath.Ext(e.Name())) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	slices.Sort(out)
	return out, nil
}

func isWallpaperExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".webp":
		return true
	default:
		return false
	}
}

func pickNextWallpaperIndex(wps []string, cur string, step int) int {
	idx := slices.Index(wps, cur)
	if idx < 0 {
		if step < 0 {
			idx = 0
		} else {
			idx = -1
		}
	}
	return (idx + step + len(wps)) % len(wps)
}

func (s *Service) syncWallpaperTargets(ctx context.Context, resolved ResolvedTheme, wallpaperPath string) {
	st := State{Theme: resolved.ID, Wallpapers: map[string]string{resolved.ID: wallpaperPath}}
	env := s.buildTargetEnv(resolved, st)
	file, _ := readTargetsFile(env)
	for _, tgt := range switchBuiltins(file, []target{rofiTarget{}, hyprlockTarget{}, loginTarget{}}) {
		if tgt.Available(env) {
			_ = tgt.Apply(ctx, resolved, env)
		}
	}
}

func (s *Service) applyLiveWallpaper(ctx context.Context, resolved ResolvedTheme, res WallpaperResult, step int, noNotify bool) error {
	if s.deps.WaylandDisplay == "" || s.deps.Runner == nil || s.deps.LookPath == nil {
		return nil
	}
	if _, err := s.deps.LookPath("awww"); err == nil {
		angle := "30"
		if step < 0 {
			angle = "210"
		}
		_, stderr, runErr := s.deps.Runner.Run(
			ctx, "awww", "img", res.Path,
			"--transition-type", "wave",
			"--transition-angle", angle,
			"--transition-duration", "0.8",
			"--transition-fps", "60",
		)
		if runErr != nil {
			return fmt.Errorf("awww img: %s (%w)", strings.TrimSpace(stderr), runErr)
		}
	}
	if !noNotify {
		if _, err := s.deps.LookPath("notify-send"); err == nil {
			summary := fmt.Sprintf("󰸉 %s (%d/%d)", resolved.Label, res.Index+1, res.Total)
			_, _, _ = s.deps.Runner.Run(ctx, "notify-send", "-a", "kaiki", summary, res.Name)
		}
	}
	return nil
}
