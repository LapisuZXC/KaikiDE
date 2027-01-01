package theme

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Sentinel errors returned by bundle export and import.
var (
	ErrAlreadyExists = errors.New("theme already exists")
	ErrInvalidBundle = errors.New("invalid theme bundle")
)

// ExportOptions configures portable theme bundle export.
type ExportOptions struct {
	Raw           bool
	ClockOverride *ClockConfig
	AnimOverride  *AnimConfig
}

// ExportReport summarizes the generated portable theme bundle archive.
type ExportReport struct {
	ThemeID    string `json:"theme_id"`
	OutputPath string `json:"output_path"`
	Raw        bool   `json:"raw"`
	Wallpapers int    `json:"wallpapers"`
	Logos      int    `json:"logos"`
	Fonts      int    `json:"fonts"`
	Cursors    int    `json:"cursors"`
	Bytes      int64  `json:"bytes"`
}

// ImportOptions configures portable theme bundle import.
type ImportOptions struct {
	Force bool
	// Keep adds only the bundle's wallpapers to a theme that exists already and
	// leaves the user's version of it alone.
	Keep   bool
	AsID   string
	DryRun bool
}

// ImportReport summarizes an imported theme bundle.
type ImportReport struct {
	ThemeID     string `json:"theme_id"`
	Source      string `json:"source"`
	DryRun      bool   `json:"dry_run"`
	Overwritten bool   `json:"overwritten"`
	BackupPath  string `json:"backup_path,omitempty"`
	// Kept is set when the same theme was installed already: its file stays and
	// only the bundle's wallpapers, logos, fonts and cursors are added.
	Kept bool `json:"kept,omitempty"`
	// Updated is set with Kept when the installed theme was an unedited base theme
	// of an earlier release: its definition is replaced, the user's choices stay.
	Updated    bool `json:"updated,omitempty"`
	Wallpapers int  `json:"wallpapers"`
	Logos      int  `json:"logos"`
	Fonts      int  `json:"fonts"`
	Cursors    int  `json:"cursors"`
	// Pack is set for a wallpaper pack, which adds wallpapers to ThemeID.
	Pack bool `json:"pack,omitempty"`
	// DefaultWallpaper is the pack wallpaper now selected for ThemeID, if any.
	DefaultWallpaper string `json:"default_wallpaper,omitempty"`
}

type bundleEntry struct {
	arcPath string
	srcPath string
	data    []byte
}

// Export packages a theme definition and its wallpapers, user fonts, and user cursors into a .tar.gz archive.
func (s *Service) Export(ctx context.Context, id, outPath string, opts ExportOptions) (ExportReport, error) {
	if strings.TrimSpace(id) == "" {
		var err error
		id, err = s.CurrentID()
		if err != nil {
			return ExportReport{}, err
		}
	}
	if err := validateThemeID(id); err != nil {
		return ExportReport{}, err
	}
	cleanOut := filepath.Clean(strings.TrimSpace(outPath))
	if cleanOut == "" || cleanOut == "." {
		return ExportReport{}, fmt.Errorf("%w: output path is required", ErrInvalidBundle)
	}
	raw, resolved, err := s.buildExportTheme(id, opts)
	if err != nil {
		return ExportReport{}, err
	}
	jsonBytes, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return ExportReport{}, fmt.Errorf("marshal theme.json: %w", err)
	}

	entries, rep := s.collectExportEntries(ctx, id, raw, resolved, append(jsonBytes, '\n'))
	if err := writeTarGzAtomic(cleanOut, entries); err != nil {
		return ExportReport{}, err
	}
	if info, statErr := os.Stat(cleanOut); statErr == nil {
		rep.Bytes = info.Size()
	}
	rep.OutputPath = cleanOut
	rep.Raw = opts.Raw
	return rep, nil
}

func (s *Service) collectExportEntries(
	ctx context.Context,
	id string,
	raw RawTheme,
	resolved ResolvedTheme,
	themeJSON []byte,
) ([]bundleEntry, ExportReport) {
	entries := []bundleEntry{{arcPath: "theme.json", data: themeJSON}}
	wps := s.collectExportWallpapers(id)
	logos := s.collectExportLogo(resolved.Fastfetch.Logo)
	fonts := s.collectExportFonts(ctx, resolved.Fonts)
	cursors := s.collectExportCursors(raw.Cursor)

	entries = append(entries, wps...)
	entries = append(entries, logos...)
	entries = append(entries, fonts...)
	entries = append(entries, cursors...)
	slices.SortFunc(entries, func(a, b bundleEntry) int {
		return cmp.Compare(a.arcPath, b.arcPath)
	})

	rep := ExportReport{
		ThemeID:    id,
		Wallpapers: len(wps),
		Logos:      len(logos),
		Fonts:      len(fonts),
		Cursors:    len(cursors),
	}
	return entries, rep
}

func (s *Service) buildExportTheme(id string, opts ExportOptions) (RawTheme, ResolvedTheme, error) {
	resolved, err := s.Load(id)
	if err != nil {
		return RawTheme{}, ResolvedTheme{}, err
	}
	if opts.Raw {
		allRaw, rawErr := s.loadAllRaw()
		if rawErr != nil {
			return RawTheme{}, ResolvedTheme{}, rawErr
		}
		raw, ok := allRaw.themes[id]
		if !ok {
			return RawTheme{}, ResolvedTheme{}, fmt.Errorf("%w: %q", ErrNotFound, id)
		}
		raw.ID = id
		return raw, resolved, nil
	}

	raw := resolvedToRawTheme(resolved)
	if opts.ClockOverride != nil {
		raw.Clock = mergeClockConfig(raw.Clock, opts.ClockOverride)
	}
	if opts.AnimOverride != nil {
		raw.Anim = mergeAnimConfig(raw.Anim, opts.AnimOverride)
	}
	st := s.LoadState()
	if wp := st.Wallpapers[id]; wp != "" && pathExists(wp) {
		raw.DefaultWallpaper = filepath.Base(wp)
	}
	return raw, resolved, nil
}

func resolvedToRawTheme(r ResolvedTheme) RawTheme {
	ord := r.Order
	rad := r.UI.Radius
	bw := r.UI.BorderWidth
	glow := r.UI.GlowIntensity
	sz := r.Fonts.Size
	clk := r.Clock
	animCfg := resolveAnimConfig(&r.Anim)
	var oddities *bool
	if r.Oddities {
		oddities = &r.Oddities
	}
	return RawTheme{
		ID:               r.ID,
		Order:            &ord,
		Short:            r.Short,
		Label:            r.Label,
		Variant:          r.Variant,
		IconGlyph:        r.IconGlyph,
		DefaultWallpaper: r.DefaultWallpaper,
		Fastfetch:        exportFastfetch(r.Fastfetch),
		Cursor:           r.Cursor,
		CursorSize:       r.CursorSize,
		IconThemes:       slices.Clone(r.IconThemes),
		Colors:           paletteToMap(r.Colors),
		ANSI:             slices.Clone(r.ANSI),
		Clock:            &clk,
		Reading:          r.Reading,
		Oddities:         oddities,
		UI: &UIConfig{
			Radius:        &rad,
			BorderWidth:   &bw,
			GlowIntensity: &glow,
			Layout:        r.UI.Layout,
			Launcher:      r.UI.Launcher,
		},
		Anim: &animCfg,
		Fonts: &FontConfig{
			UI:       r.Fonts.UI,
			Mono:     r.Fonts.Mono,
			CJK:      r.Fonts.CJK,
			Size:     &sz,
			Fallback: slices.Clone(r.Fonts.Fallback),
			Packages: slices.Clone(r.Fonts.Packages),
		},
	}
}

func paletteToMap(p Palette) map[string]string {
	return map[string]string{
		"bg0":        p.BG0,
		"bg1":        p.BG1,
		"bg2":        p.BG2,
		"border_in":  p.BorderIn,
		"fg0":        p.FG0,
		"fg1":        p.FG1,
		"muted":      p.Muted,
		"accent1":    p.Accent1,
		"accent2":    p.Accent2,
		"accent1_fg": p.Accent1FG,
		"ok":         p.OK,
		"warn":       p.Warn,
		"err":        p.Err,
		"info":       p.Info,
		"purple":     p.Purple,
	}
}

func (s *Service) collectExportWallpapers(id string) []bundleEntry {
	files, err := s.listThemeWallpapers(id)
	if err != nil {
		return nil
	}
	out := make([]bundleEntry, 0, len(files))
	for _, p := range files {
		out = append(out, bundleEntry{
			arcPath: "wallpapers/" + filepath.Base(p),
			srcPath: p,
		})
	}
	return out
}

// collectExportLogo includes a built-in logo too, so the bundle keeps its icon on a
// kaiki whose built-in logos differ.
func (s *Service) collectExportLogo(name string) []bundleEntry {
	if name == "" {
		return nil
	}
	raw, err := readThemeLogo(s.deps.DataDir, name)
	if err != nil {
		return nil
	}
	return []bundleEntry{{arcPath: "logos/" + name, data: raw}}
}

func (s *Service) collectExportFonts(ctx context.Context, fonts ResolvedFonts) []bundleEntry {
	if s.deps.UserFontsDir == "" {
		return nil
	}
	_, fileMeta := s.scanFontconfig(ctx)
	managed, err := s.scanManagedFontFiles(fileMeta)
	if err != nil || len(managed) == 0 {
		return nil
	}
	var out []bundleEntry
	for _, mf := range managed {
		if mf.Family == "" || matchesResolvedFont(mf.Family, fonts) {
			out = append(out, bundleEntry{
				arcPath: "fonts/" + mf.Name,
				srcPath: mf.Path,
			})
		}
	}
	return out
}

func matchesResolvedFont(fam string, f ResolvedFonts) bool {
	return strings.EqualFold(fam, f.UI) ||
		strings.EqualFold(fam, f.Mono) ||
		strings.EqualFold(fam, f.CJK)
}

func (s *Service) collectExportCursors(cursor string) []bundleEntry {
	if s.deps.HomeDir == "" || !isSafeFilename(cursor) {
		return nil
	}
	cursorDir := filepath.Join(s.deps.HomeDir, ".local", "share", "icons", cursor)
	if !pathExists(filepath.Join(cursorDir, "index.theme")) {
		return nil
	}
	var out []bundleEntry
	_ = filepath.WalkDir(cursorDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(cursorDir, path)
		if relErr != nil {
			return nil
		}
		out = append(out, bundleEntry{
			arcPath: filepath.ToSlash(filepath.Join("cursors", cursor, rel)),
			srcPath: path,
		})
		return nil
	})
	return out
}

func writeTarGzAtomic(outPath string, entries []bundleEntry) error {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create export dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".kaiki-export-*.tar.gz.tmp")
	if err != nil {
		return fmt.Errorf("create temp archive: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := writeTarGzStream(tmp, entries); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close export archive: %w", err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		return fmt.Errorf("finalize export archive: %w", err)
	}
	cleanup = false
	return nil
}

func writeTarGzStream(w io.Writer, entries []bundleEntry) error {
	gw := gzip.NewWriter(w)
	tw := tar.NewWriter(gw)
	fixedTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, e := range entries {
		if err := writeOneTarEntry(tw, e, fixedTime); err != nil {
			_ = tw.Close()
			_ = gw.Close()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gw.Close()
		return fmt.Errorf("close tar writer: %w", err)
	}
	if err := gw.Close(); err != nil {
		return fmt.Errorf("close gzip writer: %w", err)
	}
	return nil
}

func writeOneTarEntry(tw *tar.Writer, e bundleEntry, modTime time.Time) error {
	if e.data != nil {
		hdr := &tar.Header{
			Name:    e.arcPath,
			Mode:    0o644,
			Size:    int64(len(e.data)),
			ModTime: modTime,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return fmt.Errorf("write tar header %s: %w", e.arcPath, err)
		}
		if _, err := tw.Write(e.data); err != nil {
			return fmt.Errorf("write tar body %s: %w", e.arcPath, err)
		}
		return nil
	}

	f, err := os.Open(filepath.Clean(e.srcPath))
	if err != nil {
		return fmt.Errorf("open asset %s: %w", e.srcPath, err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat asset %s: %w", e.srcPath, err)
	}
	hdr := &tar.Header{
		Name:    e.arcPath,
		Mode:    0o644,
		Size:    info.Size(),
		ModTime: modTime,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("write tar header %s: %w", e.arcPath, err)
	}
	if _, err := io.Copy(tw, f); err != nil {
		return fmt.Errorf("copy tar asset %s: %w", e.arcPath, err)
	}
	return nil
}
