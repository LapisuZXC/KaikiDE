package theme

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
	"github.com/LapisuZXC/KaikiDE/internal/platform/jsonkeep"
)

const maxFontFileBytes int64 = 64 << 20

// ErrInvalidFont reports an invalid font file or font operation argument.
var ErrInvalidFont = errors.New("invalid font")

// ErrInvalidFontsStore reports a fonts.json that does not parse.
var ErrInvalidFontsStore = errors.New("invalid fonts store")

// FontFamilyInfo describes an installed font family available to themes.
type FontFamilyInfo struct {
	Family  string `json:"family"`
	Mono    bool   `json:"mono"`
	Managed bool   `json:"managed"`
}

// ManagedFontFile describes a user-imported font file in the managed Kaiki fonts directory.
type ManagedFontFile struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Family string `json:"family,omitempty"`
	Mono   bool   `json:"mono"`
	SizeKB int64  `json:"size_kb"`
}

// FontsCatalog holds the active theme font selection and available font families/files.
type FontsCatalog struct {
	ThemeID     string        `json:"theme_id"`
	Active      ResolvedFonts `json:"active"`
	HasOverride bool          `json:"has_override"`
	// Sources names the layer each field of Active comes from.
	Sources  origin.Sources    `json:"sources,omitempty"`
	Families []FontFamilyInfo  `json:"families"`
	Imported []ManagedFontFile `json:"imported"`
	FontsDir string            `json:"fonts_dir"`
	// FileError says why fonts.json is not in effect; Active is then the theme's own.
	FileError string `json:"file_error,omitempty"`
}

// FontsReset names what ApplyFonts returns to the theme's own value.
type FontsReset struct {
	// Theme drops the theme's whole entry; the patch of the same call is ignored.
	Theme bool
	// Fields drops single fields, by their fonts.json names.
	Fields []string
}

// FontImportError describes a single failed font import item.
type FontImportError struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}

// FontImportResult summarizes imported and failed font files.
type FontImportResult struct {
	Imported []ManagedFontFile `json:"imported"`
	Failed   []FontImportError `json:"failed,omitempty"`
}

type fontsOverrideStore struct {
	Themes map[string]FontConfig `json:"themes,omitempty"`
}

type fontMeta struct {
	family string
	mono   bool
}

func (s *Service) loadFontsStore() (fontsOverrideStore, error) {
	if s.deps.FontsFile == "" {
		return fontsOverrideStore{}, nil
	}
	raw, err := os.ReadFile(filepath.Clean(s.deps.FontsFile))
	if errors.Is(err, os.ErrNotExist) {
		return fontsOverrideStore{}, nil
	}
	if err != nil {
		return fontsOverrideStore{}, fmt.Errorf("read fonts store: %w", err)
	}
	// The file holds the overrides of every theme. Reading a broken one as
	// empty would let the next save replace them all with a single entry, so
	// it is an error and the file stays as the user left it.
	var st fontsOverrideStore
	if err := json.Unmarshal(raw, &st); err != nil {
		return fontsOverrideStore{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidFontsStore, s.deps.FontsFile, err)
	}
	return st, nil
}

func (s *Service) saveFontsStore(st fontsOverrideStore) error {
	if s.deps.FontsFile == "" {
		return nil
	}
	was, err := os.ReadFile(filepath.Clean(s.deps.FontsFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read fonts store: %w", err)
	}
	raw, err := jsonkeep.Marshal[fontsOverrideStore](was, st)
	if err != nil {
		return fmt.Errorf("fonts store: %w", err)
	}
	return writeFileAtomic(s.deps.FontsFile, raw)
}

// loadFontOverride treats a store it cannot read as "no override": a theme must
// still load and apply with its own fonts. The error surfaces where the store
// is written (ApplyFonts).
func (s *Service) loadFontOverride(themeID string) (FontConfig, bool) {
	st, err := s.loadFontsStore()
	if err != nil || len(st.Themes) == 0 {
		return FontConfig{}, false
	}
	ov, ok := st.Themes[themeID]
	return ov, ok
}

// fontOverrideFields lists the fields ov replaces. applyFontOverride and
// fontSources both read it, so the layer a font is reported from is the one
// the merge used.
func fontOverrideFields(ov FontConfig) map[string]bool {
	set := map[string]bool{}
	if ov.UI != "" {
		set["ui"] = true
	}
	if ov.Mono != "" {
		set["mono"] = true
	}
	if ov.CJK != "" {
		set["cjk"] = true
	}
	if ov.Size != nil && *ov.Size >= 6 && *ov.Size <= 32 {
		set["size"] = true
	}
	if len(ov.Fallback) > 0 {
		set["fallback"] = true
	}
	return set
}

func applyFontOverride(base ResolvedFonts, ov FontConfig) ResolvedFonts {
	set := fontOverrideFields(ov)
	if set["ui"] {
		base.UI = ov.UI
	}
	if set["mono"] {
		base.Mono = ov.Mono
	}
	if set["cjk"] {
		base.CJK = ov.CJK
	}
	if set["size"] {
		base.Size = *ov.Size
	}
	if set["fallback"] {
		base.Fallback = slices.Clone(ov.Fallback)
	}
	return base
}

// ListFonts returns the active theme font configuration alongside discovered and imported fonts.
func (s *Service) ListFonts(ctx context.Context) (FontsCatalog, error) {
	id, err := s.CurrentID()
	if err != nil {
		return FontsCatalog{}, err
	}
	resolved, err := s.Load(id)
	if err != nil {
		return FontsCatalog{}, err
	}
	ov, hasOv := s.loadFontOverride(id)
	sources, err := s.fontSources(id, ov)
	if err != nil {
		return FontsCatalog{}, err
	}
	families, fileMeta := s.scanFontconfig(ctx)
	imported, err := s.scanManagedFontFiles(fileMeta)
	if err != nil {
		return FontsCatalog{}, err
	}
	families = ensureActiveFamilies(families, resolved.Fonts)
	var fileError string
	if _, storeErr := s.loadFontsStore(); storeErr != nil {
		fileError = storeErr.Error()
	}
	return FontsCatalog{
		FileError:   fileError,
		ThemeID:     id,
		Active:      resolved.Fonts,
		HasOverride: hasOv,
		Sources:     sources,
		Families:    families,
		Imported:    imported,
		FontsDir:    s.deps.UserFontsDir,
	}, nil
}

// ApplyFonts saves per-theme font overrides (or resets them) and re-renders active font targets.
func (s *Service) ApplyFonts(ctx context.Context, themeID string, patch FontConfig, reset FontsReset) (FontsCatalog, error) {
	activeID, err := s.CurrentID()
	if err != nil {
		return FontsCatalog{}, err
	}
	if strings.TrimSpace(themeID) == "" {
		themeID = activeID
	}
	if _, loadErr := s.Load(themeID); loadErr != nil {
		return FontsCatalog{}, loadErr
	}
	if err := s.updateThemeFontStore(themeID, patch, reset); err != nil {
		return FontsCatalog{}, err
	}
	if themeID == activeID {
		resolved, loadErr := s.Load(activeID)
		if loadErr != nil {
			return FontsCatalog{}, loadErr
		}
		if err := s.applyFontTargets(ctx, resolved); err != nil {
			return FontsCatalog{}, err
		}
	}
	return s.ListFonts(ctx)
}

func (s *Service) updateThemeFontStore(themeID string, patch FontConfig, reset FontsReset) error {
	unlock, err := dirlock.Lock(s.deps.FontsFile)
	if err != nil {
		return err
	}
	defer unlock()
	store, err := s.loadFontsStore()
	if err != nil {
		return err
	}
	if store.Themes == nil {
		store.Themes = make(map[string]FontConfig)
	}
	if reset.Theme {
		delete(store.Themes, themeID)
		return s.saveFontsStore(store)
	}
	if err := validateFontConfig(themeID, &patch); err != nil {
		return err
	}
	cur := store.Themes[themeID]
	merged := *mergeFontConfig(&cur, &patch)
	for _, f := range reset.Fields {
		if err := merged.drop(f); err != nil {
			return err
		}
	}
	store.Themes[themeID] = merged
	if len(reset.Fields) > 0 && merged.empty() {
		delete(store.Themes, themeID)
	}
	return s.saveFontsStore(store)
}

// drop clears one field by its fonts.json name.
func (c *FontConfig) drop(field string) error {
	switch field {
	case "ui":
		c.UI = ""
	case "mono":
		c.Mono = ""
	case "cjk":
		c.CJK = ""
	case "size":
		c.Size = nil
	default:
		return fmt.Errorf("%w: unknown field %q (one of ui, mono, cjk, size)", ErrInvalidFont, field)
	}
	return nil
}

func (c *FontConfig) empty() bool {
	return c.UI == "" && c.Mono == "" && c.CJK == "" && c.Size == nil && len(c.Fallback) == 0
}

// ImportFonts validates and copies local font files into UserFontsDir, refreshing fontconfig cache.
func (s *Service) ImportFonts(ctx context.Context, paths []string) (FontImportResult, error) {
	if s.deps.UserFontsDir == "" {
		return FontImportResult{}, fmt.Errorf("%w: user fonts directory is not configured", ErrInvalidFont)
	}
	if len(paths) == 0 {
		return FontImportResult{}, fmt.Errorf("%w: at least one font path is required", ErrInvalidFont)
	}
	if err := os.MkdirAll(s.deps.UserFontsDir, 0o750); err != nil {
		return FontImportResult{}, fmt.Errorf("create fonts dir: %w", err)
	}
	res := FontImportResult{Imported: []ManagedFontFile{}}
	for _, src := range paths {
		item, err := s.importOneFontFile(src)
		if err != nil {
			res.Failed = append(res.Failed, FontImportError{Source: src, Error: err.Error()})
			continue
		}
		res.Imported = append(res.Imported, item)
	}
	if len(res.Imported) > 0 {
		s.refreshFontCache(ctx)
		for i := range res.Imported {
			meta := s.queryFontFileMeta(ctx, res.Imported[i].Path)
			res.Imported[i].Family = meta.family
			res.Imported[i].Mono = meta.mono
		}
	}
	return res, nil
}

func (s *Service) importOneFontFile(src string) (ManagedFontFile, error) {
	info, base, cleanSrc, err := validateSourceFont(src)
	if err != nil {
		return ManagedFontFile{}, err
	}
	dest := filepath.Join(s.deps.UserFontsDir, base)
	if err := copyFileAtomic(cleanSrc, dest); err != nil {
		return ManagedFontFile{}, fmt.Errorf("copy font %s: %w", base, err)
	}
	return ManagedFontFile{
		Name:   base,
		Path:   dest,
		SizeKB: max(1, (info.Size()+1023)/1024),
	}, nil
}

func validateSourceFont(src string) (os.FileInfo, string, string, error) {
	cleanSrc := filepath.Clean(strings.TrimSpace(src))
	if cleanSrc == "" || cleanSrc == "." {
		return nil, "", "", fmt.Errorf("%w: empty font path", ErrInvalidFont)
	}
	info, err := os.Stat(cleanSrc)
	if err != nil {
		return nil, "", "", fmt.Errorf("%w: stat %s: %w", ErrNotFound, cleanSrc, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxFontFileBytes {
		return nil, "", "", fmt.Errorf("%w: %s is not a valid sized regular file", ErrInvalidFont, cleanSrc)
	}
	base := filepath.Base(cleanSrc)
	if !isSafeFilename(base) || !isFontExt(filepath.Ext(base)) {
		return nil, "", "", fmt.Errorf("%w: unsupported font filename %q", ErrInvalidFont, base)
	}
	if err := validateFontMagic(cleanSrc); err != nil {
		return nil, "", "", err
	}
	return info, base, cleanSrc, nil
}

// DeleteFont removes a managed font file from UserFontsDir and resets stale active theme references.
func (s *Service) DeleteFont(ctx context.Context, name string) (bool, error) {
	if s.deps.UserFontsDir == "" {
		return false, fmt.Errorf("%w: user fonts directory is not configured", ErrInvalidFont)
	}
	if !isSafeFilename(name) || !isFontExt(filepath.Ext(name)) {
		return false, fmt.Errorf("%w: invalid managed font filename %q", ErrInvalidFont, name)
	}
	target := filepath.Join(s.deps.UserFontsDir, name)
	info, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("%w: managed font %q", ErrNotFound, name)
	}
	if err != nil {
		return false, fmt.Errorf("stat font %q: %w", name, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, fmt.Errorf("%w: %q is not a regular managed font file", ErrInvalidFont, name)
	}
	meta := s.queryFontFileMeta(ctx, target)
	if err := os.Remove(target); err != nil {
		return false, fmt.Errorf("remove font %q: %w", name, err)
	}
	s.refreshFontCache(ctx)
	return s.cleanupDeletedFontOverride(ctx, meta.family)
}

func (s *Service) cleanupDeletedFontOverride(ctx context.Context, removedFamily string) (bool, error) {
	if removedFamily == "" {
		return false, nil
	}
	families, _ := s.scanFontconfig(ctx)
	if hasFontFamily(families, removedFamily) {
		return false, nil
	}
	activeID, _ := s.CurrentID()
	activeAffected, err := s.dropFontFamily(removedFamily, activeID)
	if err != nil {
		return false, err
	}
	if activeAffected {
		if resolved, loadErr := s.Load(activeID); loadErr == nil {
			_ = s.applyFontTargets(ctx, resolved)
		}
	}
	return activeAffected, nil
}

// dropFontFamily takes a family that is no longer installed out of fonts.json
// and reports whether the active theme used it.
func (s *Service) dropFontFamily(family, activeID string) (activeAffected bool, err error) {
	unlock, err := dirlock.Lock(s.deps.FontsFile)
	if err != nil {
		return false, err
	}
	defer unlock()
	store, err := s.loadFontsStore()
	if errors.Is(err, ErrInvalidFontsStore) {
		// The font file is already gone. A store that cannot be parsed cannot be
		// pruned without losing its other entries, so it is left for the user to repair.
		return false, nil
	}
	if err != nil || len(store.Themes) == 0 {
		return false, err
	}
	changed, activeAffected := pruneFontStoreFamily(&store, family, activeID)
	if !changed {
		return false, nil
	}
	return activeAffected, s.saveFontsStore(store)
}

func hasFontFamily(families []FontFamilyInfo, name string) bool {
	for _, f := range families {
		if strings.EqualFold(f.Family, name) {
			return true
		}
	}
	return false
}

func pruneFontStoreFamily(store *fontsOverrideStore, family, activeID string) (changed, activeAffected bool) {
	for tid, ov := range store.Themes {
		if !clearRemovedFamily(&ov, family) {
			continue
		}
		changed = true
		if ov.empty() {
			delete(store.Themes, tid)
		} else {
			store.Themes[tid] = ov
		}
		if tid == activeID {
			activeAffected = true
		}
	}
	return changed, activeAffected
}

func clearRemovedFamily(ov *FontConfig, family string) bool {
	cleared := false
	if strings.EqualFold(ov.UI, family) {
		ov.UI = ""
		cleared = true
	}
	if strings.EqualFold(ov.Mono, family) {
		ov.Mono = ""
		cleared = true
	}
	if strings.EqualFold(ov.CJK, family) {
		ov.CJK = ""
		cleared = true
	}
	return cleared
}

func (s *Service) applyFontTargets(ctx context.Context, resolved ResolvedTheme) error {
	env := s.buildTargetEnv(resolved, s.LoadState())
	results := runTargets(ctx, userTargets(env, fontTargets()), resolved, env, false)
	for _, r := range results {
		if r.Status == "failed" {
			return fmt.Errorf("%w: %s: %s", ErrTargetFailed, r.Name, r.Error)
		}
	}
	return nil
}

func fontTargets() []target {
	return []target{
		hyprlockTarget{},
		loginTarget{},
		waybarTarget{},
		swayncTarget{},
		rofiTarget{},
		kittyTarget{},
		gtkTarget{},
		qtTarget{},
		fontconfigTarget{},
		fcitx5Target{},
		obsidianTarget{},
		readersTarget{},
		learnHarnessTarget{},
		telegramRestartTarget{},
	}
}

func (s *Service) scanFontconfig(ctx context.Context) ([]FontFamilyInfo, map[string]fontMeta) {
	fileMap := make(map[string]fontMeta)
	if s.deps.Runner == nil || s.deps.LookPath == nil {
		return nil, fileMap
	}
	if _, err := s.deps.LookPath("fc-list"); err != nil {
		return nil, fileMap
	}
	stdout, _, err := s.deps.Runner.Run(ctx, "fc-list", "--format=%{family[0]}\t%{spacing}\t%{file}\n")
	if err != nil {
		return nil, fileMap
	}
	byKey := make(map[string]FontFamilyInfo)
	for _, line := range strings.Split(stdout, "\n") {
		parseFcListLine(line, s.deps.UserFontsDir, byKey, fileMap)
	}
	out := make([]FontFamilyInfo, 0, len(byKey))
	for _, info := range byKey {
		out = append(out, info)
	}
	slices.SortFunc(out, func(a, b FontFamilyInfo) int {
		return cmp.Compare(strings.ToLower(a.Family), strings.ToLower(b.Family))
	})
	return out, fileMap
}

func parseFcListLine(line, managedDir string, byKey map[string]FontFamilyInfo, fileMap map[string]fontMeta) {
	parts := strings.SplitN(line, "\t", 3)
	if len(parts) < 3 {
		return
	}
	fam := strings.TrimSpace(parts[0])
	file := filepath.Clean(strings.TrimSpace(parts[2]))
	if fam == "" || file == "." {
		return
	}
	spacing, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
	mono := spacing >= 90 || strings.Contains(strings.ToLower(fam), "mono")
	managed := managedDir != "" && isStrictSubpath(filepath.Clean(managedDir), file)
	fileMap[file] = fontMeta{family: fam, mono: mono}

	key := strings.ToLower(fam)
	cur, ok := byKey[key]
	if !ok {
		byKey[key] = FontFamilyInfo{Family: fam, Mono: mono, Managed: managed}
		return
	}
	cur.Mono = cur.Mono || mono
	cur.Managed = cur.Managed || managed
	byKey[key] = cur
}

func (s *Service) scanManagedFontFiles(fileMeta map[string]fontMeta) ([]ManagedFontFile, error) {
	if s.deps.UserFontsDir == "" {
		return []ManagedFontFile{}, nil
	}
	entries, err := os.ReadDir(s.deps.UserFontsDir)
	if errors.Is(err, os.ErrNotExist) {
		return []ManagedFontFile{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read user fonts dir: %w", err)
	}
	out := make([]ManagedFontFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !isFontExt(filepath.Ext(e.Name())) {
			continue
		}
		info, infoErr := e.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			continue
		}
		fullPath := filepath.Join(s.deps.UserFontsDir, e.Name())
		meta := fileMeta[filepath.Clean(fullPath)]
		out = append(out, ManagedFontFile{
			Name:   e.Name(),
			Path:   fullPath,
			Family: meta.family,
			Mono:   meta.mono,
			SizeKB: max(1, (info.Size()+1023)/1024),
		})
	}
	slices.SortFunc(out, func(a, b ManagedFontFile) int {
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out, nil
}

func ensureActiveFamilies(list []FontFamilyInfo, f ResolvedFonts) []FontFamilyInfo {
	seen := make(map[string]bool, len(list))
	for _, item := range list {
		seen[strings.ToLower(item.Family)] = true
	}
	candidates := []struct {
		name string
		mono bool
	}{
		{f.UI, strings.Contains(strings.ToLower(f.UI), "mono")},
		{f.Mono, true},
		{f.CJK, false},
	}
	for _, c := range candidates {
		if c.name == "" || seen[strings.ToLower(c.name)] {
			continue
		}
		seen[strings.ToLower(c.name)] = true
		list = append(list, FontFamilyInfo{Family: c.name, Mono: c.mono})
	}
	slices.SortFunc(list, func(a, b FontFamilyInfo) int {
		return cmp.Compare(strings.ToLower(a.Family), strings.ToLower(b.Family))
	})
	return list
}

func (s *Service) refreshFontCache(ctx context.Context) {
	if s.deps.Runner == nil || s.deps.LookPath == nil || s.deps.UserFontsDir == "" {
		return
	}
	if _, err := s.deps.LookPath("fc-cache"); err == nil {
		_, _, _ = s.deps.Runner.Run(ctx, "fc-cache", "-f", s.deps.UserFontsDir)
	}
}

func (s *Service) queryFontFileMeta(ctx context.Context, path string) fontMeta {
	if s.deps.Runner == nil || s.deps.LookPath == nil {
		return fontMeta{}
	}
	if _, err := s.deps.LookPath("fc-query"); err != nil {
		return fontMeta{}
	}
	stdout, _, err := s.deps.Runner.Run(ctx, "fc-query", "--format=%{family[0]}\t%{spacing}\n", path)
	if err != nil {
		return fontMeta{}
	}
	parts := strings.SplitN(strings.TrimSpace(stdout), "\t", 2)
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		return fontMeta{}
	}
	spacing := 0
	if len(parts) == 2 {
		spacing, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	}
	fam := strings.TrimSpace(parts[0])
	return fontMeta{
		family: fam,
		mono:   spacing >= 90 || strings.Contains(strings.ToLower(fam), "mono"),
	}
}

func isFontExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".ttf", ".otf", ".ttc", ".otc":
		return true
	default:
		return false
	}
}

func validateFontMagic(path string) error {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("open font %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	hdr := make([]byte, 4)
	n, err := io.ReadFull(f, hdr)
	if err != nil || n < 4 {
		return fmt.Errorf("%w: file %s is too short for a font header", ErrInvalidFont, path)
	}
	headers := [][]byte{
		{0x00, 0x01, 0x00, 0x00},
		[]byte("OTTO"),
		[]byte("ttcf"),
		[]byte("true"),
		[]byte("typ1"),
	}
	for _, sig := range headers {
		if bytes.Equal(hdr, sig) {
			return nil
		}
	}
	return fmt.Errorf("%w: unrecognized font signature in %s", ErrInvalidFont, filepath.Base(path))
}

func copyFileAtomic(src, dst string) error {
	data, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return err
	}
	return writeFileAtomic(dst, data)
}
