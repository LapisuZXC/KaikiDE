package theme

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/xcursor"
)

// CursorShape is one cursor of a theme as a PNG a settings surface can show.
type CursorShape struct {
	// Shape is arrow, pointer, text or wait, whatever the theme names the file.
	Shape string `json:"shape"`
	Path  string `json:"path"`
}

// CursorPreview is an installed cursor theme and the images that show it.
type CursorPreview struct {
	Name string `json:"name"`
	// Preview is the path of the first of Shapes, the arrow when the theme
	// has one; empty when none of its cursors could be read.
	Preview string        `json:"preview"`
	Shapes  []CursorShape `json:"shapes"`
}

const (
	// The nominal size previews are taken at: sharp in a row of a list on a
	// HiDPI screen, and a size nearly every theme ships.
	cursorPreviewSize = 48
	// Part of every cache key: raise it when the rendering changes.
	cursorPreviewVersion = "1"
	cursorInheritsMax    = 8
)

// cursorShapes are the shapes a preview shows, each with the file names
// themes use for it: the freedesktop name and the X11 ones older themes ship.
func cursorShapes() []struct {
	shape string
	files []string
} {
	return []struct {
		shape string
		files []string
	}{
		{"arrow", []string{"left_ptr", "default", "arrow"}},
		{"pointer", []string{"pointer", "hand2", "hand1", "pointing_hand"}},
		{"text", []string{"text", "xterm", "ibeam"}},
		{"wait", []string{"wait", "watch"}},
	}
}

// CursorPreviews lists the installed cursor themes, in the order of
// UIStatus.Cursors, with PNG previews of their main shapes. Qt cannot load a
// cursor file, so the previews are rendered here, once: a PNG is named after
// the cursor file's path, time and size, and made only when it is missing.
// Previews no installed theme accounts for are removed on the way.
func (s *Service) CursorPreviews() []CursorPreview {
	names := s.listCursorThemes()
	out := make([]CursorPreview, 0, len(names))
	root := s.cursorPreviewDir()
	keep := make(map[string]bool)
	for _, name := range names {
		entry := CursorPreview{Name: name, Shapes: []CursorShape{}}
		for _, sh := range cursorShapes() {
			if root == "" {
				break
			}
			src, info := s.findCursorFile(name, sh.files, make(map[string]bool))
			if src == "" {
				continue
			}
			path, err := renderCursorPreview(src, info, filepath.Join(root, name), sh.shape)
			if err != nil {
				// A file that is not a cursor: the theme is listed without this shape.
				continue
			}
			keep[path] = true
			entry.Shapes = append(entry.Shapes, CursorShape{Shape: sh.shape, Path: path})
		}
		if len(entry.Shapes) > 0 {
			entry.Preview = entry.Shapes[0].Path
		}
		out = append(out, entry)
	}
	pruneCursorPreviews(root, keep)
	return out
}

// cursorPreviewDir holds a directory of PNGs per cursor theme.
func (s *Service) cursorPreviewDir() string {
	if s.deps.CacheDir == "" {
		return ""
	}
	return filepath.Join(s.deps.CacheDir, "cursor-previews")
}

// findCursorFile returns the first of the files a theme has, as the real path
// of a regular file and its info. Only when the theme has none of them is it
// looked for in the themes its index.theme inherits, as the toolkits do.
func (s *Service) findCursorFile(themeName string, files []string, seen map[string]bool) (string, os.FileInfo) {
	// A theme name comes from a directory listing or from an index.theme.
	if seen[themeName] || len(seen) >= cursorInheritsMax || !isSafeFilename(themeName) {
		return "", nil
	}
	seen[themeName] = true
	var parents []string
	for _, root := range s.cursorRoots() {
		dir := filepath.Join(root, themeName)
		for _, file := range files {
			if path, info := cursorFileInside(dir, file); path != "" {
				return path, info
			}
		}
		parents = append(parents, iconThemeInherits(filepath.Join(dir, "index.theme"))...)
	}
	for _, parent := range parents {
		if path, info := s.findCursorFile(parent, files, seen); path != "" {
			return path, info
		}
	}
	return "", nil
}

// cursorFileInside resolves cursors/<file> of a theme directory. Themes link
// one shape to another all the time; a link that leads out of the theme is
// not followed, because a theme is a download and its preview is shown.
func cursorFileInside(themeDir, file string) (string, os.FileInfo) {
	realTheme, err := filepath.EvalSymlinks(themeDir)
	if err != nil {
		return "", nil
	}
	realFile, err := filepath.EvalSymlinks(filepath.Join(themeDir, "cursors", file))
	if err != nil {
		return "", nil
	}
	rel, err := filepath.Rel(realTheme, realFile)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", nil
	}
	info, err := os.Stat(realFile)
	if err != nil || !info.Mode().IsRegular() {
		return "", nil
	}
	return realFile, info
}

// iconThemeInherits reads Inherits of the [Icon Theme] section.
func iconThemeInherits(indexFile string) []string {
	f, err := os.Open(filepath.Clean(indexFile))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out []string
	inSection := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inSection = line == "[Icon Theme]"
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !inSection || !ok || strings.TrimSpace(key) != "Inherits" {
			continue
		}
		for _, name := range strings.Split(val, ",") {
			if name = strings.TrimSpace(name); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

// renderCursorPreview returns the PNG of a cursor file in dir, writing it
// when the cache has none for the file as it is now.
func renderCursorPreview(src string, info os.FileInfo, dir, shape string) (string, error) {
	key := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%d\x00%d", cursorPreviewVersion, src, info.ModTime().UnixNano(), info.Size()))
	out := filepath.Join(dir, shape+"-"+hex.EncodeToString(key[:8])+".png")
	if pathExists(out) {
		return out, nil
	}
	f, err := os.Open(filepath.Clean(src))
	if err != nil {
		return "", fmt.Errorf("open cursor: %w", err)
	}
	defer func() { _ = f.Close() }()
	img, err := xcursor.Decode(f, cursorPreviewSize)
	if err != nil {
		return "", fmt.Errorf("%s: %w", src, err)
	}
	// Themes draw a cursor in the corner of a larger canvas; without the
	// empty part the previews of different themes come out the same size.
	visible := opaqueBounds(img)
	if visible.Empty() {
		return "", fmt.Errorf("%s: %w: nothing to show", src, xcursor.ErrFormat)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img.SubImage(visible)); err != nil {
		return "", fmt.Errorf("encode preview: %w", err)
	}
	if err := writeFileAtomic(out, buf.Bytes()); err != nil {
		return "", err
	}
	return out, nil
}

func opaqueBounds(img *image.RGBA) image.Rectangle {
	var box image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.Pix[img.PixOffset(x, y)+3] != 0 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// pruneCursorPreviews removes what is in the cache and not in keep: previews
// of a cursor file that changed since, and of themes no longer installed.
func pruneCursorPreviews(root string, keep map[string]bool) {
	if root == "" {
		return
	}
	themes, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, themeDir := range themes {
		dir := filepath.Join(root, themeDir.Name())
		files, _ := os.ReadDir(dir)
		kept := 0
		for _, f := range files {
			if path := filepath.Join(dir, f.Name()); keep[path] {
				kept++
			} else {
				_ = os.RemoveAll(path)
			}
		}
		if kept == 0 {
			_ = os.RemoveAll(dir)
		}
	}
}
