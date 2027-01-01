package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
)

// Service orchestrates declarative KaikiDE deployment, status reporting, and rollback.
type Service struct {
	deps Deps
	// beforeStage lets a test stop a pack removal, or an apply, between two stages.
	beforeStage func(stage string) error
	lockWait    time.Duration
	// fontCacheWait limits fc-cache.
	fontCacheWait time.Duration
}

// New constructs a Service with safe defaults applied to Deps.
func New(deps Deps) *Service {
	if deps.OMBRepo == "" {
		deps.OMBRepo = defaultOMBRepo
	}
	if deps.LookPath == nil {
		deps.LookPath = exec.LookPath
	}
	return &Service{deps: deps, lockWait: defaultLockWait, fontCacheWait: defaultFontCacheWait}
}

func (s *Service) backupsDir() string {
	base := s.deps.DataDir
	if base == "" {
		base = filepath.Join(s.deps.HomeDir, ".local", "share", "kaiki")
	}
	return filepath.Join(base, "deploy", "backups")
}

func (s *Service) profileStatePath() string {
	return filepath.Join(s.deps.ConfigDir, "kaiki", "generated", "profile.json")
}

// managedTargetPaths lists the files this run may write, for the snapshot. Shell rc files are
// included only when their opt-in step runs: snapshotting an untouched rc file would let
// rollback revert, or delete, edits the user made after the deploy.
func (s *Service) managedTargetPaths(opts ApplyOptions) []string {
	paths := []string{
		s.hyprGeneratedPath(),
		s.profileStatePath(),
		s.pluginStore().BarFile,
	}
	paths = append(paths, s.shellPaths(opts.Shells)...)
	if opts.Autostart {
		paths = append(paths, filepath.Join(s.deps.HomeDir, ".bash_profile"))
	}
	if hp := s.hypridlePath(); hypridle.Generated(hp) {
		paths = append(paths, hp)
	}
	if ep := s.editorEnvPath(); editorEnvGenerated(ep) {
		paths = append(paths, ep)
	}
	paths = append(paths, s.missingDefaultPaths()...)
	return paths
}

// Apply snapshots existing files and applies the requested KaikiDE profiles.
func (s *Service) Apply(ctx context.Context, opts ApplyOptions) (ApplyReport, error) {
	if s.deps.HomeDir == "" || s.deps.ConfigDir == "" {
		return ApplyReport{}, ErrInvalidHome
	}
	return runLocked(ctx, s, opts.DryRun, opts.Shown, nil, func(dryRun bool) (ApplyReport, error) {
		opts := opts
		opts.DryRun = dryRun
		return s.applyProfiles(ctx, opts)
	})
}

func (s *Service) applyProfiles(ctx context.Context, opts ApplyOptions) (ApplyReport, error) {
	profiles, err := ParseProfiles(opts.Profiles)
	if err != nil {
		return ApplyReport{}, err
	}
	if login := LoginShell(s.deps.LoginShell); opts.Autostart && login != Bash {
		opts.Autostart = false
		opts.autostartUnread = fmt.Sprintf("TTY1 autostart needs bash and your login shell is %s; use the login screen: kaiki login enable", login)
	}
	if err := s.checkFences(opts); err != nil {
		return ApplyReport{}, err
	}
	rep := ApplyReport{Profiles: profiles, DryRun: opts.DryRun}
	if !opts.DryRun {
		snapID, capErr := captureSnapshot(s.backupsDir(), s.now(), s.deps.HomeDir, profiles, plainTargets(s.managedTargetPaths(opts)))
		if capErr != nil {
			return rep, capErr
		}
		rep.SnapshotID = snapID
	}

	err = s.applyFiles(ctx, profiles, opts, &rep)
	// Also after a failure: the files written before it are KaikiDE's.
	if err = errors.Join(err, s.RecordWritten(rep.SnapshotID)); err != nil {
		return rep, err
	}
	s.applyHooksAndUnits(ctx, opts, &rep)
	return rep, nil
}

func (s *Service) applyFiles(ctx context.Context, profiles []string, opts ApplyOptions, rep *ApplyReport) error {
	if err := s.applyShell(ctx, opts, rep); err != nil {
		return err
	}
	if err := s.applyGeneratedFiles(profiles, opts.DryRun, rep); err != nil {
		return err
	}
	return s.applyDefaultBundle(opts.DryRun, rep)
}

func (s *Service) applyShell(ctx context.Context, opts ApplyOptions, rep *ApplyReport) error {
	if err := s.applyBash(ctx, opts, rep); err != nil {
		return err
	}
	if slices.Contains(opts.Shells, Zsh) {
		if err := s.applyZshrc(opts.DryRun, rep); err != nil {
			return err
		}
	}
	if slices.Contains(opts.Shells, Fish) {
		if err := s.applyFish(opts.DryRun, rep); err != nil {
			return err
		}
	}
	if opts.autostartUnread != "" {
		rep.Actions = append(rep.Actions, ActionResult{Name: "bash-profile", Status: "skipped", Detail: opts.autostartUnread})
		return nil
	}
	if !opts.Autostart {
		rep.Actions = append(rep.Actions, optInSkipped("bash-profile", "--with-autostart"))
		return nil
	}
	return s.applyBashProfile(opts.DryRun, rep)
}

func optInSkipped(name, flag string) ActionResult {
	return ActionResult{Name: name, Status: "skipped", Detail: "opt-in: " + flag}
}

func (s *Service) applyBash(ctx context.Context, opts ApplyOptions, rep *ApplyReport) error {
	if !slices.Contains(opts.Shells, Bash) {
		flag := "--with-shell"
		if len(opts.Shells) > 0 {
			flag += "=bash"
		}
		rep.Actions = append(rep.Actions, optInSkipped("oh-my-bash", flag), optInSkipped("bashrc", flag))
		return nil
	}
	if opts.SkipOMB {
		rep.Actions = append(rep.Actions, ActionResult{Name: "oh-my-bash", Status: "skipped"})
		return s.applyBashrc(opts.DryRun, rep)
	}
	cloned, status, err := ensureOMB(ctx, s.deps.HomeDir, s.deps.OMBRepo, s.deps.Runner, s.deps.LookPath, opts.DryRun)
	act := ActionResult{Name: "oh-my-bash", Status: status, Path: filepath.Join(s.deps.HomeDir, ".oh-my-bash")}
	if err != nil {
		act.Error = err.Error()
		rep.Actions = append(rep.Actions, act)
		return err
	}
	rep.Actions = append(rep.Actions, act)
	rep.OMBCloned = cloned
	if cloned && rep.SnapshotID != "" {
		if err := updateSnapshotOMBCloned(s.backupsDir(), rep.SnapshotID, true); err != nil {
			return err
		}
	}
	return s.applyBashrc(opts.DryRun, rep)
}

func (s *Service) applyBashrc(dryRun bool, rep *ApplyReport) error {
	f := s.bashrcFence()
	content, _, err := f.read()
	if err != nil {
		return err
	}
	updated, err := f.upsert(content, kaikiShellBlock())
	if err != nil {
		return err
	}
	return writeOrDryRun("bashrc", f.path, []byte(updated), dryRun, rep)
}

func (s *Service) applyGeneratedFiles(profiles []string, dryRun bool, rep *ApplyReport) error {
	if err := writeOrDryRun("hypr-generated", s.hyprGeneratedPath(), s.renderHypr(), dryRun, rep); err != nil {
		return err
	}

	if err := s.applyHypridleConfig(dryRun, rep); err != nil {
		return err
	}
	if err := s.applyEditorEnv(dryRun, rep); err != nil {
		return err
	}

	profileData, err := marshalProfileState(profiles, s.deps.Version)
	if err != nil {
		return err
	}
	if err := writeOrDryRun("profile-state", s.profileStatePath(), profileData, dryRun, rep); err != nil {
		return err
	}
	s.applyPluginBar(dryRun, rep)

	if hasProfile(profiles, ProfileExtras) {
		// The profile's one file, extras.json, flagged the removed watermark
		// and was never read. The name stays accepted for one release so an
		// install script that passes it keeps working.
		rep.Actions = append(rep.Actions, ActionResult{
			Name:   "extras-profile",
			Status: "skipped",
			Detail: "deprecated: the extras profile does nothing since 0.5 and its name will be removed",
		})
	}
	return nil
}

// applyPluginBar writes the Waybar file of the plugin buttons. It exists
// even with no plugins, as an empty group, so the include in the starter
// Waybar config always finds it. A plugins.json that does not parse must not
// fail the install of the desktop: the step is reported as skipped, and
// Waybar only warns about an include it cannot find.
func (s *Service) applyPluginBar(dryRun bool, rep *ApplyReport) {
	store := s.pluginStore()
	act := ActionResult{Name: "waybar-plugins", Status: "dry-run", Path: store.BarFile}
	if !dryRun {
		act.Status = "applied"
		if _, err := store.SyncBar(); err != nil {
			act.Status, act.Detail = "skipped", err.Error()
		}
	}
	rep.Actions = append(rep.Actions, act)
}

func writeOrDryRun(name, path string, data []byte, dryRun bool, rep *ApplyReport) error {
	if dryRun {
		rep.Actions = append(rep.Actions, ActionResult{Name: name, Status: "dry-run", Path: path})
		return nil
	}
	if err := writeAtomic(path, data, 0o644); err != nil {
		rep.Actions = append(rep.Actions, ActionResult{Name: name, Status: "failed", Path: path, Error: err.Error()})
		return err
	}
	rep.Actions = append(rep.Actions, ActionResult{Name: name, Status: "applied", Path: path})
	return nil
}

func marshalProfileState(profiles []string, version string) ([]byte, error) {
	payload := struct {
		Profiles  []string `json:"profiles"`
		Version   string   `json:"version,omitempty"`
		UpdatedAt string   `json:"updated_at"`
	}{
		Profiles:  profiles,
		Version:   version,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal profile state: %w", err)
	}
	return append(raw, '\n'), nil
}

func (s *Service) applyHooksAndUnits(ctx context.Context, opts ApplyOptions, rep *ApplyReport) {
	runHook(ctx, "theme", s.deps.ApplyTheme, opts.DryRun, rep)
	runHook(ctx, "anim", s.deps.ApplyAnim, opts.DryRun, rep)
	s.applySystemdUnits(ctx, opts, rep)
}

func runHook(ctx context.Context, name string, fn func(context.Context, bool) error, dryRun bool, rep *ApplyReport) {
	if fn == nil {
		rep.Actions = append(rep.Actions, ActionResult{Name: name, Status: "skipped"})
		return
	}
	if err := fn(ctx, dryRun); err != nil {
		rep.Actions = append(rep.Actions, ActionResult{Name: name, Status: "failed", Error: err.Error()})
		return
	}
	status := "applied"
	if dryRun {
		status = "dry-run"
	}
	rep.Actions = append(rep.Actions, ActionResult{Name: name, Status: status})
}

func (s *Service) applySystemdUnits(ctx context.Context, opts ApplyOptions, rep *ApplyReport) {
	if opts.SkipSystemd || s.deps.Runner == nil {
		rep.Actions = append(rep.Actions, ActionResult{Name: "systemd", Status: "skipped"})
		return
	}
	if _, err := s.deps.LookPath("systemctl"); err != nil {
		rep.Actions = append(rep.Actions, ActionResult{Name: "systemd", Status: "skipped", Detail: "systemctl not found"})
		return
	}
	if !s.unitFilesPresent() {
		rep.Actions = append(rep.Actions, ActionResult{Name: "systemd", Status: "skipped", Detail: "unit files not installed"})
		return
	}
	units := s.targetSystemdUnits()
	detail := strings.Join(units, " ")
	if opts.DryRun {
		rep.Actions = append(rep.Actions, ActionResult{Name: "systemd", Status: "dry-run", Detail: detail})
		return
	}
	enableArgs := append([]string{"--user", "enable"}, units...)
	if _, errOut, err := s.deps.Runner.Run(ctx, "systemctl", enableArgs...); err != nil {
		rep.Actions = append(rep.Actions, ActionResult{Name: "systemd", Status: "skipped", Detail: strings.TrimSpace(errOut)})
		return
	}
	if s.deps.RuntimeDir != "" {
		if _, err := os.Stat(filepath.Join(s.deps.RuntimeDir, "bus")); err == nil {
			_, _, _ = s.deps.Runner.Run(ctx, "systemctl", "--user", "daemon-reload")
			restartArgs := append([]string{"--user", s.restartVerb(ctx)}, units...)
			_, _, _ = s.deps.Runner.Run(ctx, "systemctl", restartArgs...)
		}
	}
	rep.Actions = append(rep.Actions, ActionResult{Name: "systemd", Status: "applied", Detail: detail})
}

// restartVerb picks how deploy restarts the units. Without a graphical session (an
// install from a TTY or over ssh) it only refreshes what already runs: a kaikid
// started there has no compositor in its environment and would keep serving the
// next session that way.
func (s *Service) restartVerb(ctx context.Context) string {
	if s.deps.WaylandDisplay != "" {
		return "restart"
	}
	if _, _, err := s.deps.Runner.Run(ctx, "systemctl", "--user", "--quiet", "is-active", "graphical-session.target"); err == nil {
		return "restart"
	}
	return "try-restart"
}

func (s *Service) unitFilesPresent() bool {
	return s.hasUnitFile("kaikid.service")
}

func (s *Service) hasUnitFile(unit string) bool {
	candidates := []string{
		filepath.Join("/usr/lib/systemd/user", unit),
		filepath.Join(s.deps.ConfigDir, "systemd", "user", unit),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func (s *Service) targetSystemdUnits() []string {
	units := []string{"kaikid.service", "kaiki-shell.service"}
	if s.hasUnitFile("hypridle.service") {
		units = append(units, "hypridle.service")
	}
	return units
}

// Rollback restores backed-up user files from the specified or latest snapshot.
// With opts.All it undoes every run instead; see rollbackAll.
func (s *Service) Rollback(ctx context.Context, opts RollbackOptions) (RollbackReport, error) {
	if s.deps.HomeDir == "" || s.deps.ConfigDir == "" {
		return RollbackReport{}, ErrInvalidHome
	}
	return runLocked(ctx, s, opts.DryRun, opts.Shown, nil, func(dryRun bool) (RollbackReport, error) {
		opts := opts
		opts.DryRun = dryRun
		return s.rollBack(ctx, opts)
	})
}

func (s *Service) rollBack(ctx context.Context, opts RollbackOptions) (RollbackReport, error) {
	if opts.All {
		return s.rollbackAll(ctx, opts.DryRun)
	}
	snapID := strings.TrimSpace(opts.SnapshotID)
	if snapID == "" {
		ids, err := listSnapshots(s.backupsDir())
		if err != nil {
			return RollbackReport{}, err
		}
		if len(ids) == 0 {
			return RollbackReport{}, ErrNoSnapshots
		}
		snapID = ids[len(ids)-1]
	}
	rep, err := s.restoreSnapshot(ctx, snapID, opts.DryRun)
	if err == nil && !opts.DryRun {
		// Both files follow choices made since the snapshot, which has them as
		// they were.
		_, hyprErr := s.SyncHypr()
		err = errors.Join(s.resyncPluginBar(), hyprErr)
	}
	return rep, err
}

// resyncPluginBar brings the bar file in line with the plugins a rollback
// left installed. The snapshot restores the file as it was before the run,
// but plugins switched on or off since then are not in it. A file the
// rollback removed stays removed: it did not exist before.
func (s *Service) resyncPluginBar() error {
	store := s.pluginStore()
	if _, statErr := os.Lstat(store.BarFile); statErr == nil {
		_, err := store.SyncBar()
		return err
	}
	return nil
}

// Status inspects deployed profile state, shell fencing, snapshots, systemd units, and core fonts.
func (s *Service) Status(ctx context.Context) (StatusReport, error) {
	if s.deps.HomeDir == "" || s.deps.ConfigDir == "" {
		return StatusReport{}, ErrInvalidHome
	}
	sysEnabled := map[string]bool{
		"kaikid.service":      s.isUnitEnabled("kaikid.service"),
		"kaiki-shell.service": s.isUnitEnabled("kaiki-shell.service"),
	}
	if s.hasUnitFile("hypridle.service") {
		sysEnabled["hypridle.service"] = s.isUnitEnabled("hypridle.service")
	}
	rep := StatusReport{
		OMBInstalled:   isOMBInstalled(s.deps.HomeDir),
		SystemdEnabled: sysEnabled,
		Fonts:          s.probeFonts(ctx),
	}
	if raw, err := os.ReadFile(filepath.Clean(s.profileStatePath())); err == nil {
		var ps struct {
			Profiles []string `json:"profiles"`
		}
		if json.Unmarshal(raw, &ps) == nil && len(ps.Profiles) > 0 {
			rep.Configured = true
			rep.Profiles = ps.Profiles
		}
	}
	s.shellStatus(&rep)
	if ids, err := listSnapshots(s.backupsDir()); err == nil && len(ids) > 0 {
		rep.SnapshotCount = len(ids)
		rep.LatestSnapshot = ids[len(ids)-1]
	}
	return rep, nil
}

func (s *Service) shellStatus(rep *StatusReport) {
	if content, _, err := s.bashrcFence().read(); err == nil {
		rep.BashrcFenced = hasFencedBlock(content)
	}
	if content, _, err := s.zshrcFence().read(); err == nil {
		rep.ZshrcFenced = hasFencedBlock(content)
	}
	if there, err := exists(s.fishPath()); err == nil {
		rep.FishConfigured = there && editorEnvGenerated(s.fishPath())
	}
}

func (s *Service) isUnitEnabled(unit string) bool {
	p := filepath.Join(s.deps.ConfigDir, "systemd", "user", "graphical-session.target.wants", unit)
	_, err := os.Lstat(p)
	return err == nil
}

func (s *Service) probeFonts(ctx context.Context) map[string]string {
	if s.deps.Runner == nil {
		return nil
	}
	if _, err := s.deps.LookPath("fc-match"); err != nil {
		return nil
	}
	queries := []string{"JetBrainsMono Nerd Font", "Noto Sans CJK JP"}
	out := make(map[string]string, len(queries))
	for _, q := range queries {
		stdout, _, err := s.deps.Runner.Run(ctx, "fc-match", "-f", "%{family}", q)
		if err == nil && strings.TrimSpace(stdout) != "" {
			out[q] = strings.TrimSpace(stdout)
		}
	}
	return out
}
