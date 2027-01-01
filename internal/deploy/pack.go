package deploy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/gitrepo"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

const (
	packStrategyReplace  = "replace"
	packStrategyAdditive = "additive"
)

type packOp struct {
	name       string
	module     string
	strategy   string
	src        string
	dst        string
	mergeLines bool
	// off says the pack is disabled, so its Hyprland file goes where nothing
	// loads it; dst stays the path the file is known by.
	off bool
	// keep says the user's version of the file stays; ours that the file is known
	// to hold nothing of the user's that is not saved.
	keep, ours bool
	// seen is what an op with ours found at its place when it was planned.
	seen fileVersion
	// withheld says the file belongs to a config directory the pack is in
	// already and does not write now; it is only kept for the user to look at.
	withheld bool
}

// at is where the op writes.
func (op packOp) at() string {
	if op.off {
		return op.dst + receipt.OffSuffix
	}
	return op.dst
}

func (s *Service) dataDir() string {
	if s.deps.DataDir != "" {
		return s.deps.DataDir
	}
	return filepath.Join(s.deps.HomeDir, ".local", "share", "kaiki")
}

func (s *Service) userShareDir() string {
	if s.deps.DataDir != "" {
		clean := filepath.Clean(s.deps.DataDir)
		if filepath.Base(clean) == "kaiki" {
			return filepath.Dir(clean)
		}
	}
	return filepath.Join(s.deps.HomeDir, ".local", "share")
}

// ApplyPack idempotently installs a modular pack.json bundle, or a pack directory without a manifest, with snapshot rollback.
func (s *Service) ApplyPack(ctx context.Context, opts PackOptions) (PackReport, error) {
	if s.deps.HomeDir == "" || s.deps.ConfigDir == "" {
		return PackReport{}, ErrInvalidHome
	}
	rootReal, displayPath, label, cleanup, err := preparePackRoot(opts.Path)
	if err != nil {
		return PackReport{}, err
	}
	defer cleanup()
	rep, err := runLocked(ctx, s, opts.DryRun, opts.Shown, nil, func(dryRun bool) (PackReport, error) {
		opts := opts
		opts.DryRun = dryRun
		rep, err := s.applyPackRoot(rootReal, displayPath, label, opts)
		if rep.SnapshotID != "" {
			if stopped := s.stopBefore("record"); stopped != nil {
				return rep, stopped
			}
		}
		// Also after a failure: what was written before it is the pack's.
		return rep, errors.Join(err, s.RecordWritten(rep.SnapshotID))
	})
	if rep.fontsChanged {
		s.refreshFontCache(ctx, &rep.Notes)
	}
	return rep, err
}

func (s *Service) applyPackRoot(rootReal, displayPath, label string, opts PackOptions) (_ PackReport, err error) {
	if opts.Pack != "" {
		if rootReal, err = repoPackRoot(rootReal, opts.Pack); err != nil {
			return PackReport{}, err
		}
		label = opts.Pack
	}

	rep, ops, err := s.planPackApply(rootReal, displayPath, label, opts)
	if err != nil || (len(ops) == 0 && !s.recorded(rep.PackID)) {
		return rep, err
	}
	claim, err := s.planClaim(ops, opts, &rep)
	if err != nil {
		return rep, err
	}
	return rep, s.commitPackApply(opts.DryRun, label, claim, &rep)
}

func (s *Service) commitPackApply(dryRun bool, label string, claim *packClaim, rep *PackReport) error {
	if dryRun {
		return errors.Join(s.removeDropped(claim, rep), s.writePackFiles(claim, true, rep))
	}
	if err := s.runApplyStages(label, claim, rep); err != nil {
		if claim.opened {
			return fmt.Errorf("%w (pack %s is recorded as unfinished: apply it again to finish it, or undo it with kaiki deploy rollback --snapshot=%s)", err, claim.rec.Name, rep.SnapshotID)
		}
		return err
	}
	rep.fontsChanged = hasFontPackOps(claim.ops) || claim.dropped.changesFont(s)
	return nil
}

func (s *Service) runApplyStages(label string, claim *packClaim, rep *PackReport) error {
	for _, stage := range []struct {
		name string
		run  func() error
	}{
		{"snapshot", func() error { return s.capturePackSnapshot(label, claim, rep) }},
		{"open", func() error { return s.openClaim(claim, label) }},
		{"dropped", func() error { return s.removeDropped(claim, rep) }},
		{"files", func() error { return s.writePackFiles(claim, false, rep) }},
		{"clear", func() error { return s.clearTaken(claim, rep) }},
		{"others", func() error {
			return errors.Join(s.dropLeftOff(claim.dropped, &rep.Notes), s.saveOthers(claim.dropped))
		}},
		{"close", func() error { return s.closeClaim(claim) }},
		{"copies", func() error { return s.dropUnusedCopies(claim.dropped) }},
	} {
		if err := s.stopBefore(stage.name); err != nil {
			return err
		}
		if err := stage.run(); err != nil {
			return err
		}
	}
	return nil
}

// writePackFiles writes the files of the pack. In a dry run it lists them.
func (s *Service) writePackFiles(claim *packClaim, dryRun bool, rep *PackReport) error {
	if dryRun {
		if err := s.executePackOps(claim.ops, true, rep); err != nil || !claim.changesPlugins() {
			return err
		}
		return s.syncPluginBar(true, rep)
	}
	// Before the files: a plugin of a disabled pack must not be on for a moment.
	// Those that only the earlier version had change with it.
	on, off := union(claim.pluginsOn, claim.dropped.pluginsOn), union(claim.pluginsOff, claim.dropped.pluginsOff)
	if err := s.setPlugins(on, off); err != nil {
		return err
	}
	return s.executePackOps(claim.ops, false, rep)
}

func (s *Service) planPackApply(rootReal, displayPath, label string, opts PackOptions) (PackReport, []packOp, error) {
	if err := checkPackNames(rootReal); err != nil {
		return PackReport{}, nil, err
	}
	manifest, hasManifest, err := loadApplyManifest(rootReal)
	if err != nil {
		return PackReport{}, nil, err
	}
	activeModules, moduleList, err := resolveActiveModules(manifest, hasManifest, opts.Modules)
	if err != nil {
		return PackReport{}, nil, err
	}
	ops, err := s.collectPackOps(rootReal, activeModules)
	if err != nil {
		return PackReport{}, nil, err
	}
	rep := newPackReport(displayPath, label, opts)
	rep.Modules = moduleList
	if hasManifest {
		describePack(&rep, manifest)
	}
	identifyPack(&rep, manifest.Name, label, opts)
	if rep.Targets, rep.FontApps, err = s.planTargets(ops); err != nil {
		return rep, nil, err
	}
	if rep.BuiltinTargets, err = s.planBuiltinTargets(ops); err != nil {
		return rep, nil, err
	}
	if rep.Packages, err = packPackages(ops); err != nil {
		return rep, nil, err
	}
	ops, err = s.planPackV2(rootReal, isPackV2(manifest, hasManifest), activeModules, opts.ReplaceConfig, ops, &rep)
	return rep, ops, err
}

func newPackReport(displayPath, label string, opts PackOptions) PackReport {
	rep := PackReport{PackPath: displayPath, PackName: label, Pack: opts.Pack, DryRun: opts.DryRun}
	if opts.Source != "" {
		rep.PackPath = gitrepo.WithoutCredentials(opts.Source)
	}
	return rep
}

// loadApplyManifest reads pack.json for an apply and refuses a shared
// repository taken as one pack.
func loadApplyManifest(rootReal string) (PackManifest, bool, error) {
	manifest, hasManifest, err := loadPackManifest(rootReal)
	if err == nil && !hasManifest {
		err = requirePackChoice(rootReal)
	}
	return manifest, hasManifest, err
}

// planPackV2 adds what format version 2 carries on top of version 1: a
// Hyprland file per pack (checked against the keys already bound), the AUR
// package list and app config directories.
// An older pack gets none of it, only a note naming what was left out.
func (s *Service) planPackV2(rootReal string, isV2 bool, active map[string]string, replace []string, ops []packOp, rep *PackReport) ([]packOp, error) {
	if !isV2 {
		if len(replace) > 0 {
			return nil, fmt.Errorf("%w: --replace-config: only a pack with \"version\": 2 in pack.json has a config module", ErrInvalidPack)
		}
		rep.Notes = append(rep.Notes, v1LeftoverNotes(rootReal)...)
		return ops, nil
	}
	if _, ok := active[PackModuleWM]; ok {
		hyprOps, err := s.collectHyprUserDirOps(rootReal)
		if err != nil {
			return nil, err
		}
		if note := s.hyprUserDirNote(); note != "" && len(hyprOps) > 0 {
			rep.Notes = append(rep.Notes, note)
		}
		ops = append(ops, hyprOps...)
	}
	if strategy, ok := active[PackModulePackages]; ok {
		aurOps, err := s.planAURList(rootReal, strategy, rep)
		if err != nil {
			return nil, err
		}
		ops = append(ops, aurOps...)
	}
	dirOps, err := s.planV2Dirs(rootReal, active, replace, rep)
	if err != nil {
		return nil, err
	}
	ops = append(ops, dirOps...)
	sortPackOps(ops)
	return ops, nil
}

// planV2Dirs plans the two modules that install whole folders: app config
// directories and plugins.
func (s *Service) planV2Dirs(rootReal string, active map[string]string, replace []string, rep *PackReport) ([]packOp, error) {
	configOps, err := s.planConfigModule(rootReal, active, replace, rep)
	if err != nil {
		return nil, err
	}
	pluginOps, err := s.planPluginsModule(rootReal, active, rep)
	if err != nil {
		return nil, err
	}
	return append(configOps, pluginOps...), nil
}

func (s *Service) planConfigModule(rootReal string, active map[string]string, replace []string, rep *PackReport) ([]packOp, error) {
	if _, ok := active[PackModuleConfig]; !ok {
		if len(replace) > 0 {
			return nil, fmt.Errorf("%w: --replace-config: the config module is not applied (disabled in pack.json or left out of --only)", ErrInvalidPack)
		}
		return nil, nil
	}
	old, _, err := s.packRecord(rep.PackID)
	if err != nil {
		return nil, err
	}
	ops, skipped, err := s.collectConfigOps(rootReal, old, replace)
	rep.ConfigSkipped = skipped
	return ops, err
}

func (s *Service) capturePackSnapshot(label string, claim *packClaim, rep *PackReport) error {
	guard, ops := s.packWriteGuard(), claim.ops
	targets := make([]snapshotTarget, 0, len(ops)+1)
	for _, op := range ops {
		if op.keep {
			targets = append(targets, snapshotTarget{path: op.at(), pack: claim.rec.Name, untouched: true})
			continue
		}
		target := snapshotTarget{path: op.at()}
		if sum, owned := claim.written[op.dst]; owned {
			target.pack, target.sha256, target.kaikiWrote = claim.rec.Name, sum, guard.Recorded(op.at())
		}
		targets = append(targets, target)
	}
	for _, file := range claim.clear {
		targets = append(targets, snapshotTarget{path: file.path, pack: claim.rec.Name, kaikiWrote: guard.Recorded(file.path)})
	}
	// The bar file is rewritten after the plugin manifests, so rollback
	// has to put it back with them.
	if claim.changesPlugins() {
		targets = append(targets, snapshotTarget{path: s.pluginStore().BarFile})
	}
	targets = append(targets, s.editTargets(claim)...)
	targets = append(targets, s.droppedTargets(claim, targets)...)
	for _, name := range claim.recordsChanged() {
		targets = append(targets, s.receiptTarget(name))
	}
	snapID, err := captureSnapshot(s.backupsDir(), s.now(), s.deps.HomeDir, []string{packProfilePrefix + label}, targets)
	if err != nil {
		return err
	}
	rep.SnapshotID, claim.snapshotID = snapID, snapID
	return nil
}

func hasFontPackOps(ops []packOp) bool {
	for _, op := range ops {
		if op.name == "font" {
			return true
		}
	}
	return false
}

// refreshFontCache runs after the locks are free: with many fonts it takes long.
// The files are in place by then and fontconfig scans what its cache lacks, so a
// rebuild that takes too long is worth a note and is no failure.
func (s *Service) refreshFontCache(ctx context.Context, notes *[]string) {
	if s.deps.Runner == nil || s.deps.LookPath == nil {
		return
	}
	if _, err := s.deps.LookPath("fc-cache"); err != nil {
		return
	}
	limited, cancel := context.WithTimeout(ctx, s.fontCacheWait)
	defer cancel()
	_, _, _ = s.deps.Runner.Run(limited, "fc-cache", "-f")
	if errors.Is(limited.Err(), context.DeadlineExceeded) {
		*notes = append(*notes, fmt.Sprintf("fc-cache did not finish in %s; run fc-cache -f to rebuild the font cache", s.fontCacheWait))
	}
}

func resolvePackRoot(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidPack)
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	info, err := os.Stat(realPath)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: %s is not a directory", ErrInvalidPack, abs)
	}
	return realPath, nil
}

func (s *Service) collectPackOps(rootReal string, active map[string]string) ([]packOp, error) {
	ops, err := s.collectSingleFilePackOps(rootReal, active)
	if err != nil {
		return nil, err
	}
	ops, err = s.collectDirPackOps(rootReal, active, ops)
	if err != nil {
		return nil, err
	}
	ops = deduplicatePackOps(ops)
	sortPackOps(ops)
	return ops, nil
}

// sortPackOps orders the plan by destination, so it reads the same each run.
func sortPackOps(ops []packOp) {
	slices.SortFunc(ops, func(a, b packOp) int {
		return strings.Compare(a.dst, b.dst)
	})
}

func deduplicatePackOps(ops []packOp) []packOp {
	seen := make(map[string]bool, len(ops))
	out := make([]packOp, 0, len(ops))
	for _, op := range ops {
		if seen[op.dst] {
			continue
		}
		seen[op.dst] = true
		out = append(out, op)
	}
	return out
}

func resolveOpStrategy(override, fallback string) string {
	if override != "" {
		return override
	}
	return fallback
}

type singleFilePackSpec struct {
	name       string
	module     string
	strategy   string
	relSrcs    []string
	dst        string
	mergeLines bool
}

func (s *Service) collectSingleFilePackOps(rootReal string, active map[string]string) ([]packOp, error) {
	var ops []packOp
	for _, spec := range s.packSingleFileSpecs() {
		override, ok := active[spec.module]
		if !ok {
			continue
		}
		srcReal, found, err := firstSafePackFile(rootReal, spec.relSrcs)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		strategy := resolveOpStrategy(override, spec.strategy)
		ops = append(ops, packOp{
			name:       spec.name,
			module:     spec.module,
			strategy:   strategy,
			src:        srcReal,
			dst:        spec.dst,
			mergeLines: spec.mergeLines && strategy == packStrategyAdditive,
		})
	}
	return ops, nil
}

// packSingleFileSpecs lists every single file a pack carries. A spec earlier in
// the list wins when two land on one destination. local.json is not among
// them: it is machine-local, so no pack exports or applies it.
func (s *Service) packSingleFileSpecs() []singleFilePackSpec {
	kaiki := filepath.Join(s.deps.ConfigDir, "kaiki")
	return []singleFilePackSpec{
		{"hypr-user", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "hypr", "user.lua"), filepath.Join("hypr", "user.lua")}, filepath.Join(s.deps.ConfigDir, "hypr", "user.lua"), false},
		{"waybar-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "waybar", "config.jsonc"), filepath.Join("waybar", "config.jsonc")}, filepath.Join(s.deps.ConfigDir, "waybar", "config.jsonc"), false},
		{"waybar-style", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "waybar", "style.css"), filepath.Join("waybar", "style.css")}, filepath.Join(s.deps.ConfigDir, "waybar", "style.css"), false},
		{"anim-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "anim.json"), "anim.json"}, filepath.Join(kaiki, "anim.json"), false},
		{"overlay-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "overlay.json"), "overlay.json"}, filepath.Join(kaiki, "overlay.json"), false},
		{"ui-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "ui.json")}, filepath.Join(kaiki, "ui.json"), false},
		{"desktop-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "desktop.json")}, filepath.Join(kaiki, "desktop.json"), false},
		{"launcher-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "launcher.json")}, filepath.Join(kaiki, "launcher.json"), false},
		{"notifications-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "notifications.json"), "notifications.json"}, filepath.Join(kaiki, "notifications.json"), false},
		{"sounds-config", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "sounds.json"), "sounds.json"}, filepath.Join(kaiki, "sounds.json"), false},
		{"hypridle", PackModuleWM, packStrategyReplace, []string{filepath.Join("wm", "hypridle.conf"), "hypridle.conf"}, s.hypridlePath(), false},
		{"fonts-config", PackModuleThemes, packStrategyReplace, []string{filepath.Join("themes", "fonts.json"), "fonts.json"}, filepath.Join(kaiki, "fonts.json"), false},
		{"theme-config", PackModuleThemes, packStrategyReplace, []string{filepath.Join("themes", "theme.json")}, filepath.Join(kaiki, "theme.json"), false},
		{packTargetsOp, PackModuleApps, packStrategyReplace, packTargetsPaths(), filepath.Join(kaiki, "targets.json"), false},
		{"pkg-user-list", PackModulePackages, packStrategyAdditive, []string{filepath.Join("packages", "pkg_user.lst"), "pkg_user.lst"}, filepath.Join(kaiki, "pkg_user.lst"), true},
	}
}

func firstSafePackFile(rootReal string, rels []string) (string, bool, error) {
	for _, rel := range rels {
		srcReal, ok, err := safePackFile(rootReal, filepath.Join(rootReal, rel))
		if err != nil {
			return "", false, err
		}
		if ok {
			return srcReal, true, nil
		}
	}
	return "", false, nil
}

type dirPackSpec struct {
	name      string
	module    string
	strategy  string
	relDirs   []string
	dstDir    string
	reqExt    string
	skip      []string
	recursive bool
}

func (s *Service) collectDirPackOps(rootReal string, active map[string]string, ops []packOp) ([]packOp, error) {
	specs := []dirPackSpec{
		{"template", PackModuleApps, packStrategyReplace, []string{filepath.Join("apps", "templates"), "templates"}, filepath.Join(s.deps.ConfigDir, "kaiki", "templates"), ".tmpl", nil, false},
		{"theme", PackModuleThemes, packStrategyAdditive, []string{"themes"}, filepath.Join(s.deps.ConfigDir, "kaiki", "themes"), ".json", themeSettingsFiles(), false},
		{"emblem", PackModuleThemes, packStrategyAdditive, []string{filepath.Join("themes", "emblems"), "emblems"}, filepath.Join(s.dataDir(), "emblems"), "", nil, false},
		{"logo", PackModuleThemes, packStrategyAdditive, []string{filepath.Join("themes", "logos"), "logos"}, filepath.Join(s.dataDir(), "logos"), ".png", nil, false},
		{"wallpaper", PackModuleThemes, packStrategyAdditive, []string{filepath.Join("themes", "wallpapers"), "wallpapers"}, filepath.Join(s.dataDir(), "wallpapers"), "", nil, true},
		{"font", PackModuleThemes, packStrategyAdditive, []string{filepath.Join("themes", "fonts"), "fonts"}, filepath.Join(s.userShareDir(), "fonts", "kaiki"), "", nil, true},
		{"cursor", PackModuleThemes, packStrategyAdditive, []string{filepath.Join("themes", "cursors"), "cursors"}, filepath.Join(s.userShareDir(), "icons"), "", nil, true},
	}
	for _, spec := range specs {
		override, ok := active[spec.module]
		if !ok {
			continue
		}
		strategy := resolveOpStrategy(override, spec.strategy)
		for _, relDir := range spec.relDirs {
			var added []packOp
			var err error
			if spec.recursive {
				added, err = collectRecursiveDirOps(rootReal, relDir, spec.dstDir, spec.name, spec.module, strategy)
			} else {
				added, err = collectFlatDirOps(rootReal, relDir, spec.dstDir, spec.name, spec.module, strategy, spec.reqExt, spec.skip)
			}
			if err != nil {
				return nil, err
			}
			ops = append(ops, added...)
		}
	}
	return ops, nil
}

func collectFlatDirOps(rootReal, relDir, dstDir, name, module, strategy, reqExt string, skip []string) ([]packOp, error) {
	dirReal, entries, ok, err := readSafePackDir(rootReal, relDir)
	if err != nil || !ok {
		return nil, err
	}
	var ops []packOp
	for _, e := range entries {
		if shouldSkipFlatPackEntry(e.Name(), reqExt, skip) {
			continue
		}
		srcReal, fileOK, fileErr := safePackFile(rootReal, filepath.Join(dirReal, e.Name()))
		if fileErr != nil {
			return nil, fileErr
		}
		if fileOK {
			ops = append(ops, packOp{
				name:     name,
				module:   module,
				strategy: strategy,
				src:      srcReal,
				dst:      filepath.Join(dstDir, e.Name()),
			})
		}
	}
	return ops, nil
}

func collectRecursiveDirOps(rootReal, relDir, dstDir, name, module, strategy string) ([]packOp, error) {
	_, entries, ok, err := readSafePackDir(rootReal, relDir)
	if err != nil || !ok {
		return nil, err
	}
	var ops []packOp
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		added, walkErr := collectRecursiveChildOps(rootReal, filepath.Join(relDir, e.Name()), filepath.Join(dstDir, e.Name()), name, module, strategy)
		if walkErr != nil {
			return nil, walkErr
		}
		ops = append(ops, added...)
	}
	return ops, nil
}

func collectRecursiveChildOps(rootReal, childRel, childDst, name, module, strategy string) ([]packOp, error) {
	if _, isSubDir, subErr := safePackDir(rootReal, filepath.Join(rootReal, childRel)); subErr != nil {
		return nil, subErr
	} else if isSubDir {
		return collectRecursiveDirOps(rootReal, childRel, childDst, name, module, strategy)
	}
	srcReal, fileOK, fileErr := safePackFile(rootReal, filepath.Join(rootReal, childRel))
	if fileErr != nil || !fileOK {
		return nil, fileErr
	}
	return []packOp{{
		name:     name,
		module:   module,
		strategy: strategy,
		src:      srcReal,
		dst:      childDst,
	}}, nil
}

func readSafePackDir(rootReal, relDir string) (string, []os.DirEntry, bool, error) {
	dirReal, ok, err := safePackDir(rootReal, filepath.Join(rootReal, relDir))
	if err != nil || !ok {
		return "", nil, false, err
	}
	entries, err := os.ReadDir(dirReal)
	if err != nil {
		return "", nil, false, fmt.Errorf("%w: read %s: %w", ErrInvalidPack, dirReal, err)
	}
	return dirReal, entries, true, nil
}

// themeSettingsFiles are settings that a pack carries in themes/ next to theme
// definitions; they must not be installed as themes.
func themeSettingsFiles() []string {
	return []string{"fonts.json", "theme.json"}
}

func shouldSkipFlatPackEntry(name, reqExt string, skip []string) bool {
	if strings.HasPrefix(name, ".") || slices.Contains(skip, name) {
		return true
	}
	return reqExt != "" && filepath.Ext(name) != reqExt
}

func safePackPathWithinRoot(rootReal, candidate string) (string, bool, error) {
	if _, err := os.Lstat(filepath.Clean(candidate)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", false, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	rel, err := filepath.Rel(rootReal, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false, fmt.Errorf("%w: symlink escapes pack root: %s", ErrInvalidPack, candidate)
	}
	return resolved, true, nil
}

func safePackFile(rootReal, candidate string) (string, bool, error) {
	resolved, ok, err := safePackPathWithinRoot(rootReal, candidate)
	if err != nil || !ok {
		return "", false, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", false, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	if info.IsDir() {
		return "", false, nil
	}
	return resolved, true, nil
}

func safePackDir(rootReal, candidate string) (string, bool, error) {
	resolved, ok, err := safePackPathWithinRoot(rootReal, candidate)
	if err != nil || !ok {
		return "", false, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", false, fmt.Errorf("%w: %w", ErrInvalidPack, err)
	}
	if !info.IsDir() {
		return "", false, nil
	}
	return resolved, true, nil
}

func (s *Service) executePackOps(ops []packOp, dryRun bool, rep *PackReport) error {
	guard := s.packWriteGuard()
	for _, op := range ops {
		act := ActionResult{Name: op.name, Path: op.at(), Detail: op.strategy}
		if op.keep {
			act.Status = "kept"
			rep.Actions = append(rep.Actions, act)
			continue
		}
		payload, err := buildPackPayload(op)
		if err == nil {
			act.Detail = op.effect(payload)
			act.Status, err = writePackOp(guard, op, payload, dryRun, rep)
		}
		if err == nil && !dryRun && s.isSettingsFile(op) {
			err = guard.Record(op.at(), payload)
		}
		if err != nil {
			act.Status, act.Error = "failed", err.Error()
			rep.Actions = append(rep.Actions, act)
			return err
		}
		if act.Detail == packStrategyReplace {
			rep.Replaced++
		} else {
			rep.Added++
		}
		rep.Actions = append(rep.Actions, act)
	}
	if !dryRun {
		rep.Backups = guard.TakeBackups()
	}
	return nil
}

// effect says what writing payload does to the file at op.dst. An additive
// module leaves files the pack does not have alone, but one of the same name is
// overwritten, and the plan must not call that an addition. A package list is
// the exception: its payload keeps every line that was there.
func (op packOp) effect(payload []byte) string {
	if op.mergeLines {
		return op.strategy
	}
	existing, err := os.ReadFile(filepath.Clean(op.at()))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return op.strategy
	case err != nil, !bytes.Equal(existing, payload):
		return packStrategyReplace
	default:
		return op.strategy
	}
}

// writePackOp writes one file through the guard, or in a dry run records the
// backup the write would make, so the plan the user agrees to lists it.
func writePackOp(guard *writeguard.Guard, op packOp, payload []byte, dryRun bool, rep *PackReport) (string, error) {
	if dryRun {
		if backup := guard.Plan(op.at(), payload); backup != "" && !op.ours {
			rep.Backups = append(rep.Backups, backup)
		}
		return "dry-run", nil
	}
	dropLeftovers(op.at(), func(data []byte) bool { return bytes.HasPrefix(payload, data) })
	write := guard.Write
	if op.ours {
		if err := unchangedSince(guard, op.at(), op.seen); err != nil {
			return "", err
		}
		write = guard.Replace
	}
	if err := write(op.at(), payload, 0o644); err != nil {
		return "", err
	}
	return "applied", nil
}

// longestWrite is how long a temporary file may still be somebody's work.
const longestWrite = time.Minute

// dropLeftovers deletes what killed writes of the file at path left next to it.
// The name alone is no proof, so one goes only when ours says that the content is
// what was being written, or as much of it as got there.
func dropLeftovers(path string, ours func(data []byte) bool) {
	for _, left := range atomicfile.Leftovers(path) {
		if info, err := os.Lstat(left); err != nil || time.Since(info.ModTime()) < longestWrite {
			continue // another run may be about to rename it
		}
		if now, err := readVersion(left); err == nil && ours(now.data) {
			_ = os.Remove(left) // harmless where it is
		}
	}
}

// isSettingsFile picks the files KaikiDE itself rewrites in its own directory,
// anim.json at every theme switch for one. The guard does not record what it
// writes there, and a rollback has to tell such a rewrite from the user's edit.
func (s *Service) isSettingsFile(op packOp) bool {
	return op.owned() && filepath.Dir(op.dst) == filepath.Join(s.deps.ConfigDir, "kaiki")
}

// packWriteGuard keeps a config the user wrote as <file>.kaiki-backup before a
// pack replaces it, on top of the snapshot, the same way theme targets do; the
// ledger of what KaikiDE wrote is the one theme switches keep. KaikiDE's own
// directories and the pack font directory are written directly.
func (s *Service) packWriteGuard() *writeguard.Guard {
	ledger := ""
	if s.deps.StateDir != "" {
		ledger = filepath.Join(s.deps.StateDir, "written.json")
	}
	return writeguard.New(ledger, []string{
		filepath.Join(s.deps.ConfigDir, "kaiki"),
		s.dataDir(),
		s.deps.StateDir,
		filepath.Join(s.userShareDir(), "fonts", "kaiki"),
	})
}

func buildPackPayload(op packOp) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Clean(op.src))
	if err != nil {
		return nil, fmt.Errorf("read pack file %s: %w", op.src, err)
	}
	if !op.mergeLines {
		return raw, nil
	}
	existing, err := os.ReadFile(filepath.Clean(op.dst))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return mergePackageList(nil, raw), nil
		}
		return nil, fmt.Errorf("read existing package list %s: %w", op.dst, err)
	}
	return mergePackageList(existing, raw), nil
}

func mergePackageList(existing, incoming []byte) []byte {
	seen := make(map[string]struct{})
	var lines []string
	for _, line := range listLines(existing) {
		seen[line] = struct{}{}
	}
	for _, line := range listLines(incoming) {
		if _, ok := seen[line]; !ok {
			lines = append(lines, line)
		}
	}
	return appendListLines(existing, lines)
}

// listLines are the lines of a package list, each once, blank ones left out.
func listLines(raw []byte) []string {
	var lines []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return lines
}

// appendListLines leaves what is in the list byte for byte, so that taking the
// lines out again gives the user's file back.
func appendListLines(existing []byte, lines []string) []byte {
	if len(lines) == 0 {
		return existing
	}
	out := slices.Clone(existing)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return append(out, strings.Join(lines, "\n")+"\n"...)
}
