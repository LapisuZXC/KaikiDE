package anim

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dirlock"
)

var errPluginLoadFailed = errors.New("hyprimate plugin load failed")

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	return atomicfile.Write(path, data, perm)
}

var suppressMaximizeRe = regexp.MustCompile(`suppress_event\s*=\s*["']maximize["']`)

// StatusReport describes the current animation engine, ABI stamp, and hyprimate plugin state.
type StatusReport struct {
	Config               Config     `json:"config"`
	Resolution           Resolution `json:"resolution"`
	PluginLoaded         bool       `json:"plugin_loaded"`
	SuppressMaximizeRule bool       `json:"suppress_maximize_rule"`
	HyprimateErrors      []string   `json:"hyprimate_errors,omitempty"`
	OutputLuaPath        string     `json:"output_lua_path"`
	// Sources names the layer each field of Config comes from. The caller
	// fills it from Service.Sources, which needs the active theme.
	Sources origin.Sources `json:"sources,omitempty"`
}

// ApplyOptions controls how animations are applied.
type ApplyOptions struct {
	DryRun       bool
	Quiet        bool
	ReloadPlugin bool
}

// ApplyReport summarizes animations.lua generation and live Hyprland application.
type ApplyReport struct {
	Config        Config     `json:"config"`
	Resolution    Resolution `json:"resolution"`
	OutputLuaPath string     `json:"output_lua_path"`
	DryRun        bool       `json:"dry_run"`
	Written       bool       `json:"written"`
	PluginAction  string     `json:"plugin_action,omitempty"`
	Reloaded      bool       `json:"reloaded"`
	Notified      bool       `json:"notified"`
}

// Status returns a diagnostic snapshot of the animation engine, ABI, and hyprimate invariants.
func (s *Service) Status(ctx context.Context) (StatusReport, error) {
	cfg, err := s.LoadConfig()
	if err != nil {
		return StatusReport{}, err
	}
	res := s.ResolveEngine(ctx, cfg)
	loaded := false
	var hyprimateErrs []string
	if s.deps.WaylandDisplay != "" && s.deps.Hypr != nil {
		loaded = s.isHyprimateLoaded(ctx)
		hyprimateErrs = s.collectHyprimateConfigErrors(ctx)
	}
	return StatusReport{
		Config:               cfg,
		Resolution:           res,
		PluginLoaded:         loaded,
		SuppressMaximizeRule: s.hasSuppressMaximizeRule(),
		HyprimateErrors:      hyprimateErrs,
		OutputLuaPath:        s.OutputLuaPath(),
	}, nil
}

// Apply validates config, resolves engine with ABI fallback, writes animations.lua, and reloads Hyprland.
func (s *Service) Apply(ctx context.Context, opts ApplyOptions) (ApplyReport, error) {
	cfg, err := s.LoadConfig()
	if err != nil {
		return ApplyReport{}, err
	}
	res := s.ResolveEngine(ctx, cfg)
	if !opts.DryRun {
		res = s.withGaze(cfg, res)
	}
	luaSrc := RenderAnimationsLua(cfg, res)
	outPath := s.OutputLuaPath()

	rep := ApplyReport{
		Config:        cfg,
		Resolution:    res,
		OutputLuaPath: outPath,
		DryRun:        opts.DryRun,
	}
	if opts.DryRun {
		return rep, nil
	}
	if outPath == "" {
		return rep, fmt.Errorf("%w: cache directory is not configured", ErrInvalidConfig)
	}
	changed, err := replaceFile(outPath, luaSrc)
	if err != nil {
		return rep, fmt.Errorf("write animations.lua: %w", err)
	}
	rep.Written = true
	rep.Notified = s.maybeNotifyFallback(ctx, res, opts.Quiet)

	if s.deps.WaylandDisplay != "" && s.deps.Hypr != nil {
		action, syncErr := s.syncLiveHyprland(ctx, res, opts.ReloadPlugin, changed)
		rep.PluginAction = action
		if syncErr != nil {
			if errors.Is(syncErr, errPluginLoadFailed) {
				return s.fallbackToNativeOnLoadError(ctx, cfg, outPath, rep, opts.Quiet, syncErr)
			}
			return rep, syncErr
		}
		rep.Reloaded = true
	}
	return rep, nil
}

// replaceFile writes content to path and tells whether that changed anything.
func replaceFile(path, content string) (changed bool, err error) {
	before, readErr := os.ReadFile(filepath.Clean(path))
	changed = readErr != nil || string(before) != content
	return changed, writeFileAtomic(path, []byte(content), 0o600)
}

// planApply is the report of a dry run that would put cfg in force.
func (s *Service) planApply(ctx context.Context, cfg Config) ApplyReport {
	return ApplyReport{
		Config:        cfg,
		Resolution:    s.ResolveEngine(ctx, cfg),
		OutputLuaPath: s.OutputLuaPath(),
		DryRun:        true,
	}
}

// ApplyThemePreset resolves the preset for themeID (saved user override first, otherwise themeDefault), saves it, and applies it to Hyprland.
func (s *Service) ApplyThemePreset(ctx context.Context, themeID string, themeDefault ThemePreset, opts ApplyOptions) (ApplyReport, error) {
	if err := themeDefault.Validate(); err != nil {
		return ApplyReport{}, err
	}
	if opts.DryRun {
		cfg, err := s.LoadConfig()
		if err != nil {
			return ApplyReport{}, err
		}
		return s.planApply(ctx, cfg.lookOf(themeID, themeDefault)), nil
	}
	if err := s.saveThemeLook(themeID, themeDefault); err != nil {
		return ApplyReport{}, err
	}
	return s.Apply(ctx, opts)
}

// saveThemeLook puts the theme's look in force in anim.json.
func (s *Service) saveThemeLook(themeID string, themeDefault ThemePreset) error {
	unlock, err := dirlock.Lock(s.ConfigPath())
	if err != nil {
		return err
	}
	defer unlock()
	cfg, err := s.LoadConfig()
	if err != nil {
		return err
	}
	return s.SaveConfig(cfg.lookOf(themeID, themeDefault))
}

func (s *Service) fallbackToNativeOnLoadError(ctx context.Context, cfg Config, outPath string, rep ApplyReport, quiet bool, loadErr error) (ApplyReport, error) {
	rep.Resolution.EffectiveEngine = EngineNative
	rep.Resolution.Fallback = true
	rep.Resolution.FallbackReason = loadErr.Error()
	nativeLua := RenderAnimationsLua(cfg, rep.Resolution)
	if err := writeFileAtomic(outPath, []byte(nativeLua), 0o600); err != nil {
		return rep, fmt.Errorf("write native fallback animations.lua: %w", err)
	}
	if err := s.deps.Hypr.Reload(ctx); err != nil {
		return rep, fmt.Errorf("reload hyprland after fallback: %w", err)
	}
	rep.PluginAction = "fallback"
	rep.Reloaded = true
	if !rep.Notified {
		rep.Notified = s.maybeNotifyFallback(ctx, rep.Resolution, quiet)
	}
	return rep, nil
}

func (s *Service) maybeNotifyFallback(ctx context.Context, res Resolution, quiet bool) bool {
	if !res.Fallback || quiet || s.deps.Notifier == nil {
		return false
	}
	title := "KaikiDE Animations · Native Fallback"
	body := res.FallbackReason + "\nRun: kaiki anim rebuild-hyprimate"
	return s.deps.Notifier.Notify(ctx, title, body) == nil
}

// releaseWindowsLua makes hyprimate let go of the windows in motion. It keeps the effect of such a
// window through a reload, and every move that follows carries the old effect on, so without this
// the smoke of one theme goes into the next: a theme switch moves windows itself, as the bar
// restarts. Only turning both events off ends it; the reload that comes after turns them on again.
// Close stays on, so a window on its way out finishes. The two must be separate requests: in one
// batch the plugin sees only the final settings.
const releaseWindowsLua = "hl.config({ plugin = { hyprimate = { window = { open = { enabled = false }, movement = { enabled = false } } } } })"

func (s *Service) syncLiveHyprland(ctx context.Context, res Resolution, reloadPlugin, changed bool) (string, error) {
	loaded := s.isHyprimateLoaded(ctx)
	if res.SOPath != "" {
		switch {
		case res.EffectiveEngine == EngineHyprimate && !loaded:
			return s.loadHyprimateLive(ctx, res.SOPath)
		case res.EffectiveEngine == EngineHyprimate && reloadPlugin:
			return s.reloadHyprimateLive(ctx, res.SOPath)
		case res.EffectiveEngine == EngineNative && loaded:
			return s.unloadHyprimateLive(ctx, res.SOPath)
		}
	}
	return "", s.reloadLive(ctx, changed && loaded)
}

// reloadLive has Hyprland read its config again, first freeing the open windows if release is set.
func (s *Service) reloadLive(ctx context.Context, release bool) error {
	if release {
		// Not worth failing over: a refusal costs open windows the new look, nothing else.
		_ = s.deps.Hypr.Eval(ctx, releaseWindowsLua)
	}
	if err := s.deps.Hypr.Reload(ctx); err != nil {
		return fmt.Errorf("reload hyprland: %w", err)
	}
	return nil
}

func (s *Service) unloadHyprimateLive(ctx context.Context, soPath string) (string, error) {
	if err := s.deps.Hypr.PluginUnload(ctx, soPath); err != nil {
		return "", fmt.Errorf("unload hyprimate plugin: %w", err)
	}
	if err := s.deps.Hypr.Reload(ctx); err != nil {
		return "unloaded", fmt.Errorf("reload hyprland: %w", err)
	}
	return "unloaded", nil
}

// loadHyprimateLive first applies animations.lua (wobble=false), then loads .so and reloads plugin config.
func (s *Service) loadHyprimateLive(ctx context.Context, soPath string) (string, error) {
	if err := s.deps.Hypr.Reload(ctx); err != nil {
		return "", fmt.Errorf("pre-load reload hyprland: %w", err)
	}
	// At login animations.lua loads the plugin too. When it wins, Hyprland refuses
	// this second load, but the plugin is there and only needs its settings.
	if err := s.deps.Hypr.PluginLoad(ctx, soPath); err != nil && !s.isHyprimateLoaded(ctx) {
		return "", fmt.Errorf("%w: %w", errPluginLoadFailed, err)
	}
	if err := s.deps.Hypr.Reload(ctx); err != nil {
		return "loaded", fmt.Errorf("post-load reload hyprland: %w", err)
	}
	return "loaded", nil
}

func (s *Service) collectHyprimateConfigErrors(ctx context.Context) []string {
	errs, err := s.deps.Hypr.ConfigErrors(ctx)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range errs {
		if strings.Contains(strings.ToLower(line), "hyprimate") {
			out = append(out, line)
		}
	}
	return out
}

// reloadHyprimateLive unloads the old hyprimate.so and loads the freshly built plugin via a full reload sequence.
func (s *Service) reloadHyprimateLive(ctx context.Context, soPath string) (string, error) {
	if err := s.deps.Hypr.PluginUnload(ctx, soPath); err != nil {
		return "", fmt.Errorf("unload hyprimate plugin: %w", err)
	}
	if _, err := s.loadHyprimateLive(ctx, soPath); err != nil {
		return "", err
	}
	return "reloaded", nil
}

func (s *Service) isHyprimateLoaded(ctx context.Context) bool {
	plugins, err := s.deps.Hypr.PluginList(ctx)
	if err != nil {
		return false
	}
	for _, p := range plugins {
		if strings.Contains(strings.ToLower(p.Name), "hyprimate") {
			return true
		}
	}
	return false
}

func (s *Service) hasSuppressMaximizeRule() bool {
	if s.deps.ConfigDir == "" {
		return false
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(s.deps.ConfigDir, "hypr", "hyprland.lua")))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		code, _, _ := strings.Cut(line, "--")
		if suppressMaximizeRe.MatchString(code) {
			return true
		}
	}
	return false
}
