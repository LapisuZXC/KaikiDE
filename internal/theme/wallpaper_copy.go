package theme

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // a decoder for wallpapers
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/imgscale"
)

const (
	// A copy pays off when awww has clearly fewer pixels to read: above this
	// share of the original's sides it does not.
	copyMaxScale = 0.8
	// copyMaxPixels bounds the memory one picture can cost kaikid; an 8K
	// wallpaper is 33 million.
	copyMaxPixels = 40_000_000
)

// PrepareWallpapers makes screen-sized copies of the large wallpapers of the
// theme in use and drops the copies whose wallpaper is gone or changed. awww
// reads the whole file at every change, so a 6500x3200 wallpaper takes several
// times as long to show as one of the screen's size. It returns how many copies
// it made. A wallpaper that cannot be copied is shown from its own file.
func (s *Service) PrepareWallpapers(ctx context.Context) (int, error) {
	box := screenBox(ctx, s.deps)
	if box == (image.Point{}) || s.deps.CacheDir == "" {
		return 0, nil
	}
	id, err := s.CurrentID()
	if err != nil {
		return 0, err
	}
	paths, err := s.listThemeWallpapers(id)
	if err != nil && !errors.Is(err, ErrNotFound) { // a theme may have none
		return 0, err
	}
	if chosen := s.LoadState().Wallpapers[id]; chosen != "" {
		paths = append(paths, chosen)
	}
	made, err := makeWallpaperCopies(ctx, s.deps, box, paths)
	return made, errors.Join(err, s.dropOldCopies(paths))
}

func makeWallpaperCopies(ctx context.Context, deps Deps, box image.Point, paths []string) (int, error) {
	made := 0
	var errs []error
	for _, path := range paths {
		if ctx.Err() != nil {
			return made, ctx.Err()
		}
		ok, err := makeWallpaperCopy(copyPath(deps, box, path), path, box)
		if err != nil {
			errs = append(errs, err)
		}
		if ok {
			made++
		}
	}
	return made, errors.Join(errs...)
}

// wallpaperToShow returns the copy of a wallpaper for the screens there are now,
// or the wallpaper itself when it has none.
func wallpaperToShow(ctx context.Context, deps Deps, path string) string {
	if deps.CacheDir == "" {
		return path
	}
	box := screenBox(ctx, deps)
	if box == (image.Point{}) {
		return path
	}
	if copied := copyPath(deps, box, path); copied != "" && pathExists(copied) {
		return copied
	}
	return path
}

// screenBox is the smallest box every screen fits in, in real pixels. One copy
// serves all of them, because awww is given one file for all.
func screenBox(ctx context.Context, deps Deps) image.Point {
	var box image.Point
	if deps.Hypr == nil {
		return box
	}
	mons, err := deps.Hypr.Monitors(ctx)
	if err != nil {
		return box
	}
	for _, m := range mons {
		w, h := m.Width, m.Height
		if m.Transform%2 == 1 { // turned by 90 or 270 degrees
			w, h = h, w
		}
		box = image.Pt(max(box.X, w), max(box.Y, h))
	}
	return box
}

func copiesDir(deps Deps) string { return filepath.Join(deps.CacheDir, "wallpapers") }

func copyPath(deps Deps, box image.Point, path string) string {
	name := copyName(path)
	if name == "" {
		return ""
	}
	return filepath.Join(copiesDir(deps), fmt.Sprintf("%dx%d", box.X, box.Y), name)
}

// copyName is of one version of a file: a wallpaper replaced under its name has
// another copy. The name in front is for people, who see it in `awww query`.
func copyName(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\n%d\n%d", path, info.Size(), info.ModTime().UnixNano()))
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base)) + "." + hex.EncodeToString(sum[:6]) + ".png"
}

func makeWallpaperCopy(dest, path string, box image.Point) (bool, error) {
	if dest == "" || pathExists(dest) {
		return false, nil
	}
	size, ok := copySize(path, box)
	if !ok {
		return false, nil
	}
	f, err := os.Open(path) //nolint:gosec // a wallpaper of the user's own choice
	if err != nil {
		return false, fmt.Errorf("copy wallpaper: %w", err)
	}
	defer func() { _ = f.Close() }()
	src, _, err := image.Decode(f)
	if err != nil {
		return false, fmt.Errorf("copy wallpaper %s: %w", path, err)
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, imgscale.Down(src, size.X, size.Y)); err != nil {
		return false, fmt.Errorf("copy wallpaper %s: %w", path, err)
	}
	if err := atomicfile.Write(dest, buf.Bytes(), 0o600); err != nil {
		return false, fmt.Errorf("copy wallpaper %s: %w", path, err)
	}
	return true, nil
}

// copySize is the size at which a wallpaper still covers box, which is how awww
// fits it. It is false for one that is small enough, too large to read, or of a
// format Go has no decoder for (WebP).
func copySize(path string, box image.Point) (image.Point, bool) {
	f, err := os.Open(path) //nolint:gosec // a wallpaper of the user's own choice
	if err != nil {
		return image.Point{}, false
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > copyMaxPixels/cfg.Height {
		return image.Point{}, false
	}
	scale := max(float64(box.X)/float64(cfg.Width), float64(box.Y)/float64(cfg.Height))
	if scale > copyMaxScale {
		return image.Point{}, false
	}
	return image.Pt(
		max(box.X, int(float64(cfg.Width)*scale+0.5)),
		max(box.Y, int(float64(cfg.Height)*scale+0.5)),
	), true
}

// dropOldCopies keeps the copies of every theme's wallpapers and of used, for
// all the screens they were made for: a laptop goes back to its dock.
func (s *Service) dropOldCopies(used []string) error {
	keep := map[string]bool{}
	for _, dir := range []string{s.deps.DataDir, s.deps.SystemDataDir} {
		if dir == "" {
			continue
		}
		found, err := filepath.Glob(filepath.Join(dir, "wallpapers", "*", "*"))
		if err != nil {
			return fmt.Errorf("list wallpapers: %w", err)
		}
		used = append(used, found...)
	}
	for _, chosen := range s.LoadState().Wallpapers {
		used = append(used, chosen)
	}
	for _, path := range used {
		keep[copyName(path)] = true
	}
	copies, err := filepath.Glob(filepath.Join(copiesDir(s.deps), "*", "*.png"))
	if err != nil {
		return fmt.Errorf("list wallpaper copies: %w", err)
	}
	var errs []error
	for _, path := range copies {
		if !keep[filepath.Base(path)] {
			errs = append(errs, os.Remove(path))
		}
	}
	return errors.Join(errs...)
}
