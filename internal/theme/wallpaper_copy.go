package theme

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the decoders for wallpapers
	_ "image/png"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/imgscale"
)

const (
	// copyMaxPixels bounds the memory one picture can cost kaikid; an 8K
	// wallpaper is 33 million.
	copyMaxPixels = 40_000_000
	// copiesMaxBytes bounds the folder of copies, which are not compressed: some
	// 60 for a 1080p screen, 15 for a 4K one.
	copiesMaxBytes = 512 << 20
	pamPixelBytes  = 4
)

// PrepareWallpapers makes copies of the wallpapers that can be shown next, in
// the screen's size and not compressed, and drops the copies whose wallpaper is
// gone or changed. awww unpacks and resizes the file at every change, which for
// a 6500x3200 PNG takes five times as long as everything else it does. It
// returns how many copies it made. A wallpaper without one is shown from its
// own file.
func (s *Service) PrepareWallpapers(ctx context.Context) (int, error) {
	box := screenBox(ctx, s.deps)
	if box == (image.Point{}) || s.deps.CacheDir == "" {
		return 0, nil
	}
	paths, err := s.wallpapersToCopy()
	if err != nil {
		return 0, err
	}
	plan, planned := planCopies(s.deps, box, paths)
	return makeWallpaperCopies(ctx, plan, s.dropOldCopies(plan, planned))
}

// wallpaperCopy is a copy that should exist.
type wallpaperCopy struct {
	from, to string
	size     image.Point
}

// planCopies picks the first of paths whose copies fit the limit, and says how
// many bytes they take.
func planCopies(deps Deps, box image.Point, paths []string) ([]wallpaperCopy, int64) {
	var plan []wallpaperCopy
	var total int64
	seen := map[string]bool{}
	for _, path := range paths {
		size, ok := copySize(path, box)
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		bytes := int64(size.X) * int64(size.Y) * pamPixelBytes
		if total+bytes > deps.WallpaperCopiesMax {
			break
		}
		total += bytes
		plan = append(plan, wallpaperCopy{from: path, to: copyPath(deps, box, path), size: size})
	}
	return plan, total
}

// wallpapersToCopy lists the wallpapers by how soon they can be asked for: the
// one in use, those a switch to another theme shows, then the rest of the theme.
func (s *Service) wallpapersToCopy() ([]string, error) {
	id, err := s.CurrentID()
	if err != nil {
		return nil, err
	}
	own, err := s.listThemeWallpapers(id)
	if err != nil && !errors.Is(err, ErrNotFound) { // a theme may have none
		return nil, err
	}
	chosen := s.LoadState().Wallpapers
	paths := []string{chosen[id]}
	for _, other := range slices.Sorted(maps.Keys(chosen)) {
		paths = append(paths, chosen[other])
	}
	paths = append(paths, own...)
	return slices.DeleteFunc(paths, func(p string) bool { return p == "" }), nil
}

// makeWallpaperCopies makes those of plan that are missing. before is the error
// so far; one wallpaper that cannot be read does not stop the others.
func makeWallpaperCopies(ctx context.Context, plan []wallpaperCopy, before error) (int, error) {
	made := 0
	errs := []error{before}
	for _, c := range plan {
		if ctx.Err() != nil {
			return made, ctx.Err()
		}
		if pathExists(c.to) {
			continue
		}
		if err := c.make(); err != nil {
			errs = append(errs, fmt.Errorf("copy wallpaper %s: %w", c.from, err))
			continue
		}
		made++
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
	return strings.TrimSuffix(base, filepath.Ext(base)) + "." + hex.EncodeToString(sum[:6]) + ".pam"
}

func (c wallpaperCopy) make() error {
	f, err := os.Open(c.from)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	src, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	return atomicfile.Write(c.to, encodePAM(imgscale.Down(src, c.size.X, c.size.Y)), 0o600)
}

// encodePAM writes the pixels as they are, in the one such format that awww
// reads and that has transparency.
func encodePAM(img *image.NRGBA) []byte {
	b := img.Bounds()
	head := fmt.Sprintf("P7\nWIDTH %d\nHEIGHT %d\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n", b.Dx(), b.Dy())
	return append([]byte(head), img.Pix...)
}

// copySize is the size at which a wallpaper still covers box, which is how awww
// fits it, and never more than its own. It is false for one that is too large to
// read or of a format Go has no decoder for (WebP).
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
	scale := min(1, max(float64(box.X)/float64(cfg.Width), float64(box.Y)/float64(cfg.Height)))
	return image.Pt(int(math.Ceil(float64(cfg.Width)*scale-0.01)), int(math.Ceil(float64(cfg.Height)*scale-0.01))), true
}

// dropOldCopies removes the copies whose wallpaper is gone or changed. The other
// ones, of another theme or screen, stay while they fit beside the planned ones:
// people switch back, and a laptop returns to its dock.
func (s *Service) dropOldCopies(plan []wallpaperCopy, planned int64) error {
	live, err := s.liveCopyNames()
	if err != nil {
		return err
	}
	copies, err := filepath.Glob(filepath.Join(copiesDir(s.deps), "*", "*"))
	if err != nil {
		return fmt.Errorf("list wallpaper copies: %w", err)
	}
	total := planned
	var errs []error
	for _, path := range copies {
		if slices.ContainsFunc(plan, func(c wallpaperCopy) bool { return c.to == path }) {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if live[filepath.Base(path)] && total+info.Size() <= s.deps.WallpaperCopiesMax {
			total += info.Size()
			continue
		}
		errs = append(errs, os.Remove(path))
	}
	return errors.Join(errs...)
}

// liveCopyNames names the copies of every wallpaper there is.
func (s *Service) liveCopyNames() (map[string]bool, error) {
	paths := slices.Collect(maps.Values(s.LoadState().Wallpapers))
	for _, dir := range []string{s.deps.DataDir, s.deps.SystemDataDir} {
		if dir == "" {
			continue
		}
		found, err := filepath.Glob(filepath.Join(dir, "wallpapers", "*", "*"))
		if err != nil {
			return nil, fmt.Errorf("list wallpapers: %w", err)
		}
		paths = append(paths, found...)
	}
	names := make(map[string]bool, len(paths))
	for _, path := range paths {
		names[copyName(path)] = true
	}
	return names, nil
}
