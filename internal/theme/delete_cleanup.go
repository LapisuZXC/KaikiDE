package theme

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type bundleManifest struct {
	ThemeID string `json:"theme_id"`
	// Wallpapers tells the ones that came with a user copy of a built-in theme
	// from the built-in's own in the same directory.
	Wallpapers []string `json:"wallpapers,omitempty"`
	// Emblems were installed by versions before 0.3. Nothing shows them, so
	// none are added; those listed still go with their theme.
	Emblems []string `json:"emblems,omitempty"`
	Logos   []string `json:"logos,omitempty"`
	Fonts   []string `json:"fonts,omitempty"`
	Cursors []string `json:"cursors,omitempty"`
}

type siblingAssetRefs struct {
	emblems map[string]bool
	logos   map[string]bool
	fonts   map[string]bool
	cursors map[string]bool
}

func (m bundleManifest) empty() bool {
	return len(m.Wallpapers) == 0 && len(m.Emblems) == 0 && len(m.Logos) == 0 && len(m.Fonts) == 0 && len(m.Cursors) == 0
}

func (s *Service) manifestPath(themeID string) string {
	if s.deps.DataDir == "" {
		return ""
	}
	return filepath.Join(s.deps.DataDir, "manifests", themeID+".json")
}

func (s *Service) loadBundleManifest(themeID string) bundleManifest {
	p := s.manifestPath(themeID)
	if p == "" {
		return bundleManifest{}
	}
	raw, err := os.ReadFile(filepath.Clean(p))
	if err != nil {
		return bundleManifest{}
	}
	var m bundleManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return bundleManifest{}
	}
	return m
}

func (s *Service) saveBundleManifest(m bundleManifest) error {
	p := s.manifestPath(m.ThemeID)
	if p == "" || m.empty() {
		return nil
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal bundle manifest: %w", err)
	}
	return writeFileAtomic(p, append(raw, '\n'))
}

func (p deletePlan) hasDeletables() bool {
	return p.hasThemeFile ||
		p.wpDir != "" ||
		p.hasState ||
		p.hasFontOverride ||
		p.hasUIOverride ||
		p.manifestFile != "" ||
		p.hasOwnedAssets()
}

func (p deletePlan) hasOwnedAssets() bool {
	return len(p.emblems) > 0 ||
		len(p.logos) > 0 ||
		len(p.fonts) > 0 ||
		len(p.cursors) > 0 ||
		len(p.artifactDirs) > 0 ||
		len(p.artifactFiles) > 0
}

func (s *Service) populateOwnedAssetCleanup(id string, plan *deletePlan) {
	mPath := s.manifestPath(id)
	if pathExists(mPath) {
		plan.manifestFile = mPath
	}
	manifest := s.loadBundleManifest(id)
	if manifest.empty() {
		return
	}
	refs := s.collectSiblingAssetRefs(id)
	plan.emblems = filterUnsharedFiles(filepath.Join(s.deps.DataDir, "emblems"), manifest.Emblems, refs.emblems, s.deps.DataDir != "")
	plan.logos = filterUnsharedFiles(filepath.Join(s.deps.DataDir, "logos"), manifest.Logos, refs.logos, s.deps.DataDir != "")
	plan.fonts = filterUnsharedFiles(s.deps.UserFontsDir, manifest.Fonts, refs.fonts, s.deps.UserFontsDir != "")
	plan.fonts = s.dropFontsInUse(id, plan.fonts)
	s.populateCursorCleanup(manifest.Cursors, refs.cursors, plan)
}

// dropFontsInUse takes out of the planned font files those whose family another
// theme names, in its own file or through fonts.json, when no file that stays
// has that family. A font file kept this way is an imported font like any other
// in the hub. Without fontconfig's tools the family of a file is not known, and
// the file goes.
func (s *Service) dropFontsInUse(id string, files []string) []string {
	if len(files) == 0 {
		return nil
	}
	used := s.fontFamiliesOfOthers(id)
	_, installed := s.scanFontconfig(context.Background())
	for file, meta := range installed {
		if !slices.Contains(files, file) {
			delete(used, strings.ToLower(meta.family))
		}
	}
	return slices.DeleteFunc(files, func(file string) bool {
		family := s.queryFontFileMeta(context.Background(), file).family
		return family != "" && used[strings.ToLower(family)]
	})
}

// fontFamiliesOfOthers returns, in lower case, the font families of every theme
// but excludedID. The entries of fonts.json are read by themselves too: one can
// belong to a theme whose file does not load right now.
func (s *Service) fontFamiliesOfOthers(excludedID string) map[string]bool {
	used := make(map[string]bool)
	add := func(families ...string) {
		for _, f := range families {
			used[strings.ToLower(f)] = true
		}
	}
	all, _ := s.loadAllRaw()
	for id := range all.themes {
		if id == excludedID {
			continue
		}
		if t, err := all.resolve(id); err == nil {
			add(t.Fonts.UI, t.Fonts.Mono, t.Fonts.CJK)
			add(t.Fonts.Fallback...)
		}
	}
	store, _ := s.loadFontsStore()
	for id, ov := range store.Themes {
		if id != excludedID {
			add(ov.UI, ov.Mono, ov.CJK)
			add(ov.Fallback...)
		}
	}
	return used
}

// populateCursorCleanup plans the removal of the cursor themes a bundle
// brought, unless another theme uses them, with the previews the settings
// hub rendered of them.
func (s *Service) populateCursorCleanup(owned []string, shared map[string]bool, plan *deletePlan) {
	if s.deps.HomeDir == "" {
		return
	}
	iconsRoot := filepath.Join(s.deps.HomeDir, ".local", "share", "icons")
	for _, cur := range owned {
		if !isSafeFilename(cur) || shared[cur] {
			continue
		}
		if cand := filepath.Join(iconsRoot, cur); pathExists(cand) {
			plan.cursors = append(plan.cursors, cand)
		}
		if previews := filepath.Join(s.cursorPreviewDir(), cur); s.deps.CacheDir != "" && pathExists(previews) {
			plan.artifactDirs = append(plan.artifactDirs, previews)
		}
	}
}

func filterUnsharedFiles(dir string, owned []string, shared map[string]bool, enabled bool) []string {
	if !enabled || len(owned) == 0 {
		return nil
	}
	var out []string
	for _, name := range owned {
		if !isSafeFilename(name) || shared[name] {
			continue
		}
		cand := filepath.Join(dir, name)
		if pathExists(cand) {
			out = append(out, cand)
		}
	}
	return out
}

func (s *Service) populateThemeArtifactsCleanup(id string, plan *deletePlan) {
	if s.deps.HomeDir != "" {
		gtkDir := filepath.Join(s.deps.HomeDir, ".local", "share", "themes", "kaiki-"+id)
		if pathExists(gtkDir) {
			plan.artifactDirs = append(plan.artifactDirs, gtkDir)
		}
	}
	if s.deps.ConfigDir != "" {
		for _, qt := range []string{"qt5ct", "qt6ct"} {
			qtCol := filepath.Join(s.deps.ConfigDir, qt, "colors", "kaiki-"+id+".conf")
			if pathExists(qtCol) {
				plan.artifactFiles = append(plan.artifactFiles, qtCol)
			}
		}
	}
}

func (s *Service) collectSiblingAssetRefs(excludedID string) siblingAssetRefs {
	refs := siblingAssetRefs{
		emblems: make(map[string]bool),
		logos:   make(map[string]bool),
		fonts:   make(map[string]bool),
		cursors: make(map[string]bool),
	}
	// On an error there is nothing to go through; the manifests below still count.
	all, _ := s.loadAllRaw()
	for otherID, rt := range all.themes {
		if otherID != excludedID {
			refs.addTheme(rt)
		}
	}
	for _, cur := range s.uiOverrideCursors(excludedID) {
		refs.cursors[cur] = true
	}
	s.addSiblingManifestRefs(excludedID, &refs)
	return refs
}

func (refs siblingAssetRefs) addTheme(rt RawTheme) {
	// Trimmed as the loader trims it, or a spaced name would not protect the file.
	if rt.Fastfetch != nil && strings.TrimSpace(rt.Fastfetch.Logo) != "" {
		refs.logos[strings.TrimSpace(rt.Fastfetch.Logo)] = true
	}
	if rt.Cursor != "" {
		refs.cursors[rt.Cursor] = true
	}
}

func (refs siblingAssetRefs) addManifest(m bundleManifest) {
	for _, list := range []struct {
		names []string
		dst   map[string]bool
	}{
		{m.Emblems, refs.emblems},
		{m.Logos, refs.logos},
		{m.Fonts, refs.fonts},
		{m.Cursors, refs.cursors},
	} {
		for _, name := range list.names {
			list.dst[name] = true
		}
	}
}

func (s *Service) addSiblingManifestRefs(excludedID string, refs *siblingAssetRefs) {
	if s.deps.DataDir == "" {
		return
	}
	entries, err := os.ReadDir(filepath.Join(s.deps.DataDir, "manifests"))
	if err != nil {
		return
	}
	skipName := excludedID + ".json"
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == skipName {
			continue
		}
		refs.addManifest(s.loadBundleManifest(strings.TrimSuffix(e.Name(), ".json")))
	}
}

func (s *Service) removePlanAssetsAndArtifacts(plan deletePlan) error {
	fileLists := [][]string{plan.emblems, plan.logos, plan.fonts, plan.artifactFiles}
	for _, list := range fileLists {
		for _, p := range list {
			if err := removeIfPresent(p, false); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
		}
	}
	if len(plan.fonts) > 0 {
		s.refreshFontCache(context.Background())
	}
	dirLists := [][]string{plan.cursors, plan.artifactDirs}
	for _, list := range dirLists {
		for _, p := range list {
			if err := removeIfPresent(p, true); err != nil {
				return fmt.Errorf("remove %s: %w", p, err)
			}
		}
	}
	return removeIfPresent(plan.manifestFile, false)
}
