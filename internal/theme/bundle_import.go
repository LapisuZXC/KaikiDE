package theme

import (
	"archive/tar"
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

	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

const (
	maxBundleEntries    = 2000
	maxBundleBytes      = 512 << 20
	maxBundleSingleFile = 64 << 20
)

type stagedBundleAssets struct {
	wallpapers []string
	logos      []string
	fonts      []string
	cursors    []string // relative paths inside stageRoot/cursors
}

// Import validates and installs a portable theme bundle (.tar.gz/.tgz or unpacked directory).
func (s *Service) Import(ctx context.Context, srcPath string, opts ImportOptions) (ImportReport, error) {
	cleanSrc, isDir, err := s.validateImportSource(srcPath)
	if err != nil {
		return ImportReport{}, err
	}
	stageDir, err := os.MkdirTemp("", "kaiki-theme-import-*")
	if err != nil {
		return ImportReport{}, fmt.Errorf("create staging dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	stageRoot, err := stageBundleSource(cleanSrc, isDir, stageDir)
	if err != nil {
		return ImportReport{}, err
	}
	if isPackRoot(stageRoot) {
		return s.importWallpaperPack(ctx, stageRoot, cleanSrc, opts)
	}
	targetID, raw, assets, err := s.validateStagedBundle(stageRoot, cleanSrc, opts)
	if err != nil {
		return ImportReport{}, err
	}
	return s.commitImportedBundle(ctx, stageRoot, cleanSrc, targetID, raw, assets, opts)
}

func (s *Service) validateImportSource(srcPath string) (cleanSrc string, isDir bool, err error) {
	if s.deps.UserThemesDir == "" {
		return "", false, fmt.Errorf("%w: user themes dir is not configured", ErrInvalidBundle)
	}
	cleanSrc = filepath.Clean(strings.TrimSpace(srcPath))
	if cleanSrc == "" || cleanSrc == "." {
		return "", false, fmt.Errorf("%w: source path is required", ErrInvalidBundle)
	}
	info, statErr := os.Stat(cleanSrc)
	if statErr != nil {
		return "", false, fmt.Errorf("%w: stat %s: %w", ErrNotFound, cleanSrc, statErr)
	}
	return cleanSrc, info.IsDir(), nil
}

func (s *Service) commitImportedBundle(
	ctx context.Context,
	stageRoot, cleanSrc, targetID string,
	raw RawTheme,
	assets stagedBundleAssets,
	opts ImportOptions,
) (ImportReport, error) {
	existing := s.existingThemeCopy(targetID)
	exists := existing != ""
	if exists && !opts.Force {
		if s.isBaseThemeUpdate(targetID, raw) {
			return s.updateBaseTheme(ctx, stageRoot, newImportReport(targetID, cleanSrc, assets, opts), raw, assets)
		}
		same := s.isInstalledTheme(targetID, raw)
		if !same {
			// Of a theme the user has changed, only the wallpapers fit.
			assets = stagedBundleAssets{wallpapers: assets.wallpapers}
		}
		if same || opts.Keep {
			return s.addToInstalledTheme(ctx, stageRoot, newImportReport(targetID, cleanSrc, assets, opts), assets)
		}
		return ImportReport{}, &themeExistsError{id: targetID, existing: existing, bundle: filepath.Base(cleanSrc)}
	}
	rep := newImportReport(targetID, cleanSrc, assets, opts)
	rep.Overwritten = exists
	if opts.DryRun {
		return rep, nil
	}
	backupPath, err := s.backupBeforeOverwrite(targetID, exists)
	if err != nil {
		return rep, err
	}
	rep.BackupPath = backupPath
	return rep, s.installAndShow(ctx, stageRoot, targetID, raw, assets)
}

func (s *Service) installAndShow(ctx context.Context, stageRoot, id string, raw RawTheme, assets stagedBundleAssets) error {
	bare := s.lacksWallpaper(id)
	if err := s.installStagedBundle(ctx, stageRoot, id, raw, assets); err != nil || !bare {
		return err
	}
	return s.showImportedWallpaper(ctx, id)
}

func newImportReport(id, src string, assets stagedBundleAssets, opts ImportOptions) ImportReport {
	return ImportReport{
		ThemeID:    id,
		Source:     src,
		DryRun:     opts.DryRun,
		Wallpapers: len(assets.wallpapers),
		Logos:      len(assets.logos),
		Fonts:      len(assets.fonts),
		Cursors:    len(assets.cursors),
	}
}

func stageBundleSource(srcPath string, isDir bool, stageDir string) (string, error) {
	if isDir {
		root := filepath.Join(stageDir, "dir")
		if err := copyBundleDirectory(srcPath, root); err != nil {
			return "", err
		}
		return unwrapBundleRoot(root)
	}
	root := filepath.Join(stageDir, "tar")
	if err := extractTarGzSafe(srcPath, root); err != nil {
		return "", err
	}
	return unwrapBundleRoot(root)
}

func copyBundleDirectory(srcRoot, dstRoot string) error {
	var totalBytes int64
	entries := 0
	return filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("%w: walk %s: %w", ErrInvalidBundle, path, err)
		}
		n, copyErr := copyOneBundleDirEntry(srcRoot, dstRoot, path, d, &entries, totalBytes)
		totalBytes += n
		return copyErr
	})
}

func copyOneBundleDirEntry(srcRoot, dstRoot, path string, d fs.DirEntry, entries *int, totalBytes int64) (int64, error) {
	if d.Type()&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("%w: symlink %s is not allowed in theme bundle", ErrInvalidBundle, path)
	}
	if d.IsDir() {
		return 0, nil
	}
	rel, err := filepath.Rel(srcRoot, path)
	if err != nil || !isSafeBundleRelPath(filepath.ToSlash(rel)) {
		return 0, fmt.Errorf("%w: unsafe path %q", ErrInvalidBundle, rel)
	}
	*entries++
	if *entries > maxBundleEntries {
		return 0, fmt.Errorf("%w: too many bundle files (>%d)", ErrInvalidBundle, maxBundleEntries)
	}
	info, err := d.Info()
	if err != nil {
		return 0, err
	}
	if info.Size() > maxBundleSingleFile || totalBytes+info.Size() > maxBundleBytes {
		return 0, fmt.Errorf("%w: bundle size limit exceeded", ErrInvalidBundle)
	}
	return info.Size(), copyFileAtomic(path, filepath.Join(dstRoot, rel))
}

func extractTarGzSafe(srcPath, dstRoot string) error {
	f, err := os.Open(filepath.Clean(srcPath))
	if err != nil {
		return fmt.Errorf("%w: open archive %s: %w", ErrInvalidBundle, srcPath, err)
	}
	defer func() { _ = f.Close() }()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%w: invalid gzip archive: %w", ErrInvalidBundle, err)
	}
	defer func() { _ = gr.Close() }()

	tr := tar.NewReader(gr)
	var totalBytes int64
	count := 0
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return fmt.Errorf("%w: read tar entry: %w", ErrInvalidBundle, nextErr)
		}
		count++
		if count > maxBundleEntries {
			return fmt.Errorf("%w: too many archive entries (>%d)", ErrInvalidBundle, maxBundleEntries)
		}
		n, procErr := processTarEntry(tr, hdr, dstRoot, totalBytes)
		if procErr != nil {
			return procErr
		}
		totalBytes += n
	}
	return nil
}

func processTarEntry(tr *tar.Reader, hdr *tar.Header, dstRoot string, totalSoFar int64) (int64, error) {
	// git archive, and so a source download of GitHub or GitLab, starts with a
	// global header naming the commit; it is no file.
	if hdr.Typeflag == tar.TypeDir || hdr.Typeflag == tar.TypeXGlobalHeader {
		return 0, nil
	}
	if hdr.Typeflag != tar.TypeReg {
		return 0, fmt.Errorf("%w: unsupported tar entry type for %q", ErrInvalidBundle, hdr.Name)
	}
	if !isSafeBundleRelPath(hdr.Name) {
		return 0, fmt.Errorf("%w: unsafe archive path %q", ErrInvalidBundle, hdr.Name)
	}
	if hdr.Size < 0 || hdr.Size > maxBundleSingleFile || totalSoFar+hdr.Size > maxBundleBytes {
		return 0, fmt.Errorf("%w: entry %q exceeds archive size limits", ErrInvalidBundle, hdr.Name)
	}
	rel := filepath.FromSlash(strings.TrimPrefix(hdr.Name, "./"))
	return copyTarEntryToRoot(tr, hdr, dstRoot, rel)
}

func copyTarEntryToRoot(tr *tar.Reader, hdr *tar.Header, dstRoot, rel string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dstRoot, rel)), 0o750); err != nil {
		return 0, err
	}
	root, err := os.OpenRoot(dstRoot)
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()

	out, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(out, io.LimitReader(tr, hdr.Size+1))
	closeErr := out.Close()
	if copyErr != nil {
		return 0, fmt.Errorf("%w: extract %q: %w", ErrInvalidBundle, hdr.Name, copyErr)
	}
	if closeErr != nil {
		return 0, closeErr
	}
	if n > hdr.Size {
		return 0, fmt.Errorf("%w: tar entry %q exceeded declared size", ErrInvalidBundle, hdr.Name)
	}
	return n, nil
}

func isSafeBundleRelPath(name string) bool {
	trimmed := strings.TrimPrefix(filepath.ToSlash(name), "./")
	if trimmed == "" || trimmed == "." || strings.HasPrefix(trimmed, "/") || strings.ContainsRune(trimmed, '\\') {
		return false
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// isBundleRoot reports whether dir holds a theme (theme.json) or a wallpaper pack (pack.json).
func isBundleRoot(dir string) bool {
	return pathExists(filepath.Join(dir, "theme.json")) || isPackRoot(dir)
}

func unwrapBundleRoot(root string) (string, error) {
	if isBundleRoot(root) {
		return root, nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", fmt.Errorf("%w: read staged bundle: %w", ErrInvalidBundle, err)
	}
	if len(entries) == 1 && entries[0].IsDir() {
		sub := filepath.Join(root, entries[0].Name())
		if isBundleRoot(sub) {
			return sub, nil
		}
	}
	return "", fmt.Errorf("%w: missing theme.json or %s in bundle root", ErrInvalidBundle, packFile)
}

func (s *Service) validateStagedBundle(stageRoot, srcPath string, opts ImportOptions) (string, RawTheme, stagedBundleAssets, error) {
	rawBytes, err := os.ReadFile(filepath.Clean(filepath.Join(stageRoot, "theme.json")))
	if err != nil {
		return "", RawTheme{}, stagedBundleAssets{}, fmt.Errorf("%w: read theme.json: %w", ErrInvalidBundle, err)
	}
	var raw RawTheme
	if err := json.Unmarshal(rawBytes, &raw); err != nil {
		return "", RawTheme{}, stagedBundleAssets{}, fmt.Errorf("%w: parse theme.json: %w", ErrInvalidTheme, err)
	}
	targetID := pickImportThemeID(opts.AsID, raw.ID, srcPath)
	if err := validateThemeID(targetID); err != nil {
		return "", RawTheme{}, stagedBundleAssets{}, err
	}
	if err := validateRawStrings(targetID, raw); err != nil {
		return "", RawTheme{}, stagedBundleAssets{}, err
	}
	if err := s.validateCandidateWCAG(targetID, raw); err != nil {
		return "", RawTheme{}, stagedBundleAssets{}, err
	}
	assets, err := scanStagedAssets(stageRoot)
	if err != nil {
		return "", RawTheme{}, stagedBundleAssets{}, err
	}
	return targetID, raw, assets, nil
}

func pickImportThemeID(asID, rawID, srcPath string) string {
	if s := strings.TrimSpace(asID); s != "" {
		return s
	}
	if s := strings.TrimSpace(rawID); s != "" {
		return s
	}
	base := filepath.Base(srcPath)
	for _, suf := range []string{".kaiki-theme.tar.gz", ".tar.gz", ".tgz"} {
		if strings.HasSuffix(base, suf) {
			return strings.TrimSuffix(base, suf)
		}
	}
	return base
}

func (s *Service) validateCandidateWCAG(targetID string, raw RawTheme) error {
	all, err := s.loadAllRaw()
	if err != nil {
		return err
	}
	// The bundle takes the place of the installed theme, broken or not.
	all.themes[targetID] = raw
	delete(all.broken, targetID)
	resolved, err := all.resolve(targetID)
	if err != nil {
		return err
	}
	if v := Validate(resolved); !v.Valid {
		return fmt.Errorf("%w: %s: %s", ErrInvalidTheme, targetID, strings.Join(v.Errors, "; "))
	}
	return nil
}

func scanStagedAssets(stageRoot string) (stagedBundleAssets, error) {
	var out stagedBundleAssets
	var err error
	if out.wallpapers, err = scanTypedBundleDir(stageRoot, "wallpapers", isWallpaperExt, nil); err != nil {
		return stagedBundleAssets{}, err
	}
	if out.logos, err = scanTypedBundleDir(stageRoot, "logos", isLogoExt, validatePNGMagic); err != nil {
		return stagedBundleAssets{}, err
	}
	if out.fonts, err = scanTypedBundleDir(stageRoot, "fonts", isFontExt, validateFontMagic); err != nil {
		return stagedBundleAssets{}, err
	}
	if out.cursors, err = scanCursorBundleDir(stageRoot); err != nil {
		return stagedBundleAssets{}, err
	}
	return out, nil
}

func scanTypedBundleDir(
	stageRoot, sub string,
	extOK func(string) bool,
	extraCheck func(string) error,
) ([]string, error) {
	dir := filepath.Join(stageRoot, sub)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %w", ErrInvalidBundle, sub, err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !isSafeFilename(e.Name()) || !extOK(filepath.Ext(e.Name())) {
			return nil, fmt.Errorf("%w: invalid entry %q in %s/", ErrInvalidBundle, e.Name(), sub)
		}
		full := filepath.Join(dir, e.Name())
		if extraCheck != nil {
			if err := extraCheck(full); err != nil {
				return nil, err
			}
		}
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return out, nil
}

func scanCursorBundleDir(stageRoot string) ([]string, error) {
	cursorsRoot := filepath.Join(stageRoot, "cursors")
	if !pathExists(cursorsRoot) {
		return nil, nil
	}
	var out []string
	err := filepath.WalkDir(cursorsRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(cursorsRoot, path)
		if relErr != nil {
			return relErr
		}
		slash := filepath.ToSlash(rel)
		parts := strings.Split(slash, "/")
		if len(parts) < 2 || !isSafeFilename(parts[0]) {
			return fmt.Errorf("%w: cursor file %q must live inside cursors/<theme>/", ErrInvalidBundle, slash)
		}
		out = append(out, slash)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(out)
	return out, nil
}

func isLogoExt(ext string) bool {
	return ext == ".png"
}

func (s *Service) backupBeforeOverwrite(id string, exists bool) (string, error) {
	if !exists {
		return "", nil
	}
	plan, err := s.buildDeletePlan(id, DeleteOptions{}, false)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if err := executeDeleteBackup(plan, DeleteOptions{}); err != nil {
		return "", err
	}
	return plan.backupRoot, nil
}

func (s *Service) installStagedBundle(ctx context.Context, stageRoot, targetID string, raw RawTheme, assets stagedBundleAssets) error {
	raw.ID = targetID
	if len(assets.wallpapers) > 0 {
		if raw.DefaultWallpaper == "" || !slices.Contains(assets.wallpapers, raw.DefaultWallpaper) {
			raw.DefaultWallpaper = assets.wallpapers[0]
		}
	}
	if err := s.installAllAssetsAndManifest(ctx, stageRoot, targetID, assets); err != nil {
		return err
	}
	rawBytes, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal imported theme.json: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(s.deps.UserThemesDir, targetID+".json"), append(rawBytes, '\n')); err != nil {
		return err
	}
	// The bundle carries the look its author exported; an entry left by a
	// theme of the same id would repaint it.
	return s.clearThemeOverrides(targetID)
}

func (s *Service) installAllAssetsAndManifest(ctx context.Context, stageRoot, targetID string, assets stagedBundleAssets) error {
	prev := s.loadBundleManifest(targetID)
	wpDir := filepath.Join(s.deps.DataDir, "wallpapers", targetID)
	ownedWallpapers := prev.Wallpapers
	for _, name := range assets.wallpapers {
		if !slices.Contains(ownedWallpapers, name) && !pathExists(filepath.Join(wpDir, name)) {
			ownedWallpapers = append(ownedWallpapers, name)
		}
	}
	if err := s.installFlatAssets(stageRoot, wpDir, "wallpapers", assets.wallpapers, s.deps.DataDir != ""); err != nil {
		return err
	}
	// A built-in name is left to the binary: a user copy would shadow the built-in art
	// for every theme using it, and the built-in theme keeps it "shared" forever.
	userLogos := slices.DeleteFunc(slices.Clone(assets.logos), isBuiltinLogo)
	ownedLogos, err := installTrackedFlatAssets(stageRoot, filepath.Join(s.deps.DataDir, "logos"), "logos", userLogos, prev.Logos, s.deps.DataDir != "")
	if err != nil {
		return err
	}
	ownedFonts, err := installTrackedFlatAssets(stageRoot, s.deps.UserFontsDir, "fonts", assets.fonts, prev.Fonts, s.deps.UserFontsDir != "")
	if err != nil {
		return err
	}
	if len(ownedFonts) > 0 {
		s.refreshFontCache(ctx)
	}
	ownedCursors, err := s.installTrackedCursors(stageRoot, assets.cursors, prev.Cursors)
	if err != nil {
		return err
	}
	return s.saveBundleManifest(bundleManifest{
		ThemeID:    targetID,
		Wallpapers: ownedWallpapers,
		Emblems:    prev.Emblems,
		Logos:      ownedLogos,
		Fonts:      ownedFonts,
		Cursors:    ownedCursors,
	})
}

func (s *Service) installFlatAssets(stageRoot, dstDir, sub string, names []string, enabled bool) error {
	if !enabled || len(names) == 0 {
		return nil
	}
	for _, name := range names {
		src := filepath.Join(stageRoot, sub, name)
		dst := filepath.Join(dstDir, name)
		if err := copyFileAtomic(src, dst); err != nil {
			return fmt.Errorf("install %s/%s: %w", sub, name, err)
		}
	}
	return nil
}

func installTrackedFlatAssets(stageRoot, dstDir, sub string, names, prevOwned []string, enabled bool) ([]string, error) {
	if !enabled || len(names) == 0 {
		return nil, nil
	}
	var owned []string
	for _, name := range names {
		dst := filepath.Join(dstDir, name)
		preExisting := pathExists(dst) && !slices.Contains(prevOwned, name)
		if preExisting {
			continue
		}
		src := filepath.Join(stageRoot, sub, name)
		if err := copyFileAtomic(src, dst); err != nil {
			return nil, fmt.Errorf("install %s/%s: %w", sub, name, err)
		}
		owned = append(owned, name)
	}
	return owned, nil
}

func (s *Service) installTrackedCursors(stageRoot string, rels, prevOwned []string) ([]string, error) {
	if s.deps.HomeDir == "" || len(rels) == 0 {
		return nil, nil
	}
	iconsRoot := filepath.Join(s.deps.HomeDir, ".local", "share", "icons")
	canInstall := make(map[string]bool)
	var owned []string
	for _, rel := range rels {
		cursorName := strings.SplitN(rel, "/", 2)[0]
		allowed, decided := canInstall[cursorName]
		if !decided {
			dstDir := filepath.Join(iconsRoot, cursorName)
			allowed = !pathExists(dstDir) || slices.Contains(prevOwned, cursorName)
			canInstall[cursorName] = allowed
			if allowed {
				owned = append(owned, cursorName)
			}
		}
		if !allowed {
			continue
		}
		src := filepath.Join(stageRoot, "cursors", filepath.FromSlash(rel))
		dst := filepath.Join(iconsRoot, filepath.FromSlash(rel))
		if err := copyFileAtomic(src, dst); err != nil {
			return nil, fmt.Errorf("install cursor %s: %w", rel, err)
		}
	}
	return owned, nil
}

func (s *Service) clearThemeFontOverride(themeID string) error {
	// Without the file there is no entry, and nothing to lock or create.
	if _, err := os.Stat(s.deps.FontsFile); err != nil {
		return nil
	}
	unlock, err := dirlock.Lock(s.deps.FontsFile)
	if err != nil {
		return err
	}
	defer unlock()
	store, err := s.loadFontsStore()
	if errors.Is(err, ErrInvalidFontsStore) {
		// Import and delete call this as their last cleanup step. A store that
		// cannot be parsed cannot be edited without losing its other entries,
		// and it must not fail a theme that is otherwise installed or removed.
		return nil
	}
	if err != nil || len(store.Themes) == 0 {
		return err
	}
	if _, ok := store.Themes[themeID]; !ok {
		return nil
	}
	delete(store.Themes, themeID)
	return s.saveFontsStore(store)
}
