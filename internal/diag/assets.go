package diag

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/imgmeta"
)

const (
	defaultMinAssetWidth  = 1920
	defaultMinAssetHeight = 1080
)

// AssetOptions specifies minimum requirements for image asset checks.
type AssetOptions struct {
	MinWidth  int
	MinHeight int
}

// AssetItem describes a single validated image file.
type AssetItem struct {
	Name   string   `json:"name"`
	Path   string   `json:"path"`
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Ratio  float64  `json:"ratio"`
	Mode   string   `json:"mode"`
	Flags  []string `json:"flags,omitempty"`
}

// AssetReport summarizes validation results across a directory of images.
type AssetReport struct {
	Dir       string      `json:"dir"`
	MinWidth  int         `json:"min_width"`
	MinHeight int         `json:"min_height"`
	Items     []AssetItem `json:"items"`
}

// HasWarnings returns true if any checked asset reported warnings.
func (r AssetReport) HasWarnings() bool {
	for _, it := range r.Items {
		if len(it.Flags) > 0 {
			return true
		}
	}
	return false
}

// AssetCheck verifies dimensions, aspect ratio, and color mode of PNG/JPEG/WebP files in a directory.
func (s *Service) AssetCheck(dir string, opts AssetOptions) (AssetReport, error) {
	minW := opts.MinWidth
	if minW <= 0 {
		minW = defaultMinAssetWidth
	}
	minH := opts.MinHeight
	if minH <= 0 {
		minH = defaultMinAssetHeight
	}

	names, err := listAssetNames(dir)
	if err != nil {
		return AssetReport{}, err
	}

	rep := AssetReport{
		Dir:       dir,
		MinWidth:  minW,
		MinHeight: minH,
		Items:     make([]AssetItem, 0, len(names)),
	}
	for _, name := range names {
		fullPath := filepath.Join(dir, name)
		info, err := imgmeta.InspectFile(fullPath)
		if err != nil {
			if errors.Is(err, imgmeta.ErrUnsupportedFormat) {
				return AssetReport{}, fmt.Errorf("%w: %w", ErrImageFormat, err)
			}
			return AssetReport{}, err
		}
		rep.Items = append(rep.Items, AssetItem{
			Name:   name,
			Path:   fullPath,
			Width:  info.Width,
			Height: info.Height,
			Ratio:  info.Ratio,
			Mode:   info.Mode,
			Flags:  imgmeta.ValidateFlags(info, minW, minH),
		})
	}
	return rep, nil
}

func listAssetNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read asset dir %s: %w", dir, err)
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if imgmeta.IsSupportedExt(filepath.Ext(e.Name())) {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: no images in %s", ErrNotFound, dir)
	}
	slices.Sort(names)
	return names, nil
}
