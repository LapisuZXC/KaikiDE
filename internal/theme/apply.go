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
)

// ApplyOptions controls theme application behavior.
type ApplyOptions struct {
	DryRun   bool
	NoNotify bool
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
	// Backups lists the copies kept of user configs that targets replaced.
	Backups []string `json:"backups,omitempty"`
}

type targetEnv struct {
	deps        Deps
	iconTheme   string
	cursor      string
	wallpaper   string
	themeIDs    []string
	waylandLive bool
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
	resolved, err := s.Load(id)
	if err != nil {
		return ApplyReport{}, err
	}
	if v := Validate(resolved); !v.Valid {
		return ApplyReport{}, fmt.Errorf("%w: %s: %s", ErrInvalidTheme, id, strings.Join(v.Errors, "; "))
	}

	st := s.LoadState()
	env := s.buildTargetEnv(resolved, st)
	results := runTargets(ctx, userTargets(env, allTargets()), resolved, env, opts.DryRun)

	rep := summarizeReport(resolved, opts.DryRun, results)
	rep.Backups = env.guard.TakeBackups()
	if opts.DryRun {
		return rep, nil
	}

	if err := s.persistAppliedState(st, resolved.ID, env.wallpaper); err != nil {
		return rep, err
	}
	if env.waylandLive && !opts.NoNotify && s.deps.Runner != nil {
		s.sendThemeNotification(ctx, resolved, env)
	}
	return rep, nil
}

func (s *Service) persistAppliedState(st State, themeID, wallpaper string) error {
	st.Theme = themeID
	if wallpaper != "" {
		if st.Wallpapers == nil {
			st.Wallpapers = make(map[string]string)
		}
		st.Wallpapers[themeID] = wallpaper
	}
	return s.SaveState(st)
}

func (s *Service) buildTargetEnv(t ResolvedTheme, st State) targetEnv {
	wp := st.Wallpapers[t.ID]
	if wp != "" {
		if _, err := os.Stat(wp); err != nil {
			wp = ""
		}
	}
	if wp == "" {
		for _, root := range []string{s.deps.DataDir, s.deps.SystemDataDir} {
			if root == "" {
				continue
			}
			if wp = findFirstWallpaper(filepath.Join(root, "wallpapers", t.ID), t.DefaultWallpaper); wp != "" {
				break
			}
		}
	}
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
		wg.Add(1)
		go func(idx int, cur target) {
			defer wg.Done()
			start := time.Now()
			err := cur.Apply(ctx, t, env)
			dur := time.Since(start).Milliseconds()
			if err != nil {
				results[idx] = TargetResult{Name: cur.Name(), Status: "failed", DurationMS: dur, Error: err.Error()}
				return
			}
			results[idx] = TargetResult{Name: cur.Name(), Status: "applied", DurationMS: dur}
		}(i, tgt)
	}
	wg.Wait()
	return results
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
		obsidianTarget{},
		firefoxTarget{},
		chromiumTarget{},
		telegramTarget{},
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

func findFirstWallpaper(dir, preferred string) string {
	if isSafeFilename(preferred) {
		cand := filepath.Join(dir, preferred)
		if pathExists(cand) {
			return cand
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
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
