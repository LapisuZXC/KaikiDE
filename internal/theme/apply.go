package theme

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

// ApplyOptions controls theme application behavior.
type ApplyOptions struct {
	DryRun   bool
	NoNotify bool
	// SyncHypr, when set, runs once the theme's Hyprland file is written and
	// before Hyprland reads it. It writes what else changes with the theme and
	// says whether it has reloaded Hyprland, so that a switch needs one reload.
	SyncHypr func(ctx context.Context, t ResolvedTheme) (reloaded bool)
}

// TargetResult describes the outcome of applying a theme to a single target.
type TargetResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
	// Detail says why a target was skipped when the reason is a setting, not
	// a missing app.
	Detail string `json:"detail,omitempty"`
}

// ApplyReport aggregates results of applying a theme across all targets.
type ApplyReport struct {
	ThemeID string         `json:"theme_id"`
	Short   string         `json:"short"`
	Variant string         `json:"variant"`
	DryRun  bool           `json:"dry_run"`
	Applied int            `json:"applied"`
	Skipped int            `json:"skipped"`
	Failed  int            `json:"failed"`
	Results []TargetResult `json:"results"`
	// Backups lists the copies kept of user configs that targets replaced, and
	// of a damaged state.json.
	Backups []string `json:"backups,omitempty"`
	// Warnings lists what went wrong without stopping the switch.
	Warnings []string `json:"warnings,omitempty"`
}

type targetEnv struct {
	deps        Deps
	iconTheme   string
	cursor      string
	wallpaper   string
	themeIDs    []string
	waylandLive bool
	syncHypr    func(context.Context, ResolvedTheme) bool
	// guard writes files outside KaikiDE's own directories; nil writes directly.
	guard *writeguard.Guard
}

// writeFile is how a target writes a file: a config the user wrote is kept as
// <name>.kaiki-backup before it is replaced (see newWriteGuard).
func (e targetEnv) writeFile(path string, data []byte) error {
	if e.guard == nil {
		return writeFileAtomic(path, data)
	}
	return e.guard.Write(path, data, 0o600)
}

type target interface {
	Name() string
	Available(env targetEnv) bool
	Apply(ctx context.Context, t ResolvedTheme, env targetEnv) error
}

// Apply validates a theme, applies all available targets in parallel, and persists state.
func (s *Service) Apply(ctx context.Context, targetArg string, opts ApplyOptions) (ApplyReport, error) {
	id, err := s.ResolveTargetID(targetArg)
	if err != nil {
		return ApplyReport{}, err
	}
	_, op := trace.Start(ctx, "theme", "load")
	resolved, err := s.Load(id)
	op.End(err)
	if err != nil {
		return ApplyReport{}, err
	}
	if v := Validate(resolved); !v.Valid {
		return ApplyReport{}, fmt.Errorf("%w: %s: %s", ErrInvalidTheme, id, strings.Join(v.Errors, "; "))
	}

	_, op = trace.Start(ctx, "theme", "prepare")
	env := s.buildTargetEnv(resolved, s.LoadState())
	env.syncHypr = opts.SyncHypr
	op.End(nil)
	results := runTargets(ctx, userTargets(env, allTargets()), resolved, env, opts.DryRun)

	rep := summarizeReport(resolved, opts.DryRun, results)
	rep.Backups = env.guard.TakeBackups()
	if opts.DryRun {
		return rep, nil
	}

	_, op = trace.Start(ctx, "theme", "save-state")
	err = s.saveSwitch(&rep, env.wallpaper)
	op.End(err)
	if err != nil {
		return rep, err
	}
	if env.waylandLive && !opts.NoNotify && s.deps.Runner != nil {
		s.sendThemeNotification(ctx, resolved, env)
	}
	return rep, nil
}

// saveSwitch records the switch rep describes.
func (s *Service) saveSwitch(rep *ApplyReport, wallpaper string) error {
	// The state is about to stop naming the theme in use until now. Without the
	// copy that theme needs an import, which is no reason to leave the desktop
	// half switched.
	if _, err := s.AdoptMoved(); err != nil {
		rep.Warnings = append(rep.Warnings, err.Error())
	}
	backup, err := s.persistAppliedState(rep.ThemeID, wallpaper)
	if err != nil {
		return err
	}
	if backup != "" {
		rep.Backups = append(rep.Backups, backup)
	}
	return nil
}

// persistAppliedState returns the copy kept of a damaged state.json, if any.
func (s *Service) persistAppliedState(themeID, wallpaper string) (backup string, err error) {
	return s.updateState(func(st *State) {
		st.Theme = themeID
		if wallpaper != "" {
			st.Wallpapers[themeID] = wallpaper
		}
	})
}

func (s *Service) buildTargetEnv(t ResolvedTheme, st State) targetEnv {
	wp := s.wallpaperFor(t, st.Wallpapers[t.ID])
	ids, _ := s.DiscoverIDs()
	return targetEnv{
		deps:        s.deps,
		iconTheme:   pickIconTheme(s.deps.HomeDir, t.IconThemes, t.Variant == "light"),
		cursor:      t.Cursor,
		wallpaper:   wp,
		themeIDs:    ids,
		waylandLive: s.deps.WaylandDisplay != "",
		guard:       newWriteGuard(s.deps),
	}
}

func runTargets(ctx context.Context, targets []target, t ResolvedTheme, env targetEnv, dryRun bool) []TargetResult {
	results := make([]TargetResult, len(targets))
	restart := -1
	var wg sync.WaitGroup
	for i, tgt := range targets {
		if errTgt, isErr := tgt.(errorTarget); isErr {
			results[i] = TargetResult{Name: errTgt.Name(), Status: "failed", Error: errTgt.err.Error()}
			continue
		}
		if _, isOff := tgt.(offTarget); isOff {
			results[i] = TargetResult{Name: tgt.Name(), Status: "skipped", Detail: offDetail}
			continue
		}
		if !tgt.Available(env) {
			results[i] = TargetResult{Name: tgt.Name(), Status: "skipped"}
			continue
		}
		if dryRun {
			results[i] = TargetResult{Name: tgt.Name(), Status: "dry-run"}
			continue
		}
		if _, last := tgt.(telegramRestartTarget); last {
			restart = i
			continue
		}
		wg.Go(func() { results[i] = runTarget(ctx, tgt, t, env) })
	}
	wg.Wait()
	if restart >= 0 {
		// Telegram reads at its start what the other targets have written.
		results[restart] = runTarget(ctx, targets[restart], t, env)
	}
	return results
}

func runTarget(ctx context.Context, tgt target, t ResolvedTheme, env targetEnv) TargetResult {
	start := time.Now()
	ctx, op := trace.Start(ctx, "theme-target", stepName(tgt))
	err := tgt.Apply(ctx, t, env)
	op.End(err)
	res := TargetResult{Name: tgt.Name(), Status: "applied", DurationMS: time.Since(start).Milliseconds()}
	if err != nil {
		res.Status, res.Error = "failed", err.Error()
	}
	return res
}

func summarizeReport(t ResolvedTheme, dryRun bool, results []TargetResult) ApplyReport {
	rep := ApplyReport{
		ThemeID: t.ID,
		Short:   t.Short,
		Variant: t.Variant,
		DryRun:  dryRun,
		Results: results,
	}
	for _, r := range results {
		switch r.Status {
		case "applied":
			rep.Applied++
		case "skipped":
			rep.Skipped++
		case "failed":
			rep.Failed++
		}
	}
	return rep
}

func (s *Service) sendThemeNotification(ctx context.Context, t ResolvedTheme, env targetEnv) {
	if _, err := s.deps.LookPath("notify-send"); err != nil {
		return
	}
	mode := "Dark"
	if t.Variant == "light" {
		mode = "Light"
	}
	title := fmt.Sprintf("%s %s", t.IconGlyph, t.Label)
	body := fmt.Sprintf("Palette %s (%s) · Icons: %s · Cursor: %s", t.Short, mode, env.iconTheme, env.cursor)
	// kaikid plays the theme-switch sound; the hint keeps the notification
	// from adding the ordinary one on top.
	_, _, _ = s.deps.Runner.Run(ctx, "notify-send", "-a", "kaiki-theme", "-h", "boolean:suppress-sound:true", title, body)
}

func allTargets() []target {
	return []target{
		hyprlandTarget{},
		hyprlockTarget{},
		waybarTarget{},
		swayncTarget{},
		rofiTarget{},
		kittyTarget{},
		tmuxTarget{},
		neovimTarget{},
		shellTarget{},
		gtkTarget{},
		qtTarget{},
		fontconfigTarget{},
		fcitx5Target{},
		obsidianTarget{},
		firefoxTarget{},
		chromiumTarget{},
		telegramTarget{},
		telegramRestartTarget{},
		learnHarnessTarget{},
		readersTarget{},
		wallpaperTarget{},
		loginTarget{},
	}
}

func (e targetEnv) hasBin(name string) bool {
	if e.deps.LookPath == nil {
		return false
	}
	_, err := e.deps.LookPath(name)
	return err == nil
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func pickIconTheme(home string, candidates []string, isLight bool) string {
	roots := []string{"/usr/share/icons"}
	if home != "" {
		roots = append([]string{filepath.Join(home, ".local", "share", "icons")}, roots...)
	}
	for _, name := range candidates {
		for _, root := range roots {
			if pathExists(filepath.Join(root, name, "index.theme")) {
				return name
			}
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	if isLight {
		return "Papirus-Light"
	}
	return "Papirus-Dark"
}

func isSafeFilename(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) || hasControlChar(name) {
		return false
	}
	return filepath.Base(name) == name
}

// hasControlChar reports whether s could break out of a line, in a config that
// has no quoting or in a terminal.
func hasControlChar(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}

func signalProcessByName(procDir, comm string, sigs []syscall.Signal, signaler SignalSender) {
	if signaler == nil || procDir == "" {
		return
	}
	for _, pid := range findPIDsByComm(procDir, comm) {
		for _, sig := range sigs {
			_ = signaler.SignalPID(pid, sig)
		}
	}
}

func findPIDsByComm(procDir, comm string) []int {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil
	}
	root, err := os.OpenRoot(procDir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()

	var pids []int
	for _, e := range entries {
		pid, convErr := strconv.Atoi(e.Name())
		if !e.IsDir() || convErr != nil || pid <= 0 {
			continue
		}
		if raw, readErr := root.ReadFile(filepath.Join(e.Name(), "comm")); readErr == nil && strings.TrimSpace(string(raw)) == comm {
			pids = append(pids, pid)
		}
	}
	return pids
}
