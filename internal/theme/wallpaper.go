package theme

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/LapisuZXC/KaikiDE/internal/wallpapers"
)

// WallpaperResult reports the newly selected wallpaper after cycling.
type WallpaperResult struct {
	ThemeID string `json:"theme_id"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Index   int    `json:"index"`
	Total   int    `json:"total"`
}

// CurrentWallpaper is the wallpaper of the theme in use.
func (s *Service) CurrentWallpaper() (WallpaperResult, error) {
	id, err := s.CurrentID()
	if err != nil {
		return WallpaperResult{}, err
	}
	t, err := s.Load(id)
	if err != nil {
		return WallpaperResult{}, err
	}
	path := s.wallpaperFor(t, s.LoadState().Wallpapers[id])
	if path == "" {
		return WallpaperResult{}, fmt.Errorf("%w: no wallpapers for theme %q", ErrNotFound, id)
	}
	idx, total := s.resolveWallpaperPosition(id, path)
	return WallpaperResult{ThemeID: id, Path: path, Name: filepath.Base(path), Index: idx, Total: total}, nil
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
	wps, err := s.listThemeWallpapers(id)
	if err != nil {
		return WallpaperResult{}, err
	}

	nextIdx := pickNextWallpaperIndex(wps, s.LoadState().Wallpapers[id], step)
	chosen := wps[nextIdx]
	if _, err := s.persistAppliedState(id, chosen); err != nil {
		return WallpaperResult{}, err
	}

	res := WallpaperResult{
		ThemeID: id,
		Path:    chosen,
		Name:    filepath.Base(chosen),
		Index:   nextIdx,
		Total:   len(wps),
	}
	if err := s.showWallpaper(ctx, resolved, res, step, noNotify); err != nil {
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
	idx, total := s.resolveWallpaperPosition(id, cleanPath)
	if _, err := s.persistAppliedState(id, cleanPath); err != nil {
		return WallpaperResult{}, err
	}
	res := WallpaperResult{
		ThemeID: id,
		Path:    cleanPath,
		Name:    filepath.Base(cleanPath),
		Index:   idx,
		Total:   total,
	}
	if err := s.showWallpaper(ctx, resolved, res, 1, noNotify); err != nil {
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

func (s *Service) resolveWallpaperPosition(themeID, path string) (idx, total int) {
	wps, err := s.listThemeWallpapers(themeID)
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

// listThemeWallpapers returns the paths of the theme's wallpapers, by name; it
// is an error for a theme to have none.
func (s *Service) listThemeWallpapers(themeID string) ([]string, error) {
	var userRoot, systemRoot string
	if s.deps.DataDir != "" {
		userRoot = filepath.Join(s.deps.DataDir, "wallpapers")
	}
	if s.deps.SystemDataDir != "" {
		systemRoot = filepath.Join(s.deps.SystemDataDir, "wallpapers")
	}
	files, err := wallpapers.List(userRoot, systemRoot, themeID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: no wallpapers for theme %q", ErrNotFound, themeID)
	}
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out, nil
}

// wallpaperFor returns the chosen wallpaper, else the theme's own file of that
// name (a package or an import may have moved it), else the theme's first one.
func (s *Service) wallpaperFor(t ResolvedTheme, chosen string) string {
	if chosen == "" {
		return s.firstWallpaper(t)
	}
	if pathExists(chosen) {
		return chosen
	}
	wps, err := s.listThemeWallpapers(t.ID)
	if err != nil {
		return ""
	}
	if i := slices.IndexFunc(wps, func(p string) bool { return filepath.Base(p) == filepath.Base(chosen) }); i >= 0 {
		return wps[i]
	}
	return s.firstWallpaper(t)
}

// firstWallpaper returns the theme's own default wallpaper, else its first
// one, else "".
func (s *Service) firstWallpaper(t ResolvedTheme) string {
	wps, err := s.listThemeWallpapers(t.ID)
	if err != nil {
		return ""
	}
	if i := slices.IndexFunc(wps, func(p string) bool { return filepath.Base(p) == t.DefaultWallpaper }); i >= 0 {
		return wps[i]
	}
	return wps[0]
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
	targets := []target{hyprlockTarget{}, loginTarget{}}
	// The launcher of a theme with a sprite does not show the wallpaper.
	if resolved.Fastfetch.Logo == "" || s.checkFastfetchLogo(resolved) != nil {
		targets = append(targets, rofiTarget{})
	}
	for _, tgt := range switchBuiltins(file, targets) {
		if tgt.Available(env) {
			_ = tgt.Apply(ctx, resolved, env)
		}
	}
}

// showWallpaper changes the screen while the lock screen and the launcher get
// their files: each of those waits for the disk, and the screen need not.
func (s *Service) showWallpaper(ctx context.Context, resolved ResolvedTheme, res WallpaperResult, step int, noNotify bool) error {
	var files sync.WaitGroup
	files.Go(func() { s.syncWallpaperTargets(ctx, resolved, res.Path) })
	defer files.Wait()
	return s.applyLiveWallpaper(ctx, resolved, res, step, noNotify)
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
			ctx, "awww", "img", wallpaperToShow(ctx, s.deps, res.Path),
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
