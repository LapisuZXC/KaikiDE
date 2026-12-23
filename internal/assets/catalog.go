package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/platform/imgmeta"
	"github.com/LapisuZXC/KaikiDE/internal/wallpapers"
)

// WallpaperEntry describes a wallpaper in a local theme collection or built-in fallback.
type WallpaperEntry struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Mode   string `json:"mode"`
	SHA256 string `json:"sha256"`
	Source string `json:"source"`
}

// ManifestEntry records an entry in the curated 0%-AI asset provenance manifest.
type ManifestEntry struct {
	// Kind is "wallpaper" (configs/wallpapers/<theme>/) or "logo" (configs/logos/).
	Kind     string `json:"kind"`
	Theme    string `json:"theme,omitempty"`
	Filename string `json:"filename"`
	URL      string `json:"url"`
	Author   string `json:"author,omitempty"`
	License  string `json:"license,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	// Changes says how a derived file differs from its source, as CC-BY asks.
	Changes string `json:"changes,omitempty"`
}

// ListWallpapers returns the theme's wallpapers by name, the user's own and
// those of the package, followed by the generic fallback ones.
func (s *Service) ListWallpapers(themeID string) ([]WallpaperEntry, error) {
	if err := validateThemeID(themeID); err != nil {
		return nil, fmt.Errorf("%w: invalid theme id %q", err, themeID)
	}
	var userRoot string
	if s.dataDir != "" {
		userRoot = filepath.Join(s.dataDir, "wallpapers")
	}
	files, err := wallpapers.List(userRoot, s.systemWallpapersDir, themeID)
	if err != nil {
		return nil, err
	}
	out := loadWallpaperEntries(files, "local")
	if s.fallbackDir == "" {
		return out, nil
	}
	fallback, err := scanWallpaperDir(filepath.Dir(s.fallbackDir), filepath.Base(s.fallbackDir), "fallback")
	if err != nil {
		return nil, err
	}
	return append(out, fallback...), nil
}

// LoadManifest reads the asset provenance JSON manifest.
func LoadManifest(path string) ([]ManifestEntry, error) {
	clean := filepath.Clean(path)
	raw, err := os.ReadFile(clean)
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", clean, err)
	}
	var entries []ManifestEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("%w: parse manifest %s: %w", ErrInvalidArgument, clean, err)
	}
	return entries, nil
}

// scanWallpaperDir reads the wallpapers of the one directory root/name.
func scanWallpaperDir(root, name, source string) ([]WallpaperEntry, error) {
	files, err := wallpapers.List(root, "", name)
	if err != nil {
		return nil, err
	}
	return loadWallpaperEntries(files, source), nil
}

// loadWallpaperEntries describes the files that are readable images. source
// names where the files that are not the package's come from.
func loadWallpaperEntries(files []wallpapers.File, source string) []WallpaperEntry {
	items := make([]WallpaperEntry, 0, len(files))
	for _, f := range files {
		from := source
		if f.System {
			from = "system"
		}
		if entry, ok := loadWallpaperEntry(f, from); ok {
			items = append(items, entry)
		}
	}
	return items
}

func loadWallpaperEntry(file wallpapers.File, source string) (WallpaperEntry, bool) {
	info, err := imgmeta.InspectFile(file.Path)
	if err != nil {
		return WallpaperEntry{}, false
	}
	// A root keeps a symlink from leading the read out of the collection.
	root, err := os.OpenRoot(filepath.Dir(file.Path))
	if err != nil {
		return WallpaperEntry{}, false
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(file.Name)
	if err != nil {
		return WallpaperEntry{}, false
	}
	defer func() { _ = f.Close() }()

	// Stream SHA-256 to avoid buffering 4K/8K wallpapers in memory.
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return WallpaperEntry{}, false
	}
	return WallpaperEntry{
		Name:   file.Name,
		Path:   file.Path,
		Width:  info.Width,
		Height: info.Height,
		Mode:   info.Mode,
		SHA256: hex.EncodeToString(h.Sum(nil)),
		Source: source,
	}, true
}
