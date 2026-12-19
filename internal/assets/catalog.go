package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/imgmeta"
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

// ListWallpapers returns a sorted list of wallpapers for the given theme, checking per-theme system wallpapers before generic fallback.
func (s *Service) ListWallpapers(themeID string) ([]WallpaperEntry, error) {
	if err := validateThemeID(themeID); err != nil {
		return nil, fmt.Errorf("%w: invalid theme id %q", err, themeID)
	}

	out := []WallpaperEntry{}
	if s.dataDir != "" {
		userDir := filepath.Join(s.dataDir, "wallpapers", themeID)
		items, err := scanWallpaperDir(userDir, "local")
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	if len(out) == 0 && s.systemWallpapersDir != "" {
		sysDir := filepath.Join(s.systemWallpapersDir, themeID)
		items, err := scanWallpaperDir(sysDir, "system")
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	if s.fallbackDir != "" {
		fbItems, err := scanWallpaperDir(s.fallbackDir, "fallback")
		if err != nil {
			return nil, err
		}
		out = append(out, fbItems...)
	}
	return out, nil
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

func scanWallpaperDir(dir, source string) ([]WallpaperEntry, error) {
	names, err := listImageNames(dir)
	if err != nil || len(names) == 0 {
		return nil, err
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open wallpapers root %s: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	items := make([]WallpaperEntry, 0, len(names))
	for _, name := range names {
		if entry, ok := loadWallpaperEntry(root, dir, name, source); ok {
			items = append(items, entry)
		}
	}
	return items, nil
}

func listImageNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read wallpapers dir %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") && imgmeta.IsSupportedExt(filepath.Ext(e.Name())) {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

func loadWallpaperEntry(root *os.Root, dir, name, source string) (WallpaperEntry, bool) {
	fullPath := filepath.Join(dir, name)
	info, err := imgmeta.InspectFile(fullPath)
	if err != nil {
		return WallpaperEntry{}, false
	}
	f, err := root.Open(name)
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
		Name:   name,
		Path:   fullPath,
		Width:  info.Width,
		Height: info.Height,
		Mode:   info.Mode,
		SHA256: hex.EncodeToString(h.Sum(nil)),
		Source: source,
	}, true
}
