package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/renameio/v2"

	"github.com/LapisuZXC/KaikiDE/internal/platform/imgmeta"
)

// ImportOptions sets minimum requirements for imported wallpapers.
type ImportOptions struct {
	MinWidth  int
	MinHeight int
}

// ImportWallpaper validates an image (resolution, RGB/RGBA, size) and atomically imports it
// into the theme's local collection, deduplicating identical files by SHA-256.
func (s *Service) ImportWallpaper(themeID, srcPath string, opts ImportOptions) (WallpaperEntry, error) {
	if err := validateThemeID(themeID); err != nil {
		return WallpaperEntry{}, fmt.Errorf("%w: invalid theme id %q", err, themeID)
	}
	if s.dataDir == "" {
		return WallpaperEntry{}, fmt.Errorf("%w: data directory not configured", ErrInvalidArgument)
	}

	minW, minH := normalizeMinSize(opts)
	cleanSrc := filepath.Clean(srcPath)
	info, data, err := s.readAndValidateWallpaper(cleanSrc, minW, minH)
	if err != nil {
		return WallpaperEntry{}, err
	}

	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])

	destDir := filepath.Join(s.dataDir, "wallpapers", themeID)
	existing, err := scanWallpaperDir(filepath.Dir(destDir), themeID, "local")
	if err != nil {
		return WallpaperEntry{}, err
	}
	for _, it := range existing {
		if sameContent(it.Path, data) {
			it.SHA256 = digest
			return it, nil
		}
	}

	destName := chooseDestFilename(destDir, filepath.Base(cleanSrc), digest[:8])
	destPath := filepath.Join(destDir, destName)
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return WallpaperEntry{}, fmt.Errorf("create wallpaper dir %s: %w", destDir, err)
	}
	if err := renameio.WriteFile(destPath, data, 0o600); err != nil {
		return WallpaperEntry{}, fmt.Errorf("store wallpaper %s: %w", destPath, err)
	}

	return WallpaperEntry{
		Name:   destName,
		Path:   destPath,
		Width:  info.Width,
		Height: info.Height,
		Mode:   info.Mode,
		SHA256: digest,
		Source: "local",
	}, nil
}

func normalizeMinSize(opts ImportOptions) (int, int) {
	w, h := opts.MinWidth, opts.MinHeight
	if w <= 0 {
		w = defaultMinWidth
	}
	if h <= 0 {
		h = defaultMinHeight
	}
	return w, h
}

func (s *Service) readAndValidateWallpaper(srcPath string, minW, minH int) (imgmeta.Info, []byte, error) {
	if err := s.validateSourceFile(srcPath); err != nil {
		return imgmeta.Info{}, nil, err
	}
	meta, err := imgmeta.InspectFile(srcPath)
	if err != nil {
		return imgmeta.Info{}, nil, fmt.Errorf("%w: %w", ErrInvalidAsset, err)
	}
	if flags := imgmeta.ValidateFlags(meta, minW, minH); len(flags) > 0 {
		return imgmeta.Info{}, nil, fmt.Errorf("%w: %s (%dx%d %s)", ErrInvalidAsset, strings.Join(flags, ", "), meta.Width, meta.Height, meta.Mode)
	}

	realSrc, err := filepath.EvalSymlinks(srcPath)
	if err != nil {
		return imgmeta.Info{}, nil, fmt.Errorf("resolve %s: %w", srcPath, err)
	}
	root, err := os.OpenRoot(filepath.Dir(realSrc))
	if err != nil {
		return imgmeta.Info{}, nil, fmt.Errorf("open source dir for %s: %w", realSrc, err)
	}
	defer func() { _ = root.Close() }()

	data, err := root.ReadFile(filepath.Base(realSrc))
	if err != nil {
		return imgmeta.Info{}, nil, fmt.Errorf("read %s: %w", realSrc, err)
	}
	return meta, data, nil
}

func (s *Service) validateSourceFile(srcPath string) error {
	if !imgmeta.IsSupportedExt(filepath.Ext(srcPath)) {
		return fmt.Errorf("%w: unsupported extension %q", ErrInvalidAsset, filepath.Ext(srcPath))
	}
	st, err := os.Stat(srcPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrNotFound, srcPath)
		}
		return fmt.Errorf("stat %s: %w", srcPath, err)
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 {
		return fmt.Errorf("%w: not a non-empty regular file", ErrInvalidAsset)
	}
	if st.Size() > s.maxBytes {
		return fmt.Errorf("%w: %d bytes (max %d)", ErrTooLarge, st.Size(), s.maxBytes)
	}
	return nil
}

func chooseDestFilename(destDir, rawName, shortHash string) string {
	ext := strings.ToLower(filepath.Ext(rawName))
	stem := sanitizeStem(strings.TrimSuffix(rawName, filepath.Ext(rawName)))
	if stem == "" {
		stem = "wallpaper"
	}
	cand := stem + ext
	if _, err := os.Stat(filepath.Join(destDir, cand)); os.IsNotExist(err) {
		return cand
	}
	return stem + "-" + shortHash + ext
}

func sanitizeStem(raw string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range raw {
		if isASCIIAlphaNum(r) || r == '-' || r == '.' {
			b.WriteRune(r)
			prevUnderscore = false
			continue
		}
		if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_.-")
}

// sameContent compares sizes first, so few wallpapers are read whole.
func sameContent(path string, data []byte) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() != int64(len(data)) {
		return false
	}
	have, err := os.ReadFile(path) //nolint:gosec // a file of the wallpaper collection
	return err == nil && bytes.Equal(have, data)
}
