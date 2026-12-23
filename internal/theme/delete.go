package theme

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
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
}

type deletePlan struct {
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

// Delete backs up and removes a user or orphaned legacy theme, its wallpapers, and state.json references.
func (s *Service) Delete(id string, opts DeleteOptions) (DeleteReport, error) {
	if err := validateThemeID(id); err != nil {
		return DeleteReport{}, err
	}
	if isBuiltinTheme(id) {
		return DeleteReport{}, fmt.Errorf("%w: cannot delete built-in theme %q", ErrInvalidTheme, id)
	}

	plan, err := s.buildDeletePlan(id, opts)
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
	}
	if opts.DryRun {
		return rep, nil
	}
	if err := executeDeleteBackup(plan, opts); err != nil {
		return rep, err
	}
	if err := s.executeDeleteRemoval(id, plan, opts); err != nil {
		return rep, err
	}
	return rep, nil
}

func isBuiltinTheme(id string) bool {
	_, err := fs.Stat(configs.Themes, "themes/"+id+".json")
	return err == nil
}

func (s *Service) buildDeletePlan(id string, opts DeleteOptions) (deletePlan, error) {
	var plan deletePlan
	plan.themeFile, plan.hasThemeFile = existingFile(s.deps.UserThemesDir, id+".json")
	if !opts.KeepWallpapers && s.deps.DataDir != "" {
		plan.wpDir, plan.wpFiles = existingWallpaperDir(filepath.Join(s.deps.DataDir, "wallpapers", id))
	}
	plan.hasState = hasStateEntry(s.LoadState(), id)
	_, plan.hasFontOverride = s.loadFontOverride(id)
	_, plan.hasUIOverride = s.loadUIOverride(id)
	s.populateOwnedAssetCleanup(id, &plan)
	s.populateThemeArtifactsCleanup(id, &plan)

	if !plan.hasDeletables() {
		return deletePlan{}, fmt.Errorf("%w: theme %q has no user files or wallpapers to delete", ErrNotFound, id)
	}
	if !opts.NoBackup && (plan.hasThemeFile || plan.wpDir != "" || len(plan.emblems) > 0 || len(plan.logos) > 0 || len(plan.fonts) > 0) {
		plan.backupRoot = resolveThemeBackupDir(s.deps.DataDir, opts.BackupDir, id)
	}
	return plan, nil
}

func hasStateEntry(st State, id string) bool {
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

func existingWallpaperDir(wpDir string) (string, []string) {
	info, err := os.Stat(wpDir)
	if err != nil || !info.IsDir() {
		return "", nil
	}
	files, _ := countDirFiles(wpDir)
	return wpDir, files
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

func countDirFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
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
	if err := backupFlatFiles(plan.backupRoot, "wallpapers", plan.wpFiles); err != nil {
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

func (s *Service) executeDeleteRemoval(id string, plan deletePlan, opts DeleteOptions) error {
	if err := removeIfPresent(plan.themeFile, false); err != nil {
		return fmt.Errorf("remove theme file: %w", err)
	}
	if !opts.KeepWallpapers {
		if err := removeIfPresent(plan.wpDir, true); err != nil {
			return fmt.Errorf("remove theme wallpapers: %w", err)
		}
	}
	if err := s.removePlanAssetsAndArtifacts(plan); err != nil {
		return err
	}
	if plan.hasState {
		st := s.LoadState()
		if st.Theme == id {
			st.Theme = ""
		}
		delete(st.Wallpapers, id)
		if err := s.SaveState(st); err != nil {
			return err
		}
	}
	return s.clearThemeOverrides(id)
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
