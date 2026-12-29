package theme

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/LapisuZXC/KaikiDE/configs"
)

// DeleteOptions configures how a user or legacy theme is backed up and deleted.
type DeleteOptions struct {
	DryRun         bool
	NoBackup       bool
	KeepWallpapers bool
	BackupDir      string
}

// DeleteReport summarizes what was backed up and removed by Service.Delete.
type DeleteReport struct {
	ThemeID           string `json:"theme_id"`
	DryRun            bool   `json:"dry_run"`
	BackupPath        string `json:"backup_path,omitempty"`
	RemovedThemeFile  bool   `json:"removed_theme_file"`
	RemovedWallpapers int    `json:"removed_wallpapers"`
	RemovedEmblems    int    `json:"removed_emblems,omitempty"`
	RemovedLogos      int    `json:"removed_logos,omitempty"`
	RemovedFonts      int    `json:"removed_fonts,omitempty"`
	RemovedCursors    int    `json:"removed_cursors,omitempty"`
	RemovedArtifacts  int    `json:"removed_artifacts,omitempty"`
	CleanedState      bool   `json:"cleaned_state"`
	// BuiltinRestored says the deleted theme was a user copy of a built-in
	// one, which is in effect again.
	BuiltinRestored bool `json:"builtin_restored,omitempty"`
}

type deletePlan struct {
	restore         bool
	themeFile       string
	hasThemeFile    bool
	wpDir           string
	wpFiles         []string
	manifestFile    string
	emblems         []string
	logos           []string
	fonts           []string
	cursors         []string
	artifactDirs    []string
	artifactFiles   []string
	hasState        bool
	hasFontOverride bool
	hasUIOverride   bool
	backupRoot      string
}

// Delete backs up and removes a user or orphaned legacy theme, its wallpapers,
// and state.json references. For a user copy of a built-in theme it removes the
// copy and what came with it, so the built-in is in effect again; a built-in
// theme without one cannot be deleted.
func (s *Service) Delete(id string, opts DeleteOptions) (DeleteReport, error) {
	if err := validateThemeID(id); err != nil {
		return DeleteReport{}, err
	}
	restore := isBuiltinTheme(id)
	if restore && !s.hasUserCopy(id) {
		return DeleteReport{}, fmt.Errorf("%w: cannot delete built-in theme %q", ErrInvalidTheme, id)
	}

	if err := s.movedStillNeeded(id); err != nil {
		return DeleteReport{}, err
	}

	plan, err := s.buildDeletePlan(id, opts, restore)
	if err != nil {
		return DeleteReport{}, err
	}
	rep := DeleteReport{
		ThemeID:           id,
		DryRun:            opts.DryRun,
		BackupPath:        plan.backupRoot,
		RemovedThemeFile:  plan.hasThemeFile,
		RemovedWallpapers: len(plan.wpFiles),
		RemovedEmblems:    len(plan.emblems),
		RemovedLogos:      len(plan.logos),
		RemovedFonts:      len(plan.fonts),
		RemovedCursors:    len(plan.cursors),
		RemovedArtifacts:  len(plan.artifactDirs) + len(plan.artifactFiles),
		CleanedState:      plan.hasState,
		BuiltinRestored:   restore,
	}
	if opts.DryRun {
		return rep, nil
	}
	if err := executeDeleteBackup(plan, opts); err != nil {
		return rep, err
	}
	if err := s.executeDeleteRemoval(id, plan); err != nil {
		return rep, err
	}
	return rep, nil
}

func isBuiltinTheme(id string) bool {
	_, err := fs.Stat(configs.Themes, "themes/"+id+".json")
	return err == nil
}

func (p deletePlan) hasFilesToBackUp() bool {
	return p.hasThemeFile || len(p.wpFiles)+len(p.emblems)+len(p.logos)+len(p.fonts)+len(p.cursors) > 0
}

// hasUserCopy reports whether the user has a theme file of this id, or files a
// bundle of this id installed.
func (s *Service) hasUserCopy(id string) bool {
	_, ok := existingFile(s.deps.UserThemesDir, id+".json")
	return ok || pathExists(s.manifestPath(id))
}

// buildDeletePlan lists what belongs to theme id. With restore only the user
// copy of a built-in theme goes: the theme stays, so it keeps being the active
// one and keeps the wallpapers that did not come with the copy.
func (s *Service) buildDeletePlan(id string, opts DeleteOptions, restore bool) (deletePlan, error) {
	plan := deletePlan{restore: restore}
	plan.themeFile, plan.hasThemeFile = existingFile(s.deps.UserThemesDir, id+".json")
	if !opts.KeepWallpapers && s.deps.DataDir != "" {
		if err := s.populateWallpaperCleanup(id, &plan); err != nil {
			return deletePlan{}, err
		}
	}
	plan.hasState = plan.touchesState(s.LoadState(), id)
	_, plan.hasFontOverride = s.loadFontOverride(id)
	_, plan.hasUIOverride = s.loadUIOverride(id)
	s.populateOwnedAssetCleanup(id, &plan)
	if !restore {
		s.populateThemeArtifactsCleanup(id, &plan)
	}

	if !plan.hasDeletables() {
		return deletePlan{}, fmt.Errorf("%w: theme %q has no user files or wallpapers to delete", ErrNotFound, id)
	}
	if !opts.NoBackup && plan.hasFilesToBackUp() {
		plan.backupRoot = resolveThemeBackupDir(s.deps.DataDir, opts.BackupDir, id)
	}
	return plan, nil
}

func (s *Service) populateWallpaperCleanup(id string, plan *deletePlan) error {
	var err error
	plan.wpDir, plan.wpFiles, err = existingWallpaperDir(filepath.Join(s.deps.DataDir, "wallpapers", id))
	if err != nil {
		return fmt.Errorf("list theme wallpapers: %w", err)
	}
	if plan.restore {
		// A bundle installs its wallpapers at the top; a file of the same name
		// in a folder below is the user's.
		owned := s.loadBundleManifest(id).Wallpapers
		plan.wpFiles = slices.DeleteFunc(plan.wpFiles, func(p string) bool {
			return filepath.Dir(p) != plan.wpDir || !slices.Contains(owned, filepath.Base(p))
		})
	}
	return nil
}

// touchesState reports whether state.json names something the plan removes.
func (p deletePlan) touchesState(st State, id string) bool {
	if p.restore {
		return slices.Contains(p.wpFiles, st.Wallpapers[id])
	}
	return st.Theme == id || st.Wallpapers[id] != ""
}

func existingFile(dir, name string) (string, bool) {
	if dir == "" {
		return "", false
	}
	cand := filepath.Join(dir, name)
	info, err := os.Stat(cand)
	if err != nil || info.IsDir() {
		return "", false
	}
	return cand, true
}

func existingWallpaperDir(wpDir string) (string, []string, error) {
	info, err := os.Stat(wpDir)
	if err != nil || !info.IsDir() {
		return "", nil, nil
	}
	files, err := filesBelow(wpDir)
	return wpDir, files, err
}

func resolveThemeBackupDir(dataDir, override, id string) string {
	base := override
	if base == "" && dataDir != "" {
		base = filepath.Join(dataDir, "backups", "themes")
	}
	if base == "" {
		return ""
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	return filepath.Join(base, stamp+"-"+id)
}

// filesBelow lists the files and links in dir and its folders. The theme's
// folder is removed whole, so one that cannot be read in full is an error.
func filesBelow(dir string) ([]string, error) {
	// WalkDir does not enter a root that is itself a link.
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	err = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.Type().IsRegular() && e.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		out = append(out, filepath.Join(dir, rel))
		return nil
	})
	return out, err
}

func executeDeleteBackup(plan deletePlan, opts DeleteOptions) error {
	if opts.NoBackup || plan.backupRoot == "" {
		return nil
	}
	if err := os.MkdirAll(plan.backupRoot, 0o700); err != nil {
		return fmt.Errorf("create backup dir: %w", err)
	}
	if plan.hasThemeFile {
		if err := copyFileExact(plan.themeFile, filepath.Join(plan.backupRoot, filepath.Base(plan.themeFile))); err != nil {
			return err
		}
	}
	if err := backupTree(filepath.Join(plan.backupRoot, "wallpapers"), plan.wpDir, plan.wpFiles); err != nil {
		return err
	}
	if err := backupCursors(filepath.Join(plan.backupRoot, "cursors"), plan.cursors); err != nil {
		return err
	}
	if err := backupFlatFiles(plan.backupRoot, "emblems", plan.emblems); err != nil {
		return err
	}
	if err := backupFlatFiles(plan.backupRoot, "logos", plan.logos); err != nil {
		return err
	}
	return backupFlatFiles(plan.backupRoot, "fonts", plan.fonts)
}

func backupCursors(dst string, dirs []string) error {
	for _, dir := range dirs {
		files, err := filesBelow(dir)
		if err != nil {
			return fmt.Errorf("list cursor theme %s: %w", dir, err)
		}
		if err := backupTree(filepath.Join(dst, filepath.Base(dir)), dir, files); err != nil {
			return err
		}
	}
	return nil
}

// backupTree keeps the folders of root, so files of the same name in two of them
// both survive. A link is kept as the link it is: only that goes.
func backupTree(dst, root string, files []string) error {
	for _, src := range files {
		rel, err := filepath.Rel(root, src)
		if err != nil {
			return fmt.Errorf("back up %s: %w", src, err)
		}
		target := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return fmt.Errorf("create backup dir: %w", err)
		}
		to, err := os.Readlink(src)
		if err == nil {
			err = os.Symlink(to, target)
		} else {
			err = copyFileExact(src, target)
		}
		if err != nil {
			return fmt.Errorf("back up %s: %w", src, err)
		}
	}
	return nil
}

func backupFlatFiles(backupRoot, sub string, files []string) error {
	if len(files) == 0 {
		return nil
	}
	subBackup := filepath.Join(backupRoot, sub)
	if err := os.MkdirAll(subBackup, 0o700); err != nil {
		return fmt.Errorf("create %s backup dir: %w", sub, err)
	}
	for _, src := range files {
		if err := copyFileExact(src, filepath.Join(subBackup, filepath.Base(src))); err != nil {
			return err
		}
	}
	return nil
}

func copyFileExact(src, dst string) error {
	in, err := os.Open(filepath.Clean(src))
	if err != nil {
		return fmt.Errorf("open backup source %s: %w", src, err)
	}
	defer func() { _ = in.Close() }()

	info, err := in.Stat()
	if err != nil {
		return fmt.Errorf("stat backup source %s: %w", src, err)
	}
	out, err := os.OpenFile(filepath.Clean(dst), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("create backup target %s: %w", dst, err)
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy backup %s: %w", src, err)
	}
	return nil
}

func (s *Service) executeDeleteRemoval(id string, plan deletePlan) error {
	if err := removeIfPresent(plan.themeFile, false); err != nil {
		return fmt.Errorf("remove theme file: %w", err)
	}
	if err := plan.removeWallpapers(); err != nil {
		return fmt.Errorf("remove theme wallpapers: %w", err)
	}
	if err := s.removePlanAssetsAndArtifacts(plan); err != nil {
		return err
	}
	if plan.hasState {
		if _, err := s.updateState(func(st *State) {
			if st.Theme == id && !plan.restore {
				st.Theme = ""
			}
			delete(st.Wallpapers, id)
		}); err != nil {
			return err
		}
	}
	return s.clearThemeOverrides(id)
}

func (p deletePlan) removeWallpapers() error {
	if !p.restore {
		return removeIfPresent(p.wpDir, true)
	}
	for _, f := range p.wpFiles {
		if err := removeIfPresent(f, false); err != nil {
			return err
		}
	}
	if p.wpDir != "" {
		// Fails, as it should, while the directory still holds other wallpapers.
		_ = os.Remove(p.wpDir)
	}
	return nil
}

// clearThemeOverrides drops the theme's entries in fonts.json and ui.json.
func (s *Service) clearThemeOverrides(id string) error {
	return errors.Join(s.clearThemeFontOverride(id), s.clearThemeUIOverride(id))
}

func removeIfPresent(path string, recursive bool) error {
	if path == "" {
		return nil
	}
	if recursive {
		return os.RemoveAll(path)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
