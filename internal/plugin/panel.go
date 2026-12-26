package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// MaxPanelFiles bounds how many files a pack may bring for one panel.
	MaxPanelFiles = 16
	// MaxPanelFileBytes bounds each of them.
	MaxPanelFileBytes = 256 << 10

	minPanelSize   = 200
	maxPanelWidth  = 1600
	maxPanelHeight = 1200
	defPanelWidth  = 640
	defPanelHeight = 440

	panelFileRunes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
)

// Panel is a window of the plugin: a QML file that a process of its own shows
// (api 2).
type Panel struct {
	File   string `json:"file"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// Size is the window's size, with the default for what the manifest leaves out.
func (p Panel) Size() (width, height int) {
	width, height = p.Width, p.Height
	if width == 0 {
		width = defPanelWidth
	}
	if height == 0 {
		height = defPanelHeight
	}
	return width, height
}

// ValidPanelFile reports whether name can be a file of a panel: one plain path
// segment of letters, digits, '-' and '_', ending in .qml or .js.
func ValidPanelFile(name string) bool {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if (ext != ".qml" && ext != ".js") || stem == "" || len(name) > maxNameLen {
		return false
	}
	return strings.Trim(stem, panelFileRunes) == ""
}

func validatePanel(p *Panel) error {
	if p == nil {
		return nil
	}
	if !ValidPanelFile(p.File) || path.Ext(p.File) != ".qml" {
		return fmt.Errorf("%w: panel file %q: name one .qml file in the plugin's folder with letters, digits, '-' and '_'", ErrInvalid, p.File)
	}
	if !panelSizeFits(p.Width, maxPanelWidth) || !panelSizeFits(p.Height, maxPanelHeight) {
		return fmt.Errorf("%w: panel size: want a width of %d to %d and a height of %d to %d", ErrInvalid, minPanelSize, maxPanelWidth, minPanelSize, maxPanelHeight)
	}
	return nil
}

func panelSizeFits(n, most int) bool {
	return n == 0 || (n >= minPanelSize && n <= most)
}

// checkPanelFile says why the panel of an installed plugin cannot be shown.
func checkPanelFile(dir string, p *Panel) error {
	if p == nil {
		return nil
	}
	info, err := os.Lstat(filepath.Join(dir, p.File))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: no %s, the file of its panel", ErrInvalid, p.File)
	case err != nil:
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%w: %s is a symlink or not a regular file", ErrInvalid, p.File)
	}
	return nil
}
