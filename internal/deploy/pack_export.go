package deploy

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ExportPack packages portable KaikiDE modules into a directory or .tar.gz archive, excluding local.json.
func (s *Service) ExportPack(_ context.Context, opts PackExportOptions) (PackExportReport, error) {
	if s.deps.HomeDir == "" || s.deps.ConfigDir == "" {
		return PackExportReport{}, ErrInvalidHome
	}
	absOut, err := resolveExportOutputPath(opts.Output)
	if err != nil {
		return PackExportReport{}, err
	}
	modules, err := ParsePackModules(opts.Modules)
	if err != nil {
		return PackExportReport{}, err
	}

	name := resolveExportPackName(opts.Name, absOut)
	modules, entries, err := s.collectExportModuleEntries(modules, name, opts.Description)
	if err != nil {
		return PackExportReport{}, err
	}

	archive := isPackArchivePath(absOut)
	if writeErr := writePackOutput(absOut, archive, entries); writeErr != nil {
		return PackExportReport{}, writeErr
	}
	return buildPackExportReport(absOut, name, archive, modules, entries), nil
}

func resolveExportOutputPath(raw string) (string, error) {
	trimmedOut := strings.TrimSpace(raw)
	if trimmedOut == "" {
		return "", fmt.Errorf("%w: empty output path", ErrInvalidPack)
	}
	absOut, err := filepath.Abs(trimmedOut)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	return absOut, nil
}

func resolveExportPackName(explicit, absOut string) string {
	name := strings.TrimSpace(explicit)
	if name == "" {
		name = stripPackArchiveExt(filepath.Base(absOut))
	}
	if name == "" || name == "." || name == "/" {
		return "kaiki-pack"
	}
	return name
}

func writePackOutput(absOut string, archive bool, entries []packExportEntry) error {
	if archive {
		return writePackArchive(absOut, entries)
	}
	return writePackDirectory(absOut, entries)
}

func buildPackExportReport(absOut, name string, archive bool, modules []string, entries []packExportEntry) PackExportReport {
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.relPath
	}
	slices.Sort(paths)
	var notes []string
	if !archive {
		// What stands in the folder beside the export is the user's to delete.
		if _, err := packPlugins(absOut); err != nil {
			notes = append(notes, fmt.Sprintf("the pack does not apply as it is: %v", err))
		}
		notes = append(notes, strangePluginFiles(absOut, paths)...)
	}
	return PackExportReport{
		Notes:   notes,
		Output:  absOut,
		Name:    name,
		Archive: archive,
		Modules: modules,
		Files:   len(entries),
		Paths:   paths,
	}
}

// collectExportModuleEntries gathers the files of each module and writes the
// manifest last, because plugins and the AUR package list decide its version:
// only a version 2 pack carries them, and an export without either stays
// version 1 so an older KaikiDE can still apply it. The plugins module is listed only when
// there is a plugin to export.
func (s *Service) collectExportModuleEntries(modules []string, name, desc string) ([]string, []packExportEntry, error) {
	var entries []packExportEntry
	version := 1
	kept := make([]string, 0, len(modules))
	for _, mod := range modules {
		switch mod {
		case PackModuleThemes:
			entries = append(entries, s.exportThemesEntries()...)
		case PackModuleWM:
			entries = append(entries, s.exportWMEntries()...)
		case PackModuleApps:
			entries = append(entries, s.exportAppsEntries()...)
		case PackModulePackages:
			entries = appendIfFileExists(entries, "packages/pkg_user.lst", filepath.Join(s.deps.ConfigDir, "kaiki", "pkg_user.lst"))
			if aur := s.exportAURList(); aur != nil {
				entries = append(entries, packExportEntry{relPath: pkgAURListRel, data: aur})
				version = 2
			}
		case PackModulePlugins:
			plugins := s.exportPluginEntries()
			if len(plugins) == 0 {
				continue
			}
			entries = append(entries, plugins...)
			version = 2
		}
		kept = append(kept, mod)
	}
	manifest := defaultPackManifest(name, desc, kept)
	manifest.Version = version
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("marshal pack.json: %w", err)
	}
	return kept, append([]packExportEntry{{relPath: "pack.json", data: append(manifestBytes, '\n')}}, entries...), nil
}

func (s *Service) exportThemesEntries() []packExportEntry {
	var entries []packExportEntry
	cursors := make(map[string]bool)

	themeFiles := collectFlatExportFiles(filepath.Join(s.deps.ConfigDir, "kaiki", "themes"), "themes", ".json", "fonts.json")
	for _, tf := range themeFiles {
		entries = append(entries, tf)
		recordThemeCursor(tf.data, cursors)
	}

	// ui.json itself travels with the wm module; the cursor themes its entries
	// select are theme assets, like the ones the theme files name.
	if raw, err := os.ReadFile(filepath.Join(s.deps.ConfigDir, "kaiki", "ui.json")); err == nil {
		recordUICursors(raw, cursors)
	}

	entries = appendIfFileExists(entries, "themes/fonts.json", filepath.Join(s.deps.ConfigDir, "kaiki", "fonts.json"))
	entries = appendIfFileExists(entries, "themes/theme.json", filepath.Join(s.deps.ConfigDir, "kaiki", "theme.json"))
	entries = append(entries, collectRecursiveExportFiles(filepath.Join(s.dataDir(), "wallpapers"), "themes/wallpapers")...)
	entries = append(entries, collectFlatExportFiles(filepath.Join(s.dataDir(), "emblems"), "themes/emblems", "", "")...)
	entries = append(entries, collectFlatExportFiles(filepath.Join(s.dataDir(), "logos"), "themes/logos", ".png", "")...)
	entries = append(entries, collectRecursiveExportFiles(filepath.Join(s.userShareDir(), "fonts", "kaiki"), "themes/fonts")...)
	return append(entries, s.exportReferencedCursors(cursors)...)
}

func recordThemeCursor(themeJSON []byte, out map[string]bool) {
	var meta struct {
		Cursor string `json:"cursor"`
	}
	if json.Unmarshal(themeJSON, &meta) != nil {
		return
	}
	if cur := strings.TrimSpace(meta.Cursor); cur != "" {
		out[cur] = true
	}
}

func recordUICursors(uiJSON []byte, out map[string]bool) {
	var store struct {
		Themes map[string]json.RawMessage `json:"themes"`
	}
	if json.Unmarshal(uiJSON, &store) != nil {
		return
	}
	for _, entry := range store.Themes {
		recordThemeCursor(entry, out)
	}
}

func (s *Service) exportReferencedCursors(cursors map[string]bool) []packExportEntry {
	cursorNames := make([]string, 0, len(cursors))
	for c := range cursors {
		cursorNames = append(cursorNames, c)
	}
	slices.Sort(cursorNames)

	var entries []packExportEntry
	for _, cursorName := range cursorNames {
		if strings.ContainsAny(cursorName, "/\\") || cursorName == "." || cursorName == ".." {
			continue
		}
		cursorDir := filepath.Join(s.userShareDir(), "icons", cursorName)
		if info, err := os.Stat(filepath.Join(cursorDir, "cursors")); err == nil && info.IsDir() {
			entries = append(entries, collectRecursiveExportFiles(cursorDir, "themes/cursors/"+cursorName)...)
		}
	}
	return entries
}

func (s *Service) exportWMEntries() []packExportEntry {
	specs := []struct {
		rel string
		src string
	}{
		{"wm/hypr/user.lua", filepath.Join(s.deps.ConfigDir, "hypr", "user.lua")},
		{"wm/waybar/config.jsonc", filepath.Join(s.deps.ConfigDir, "waybar", "config.jsonc")},
		{"wm/waybar/style.css", filepath.Join(s.deps.ConfigDir, "waybar", "style.css")},
		{"wm/anim.json", filepath.Join(s.deps.ConfigDir, "kaiki", "anim.json")},
		{"wm/overlay.json", filepath.Join(s.deps.ConfigDir, "kaiki", "overlay.json")},
		{"wm/ui.json", filepath.Join(s.deps.ConfigDir, "kaiki", "ui.json")},
		{"wm/desktop.json", filepath.Join(s.deps.ConfigDir, "kaiki", "desktop.json")},
		{"wm/launcher.json", filepath.Join(s.deps.ConfigDir, "kaiki", "launcher.json")},
		{"wm/notifications.json", filepath.Join(s.deps.ConfigDir, "kaiki", "notifications.json")},
		{"wm/sounds.json", filepath.Join(s.deps.ConfigDir, "kaiki", "sounds.json")},
		{"wm/hypridle.conf", s.hypridlePath()},
	}
	var entries []packExportEntry
	for _, sp := range specs {
		entries = appendIfFileExists(entries, sp.rel, sp.src)
	}
	return entries
}

func (s *Service) exportAppsEntries() []packExportEntry {
	entries := collectFlatExportFiles(filepath.Join(s.deps.ConfigDir, "kaiki", "templates"), "apps/templates", ".tmpl", "")
	return appendIfFileExists(entries, "apps/targets.json", filepath.Join(s.deps.ConfigDir, "kaiki", "targets.json"))
}

func appendIfFileExists(entries []packExportEntry, rel, src string) []packExportEntry {
	info, err := os.Stat(filepath.Clean(src))
	if err != nil || info.IsDir() {
		return entries
	}
	raw, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return entries
	}
	return append(entries, packExportEntry{relPath: rel, data: raw})
}

func collectFlatExportFiles(srcDir, relPrefix, reqExt, skipName string) []packExportEntry {
	items, err := os.ReadDir(filepath.Clean(srcDir))
	if err != nil {
		return nil
	}
	var entries []packExportEntry
	for _, it := range items {
		name := it.Name()
		if it.IsDir() || strings.HasPrefix(name, ".") || name == skipName {
			continue
		}
		if reqExt != "" && filepath.Ext(name) != reqExt {
			continue
		}
		entries = appendIfFileExists(entries, relPrefix+"/"+name, filepath.Join(srcDir, name))
	}
	return entries
}

func collectRecursiveExportFiles(srcDir, relPrefix string) []packExportEntry {
	items, err := os.ReadDir(filepath.Clean(srcDir))
	if err != nil {
		return nil
	}
	var entries []packExportEntry
	for _, it := range items {
		name := it.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(srcDir, name)
		rel := relPrefix + "/" + name
		if it.IsDir() {
			entries = append(entries, collectRecursiveExportFiles(full, rel)...)
			continue
		}
		entries = appendIfFileExists(entries, rel, full)
	}
	return entries
}
