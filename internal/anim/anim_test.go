package anim_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

var errFakeHypr = errors.New("hypr ipc error")

type fakeHypr struct {
	version    hypripc.VersionInfo
	versionErr error
	plugins    []hypripc.PluginInfo
	configErrs []string
	loadErr    error
	ops        []string
	loaded     []string
	unloaded   []string
	reloads    int
	reloadErr  error
	evals      []string
	evalErr    error
}

func (f *fakeHypr) Version(context.Context) (hypripc.VersionInfo, error) {
	return f.version, f.versionErr
}

func (f *fakeHypr) PluginList(context.Context) ([]hypripc.PluginInfo, error) {
	return f.plugins, nil
}

func (f *fakeHypr) PluginLoad(_ context.Context, path string) error {
	f.ops = append(f.ops, "load")
	if f.loadErr != nil {
		return f.loadErr
	}
	f.loaded = append(f.loaded, path)
	return nil
}

func (f *fakeHypr) PluginUnload(_ context.Context, path string) error {
	f.ops = append(f.ops, "unload")
	f.unloaded = append(f.unloaded, path)
	return nil
}

func (f *fakeHypr) ConfigErrors(context.Context) ([]string, error) {
	return f.configErrs, nil
}

func (f *fakeHypr) Eval(_ context.Context, lua string) error {
	f.ops = append(f.ops, "eval")
	f.evals = append(f.evals, lua)
	return f.evalErr
}

func (f *fakeHypr) Reload(context.Context) error {
	f.ops = append(f.ops, "reload")
	f.reloads++
	return f.reloadErr
}

type fakeNotifier struct {
	calls [][2]string
}

func (n *fakeNotifier) Notify(_ context.Context, title, body string) error {
	n.calls = append(n.calls, [2]string{title, body})
	return nil
}

func TestConfigLoadSaveAndValidation(t *testing.T) {
	t.Parallel()

	svc := anim.New(anim.Deps{HomeDir: t.TempDir()})
	cfg, err := svc.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig default: %v", err)
	}
	if cfg.Engine != anim.EngineAuto || cfg.WindowStyle != anim.StyleCloth {
		t.Fatalf("default config = %+v, want auto/cloth", cfg)
	}

	cfg.WindowStyle = anim.StyleLiquid
	cfg.Speed = anim.SpeedFast
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	reloaded, err := svc.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig saved: %v", err)
	}
	if reloaded.WindowStyle != anim.StyleLiquid || reloaded.Speed != anim.SpeedFast {
		t.Errorf("reloaded = %+v", reloaded)
	}
}

func TestConfigAndABIRejectInvalidCorruptAndNullJSON(t *testing.T) {
	t.Parallel()

	svc := anim.New(anim.Deps{HomeDir: t.TempDir()})
	bad := anim.DefaultConfig()
	bad.Engine = "bogus"
	if err := svc.SaveConfig(bad); !errors.Is(err, anim.ErrInvalidConfig) {
		t.Errorf("SaveConfig bad engine = %v, want ErrInvalidConfig", err)
	}
	if err := os.MkdirAll(filepath.Dir(svc.ConfigPath()), 0o750); err != nil {
		t.Fatalf("mkdir config dir: %v", err)
	}
	for _, payload := range []string{`{corrupt`, `null`, `[]`} {
		if err := os.WriteFile(svc.ConfigPath(), []byte(payload), 0o600); err != nil {
			t.Fatalf("write anim.json: %v", err)
		}
		if _, err := svc.LoadConfig(); !errors.Is(err, anim.ErrInvalidConfig) {
			t.Errorf("LoadConfig(%q) = %v, want ErrInvalidConfig", payload, err)
		}
	}

	nullABI := filepath.Join(t.TempDir(), "abi.json")
	if err := os.WriteFile(nullABI, []byte("null\n"), 0o600); err != nil {
		t.Fatalf("write null abi.json: %v", err)
	}
	if _, err := anim.ReadABIStamp(nullABI); !errors.Is(err, anim.ErrInvalidConfig) {
		t.Errorf("ReadABIStamp(null) = %v, want ErrInvalidConfig", err)
	}
}

func TestRenderAnimationsLuaEnforcesAllHyprimateInvariants(t *testing.T) {
	t.Parallel()

	cfg := anim.DefaultConfig()
	cfg.NativeWobble = true // Even when NativeWobble=true, hyprimate requires wobble.enabled=false.
	res := anim.Resolution{
		RequestedEngine: anim.EngineAuto,
		EffectiveEngine: anim.EngineHyprimate,
		SOPath:          "/home/u/my dir/o'clock/hyprimate.so",
	}

	lua := anim.RenderAnimationsLua(cfg, res)
	for _, needle := range []string{
		`local plugin_so = "/home/u/my dir/o'clock/hyprimate.so"`,
		`plugin_so:gsub("'", "'\\''")`,
		`is_hyprimate_loaded()`,
		`hl.get_loaded_plugins`,
		`local hyprimate_loaded = is_hyprimate_loaded()`,
		"wobble = {\n\t\t\tenabled = false,",
		"if hyprimate_loaded then",
		"inactive_opacity = 1.0,",
		`style = "cloth",`,
		"during_workspace_switch = false,",
		"workspace_movement = false,",
		"workspace = {\n\t\t\t\t\tenabled = false,",
		`name = "hyprimate-no-window-blur",`,
		`match = { class = "negative:^kitty$" },`,
		`color = (theme and theme.shadow_color) or 0xcc11090d,`,
		"no_blur = true,",
		`"rofi",`,
		`"swaync-control-center",`,
		`hl.curve("wind"`,
	} {
		if !strings.Contains(lua, needle) {
			t.Errorf("hyprimate animations.lua missing invariant %q", needle)
		}
	}
	if strings.Contains(lua, "\t\"waybar\",") {
		t.Errorf("waybar must not be included in layer blur rules to avoid pill bounding-box blur artifacts")
	}
	if strings.Contains(lua, "pcall(hl.config") {
		t.Errorf("hyprimate animations.lua must use hyprimate_loaded gate instead of pcall(hl.config)")
	}
	wobbleIdx := strings.Index(lua, "wobble = {\n\t\t\tenabled = false,")
	gateIdx := strings.Index(lua, "if hyprimate_loaded then")
	pluginIdx := strings.Index(lua, "plugin = {")
	inactIdx := strings.Index(lua, "inactive_opacity = 1.0,")
	noBlurIdx := strings.Index(lua, "hyprimate-no-window-blur")
	if wobbleIdx < 0 || gateIdx < 0 || wobbleIdx > gateIdx {
		t.Errorf("wobble=false (%d) must appear outside/before hyprimate_loaded gate (%d)", wobbleIdx, gateIdx)
	}
	if pluginIdx < gateIdx || inactIdx < gateIdx || noBlurIdx < gateIdx {
		t.Errorf("plugin (%d), inactive_opacity=1.0 (%d), and no_blur (%d) must be inside hyprimate_loaded gate (%d)",
			pluginIdx, inactIdx, noBlurIdx, gateIdx)
	}

	// A blurred kitty plays no effect at all while its shadow reaches past the screen edge.
	const noShadow = `match = { class = "^kitty$", float = false },` + "\n\t\tno_shadow = true,"
	if i := strings.Index(lua, noShadow); i < gateIdx {
		t.Errorf("a tiled blurred kitty must have no shadow inside the hyprimate_loaded gate: %d", i)
	}

	minCfg := cfg
	minCfg.Intensity = anim.IntensityMinimal
	minLua := anim.RenderAnimationsLua(minCfg, res)
	if !strings.Contains(minLua, "cloth = { strength = 0.55") {
		t.Errorf("IntensityMinimal must use reduced hyprimate physics preset")
	}

	noBlurCfg := cfg
	noBlurCfg.BlurEnabled = false
	noBlurLua := anim.RenderAnimationsLua(noBlurCfg, res)
	if !strings.Contains(noBlurLua, "blur = {\n\t\t\tenabled = false,") || !strings.Contains(noBlurLua, `match = { class = ".*" },`) {
		t.Errorf("BlurEnabled=false must disable global blur and match all windows in hyprimate-no-window-blur")
	}
	if strings.Contains(noBlurLua, "hyprimate-no-tiled-kitty-shadow") {
		t.Errorf("without blur kitty animates with its shadow, so it must keep it")
	}

	nativeLua := anim.RenderAnimationsLua(cfg, anim.Resolution{
		RequestedEngine: anim.EngineNative,
		EffectiveEngine: anim.EngineNative,
	})
	if strings.Contains(nativeLua, "hyprimate-no-window-blur") || strings.Contains(nativeLua, "plugin = {") || strings.Contains(nativeLua, "hyprimate_loaded") {
		t.Errorf("native animations.lua must not include hyprimate plugin, gate, or no-blur window rule")
	}
	if !strings.Contains(nativeLua, "inactive_opacity = 0.96,") || !strings.Contains(nativeLua, "wobble = {\n\t\t\tenabled = true,") {
		t.Errorf("native animations.lua missing native opacity/wobble settings")
	}
}

func TestResolveEngineABIMatchAndNativeMode(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	hypr := &fakeHypr{version: hypripc.VersionInfo{Tag: "v0.57.2", Commit: "ABC1234567890"}}
	svc := anim.New(anim.Deps{HomeDir: home, Hypr: hypr})

	nativeCfg := anim.DefaultConfig()
	nativeCfg.Engine = anim.EngineNative
	if r := svc.ResolveEngine(context.Background(), nativeCfg); r.EffectiveEngine != anim.EngineNative || r.Fallback {
		t.Errorf("explicit native resolution = %+v", r)
	}

	autoCfg := anim.DefaultConfig()
	assertFallback(t, svc.ResolveEngine(context.Background(), autoCfg), "not built")

	seedValidHyprimate(t, svc, []byte("fake-elf-so"))
	if r := svc.ResolveEngine(context.Background(), autoCfg); r.EffectiveEngine != anim.EngineHyprimate || r.Fallback {
		t.Fatalf("valid ABI resolution (case-insensitive commit) = %+v, want hyprimate", r)
	}
}

func TestResolveEngineFallbackOnABISHAOfflineAndVersionErrors(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	hypr := &fakeHypr{version: hypripc.VersionInfo{Tag: "v0.58.0", Commit: "def9999999999"}}
	svc := anim.New(anim.Deps{HomeDir: home, Hypr: hypr})
	seedValidHyprimate(t, svc, []byte("fake-elf-so"))

	autoCfg := anim.DefaultConfig()
	assertFallback(t, svc.ResolveEngine(context.Background(), autoCfg), "abi mismatch: built for v0.57.2, running v0.58.0")

	hypr.version = hypripc.VersionInfo{Tag: "v0.57.2", Commit: "different9999"}
	assertFallback(t, svc.ResolveEngine(context.Background(), autoCfg), "commit mismatch")

	// 2026-12-16 regression: same tag and commit, different hyprgraphics abiHash -> fallback.
	hypr.version = hypripc.VersionInfo{
		Tag:     "v0.57.2",
		Commit:  "abc1234567890",
		ABIHash: "abc1234567890_aq_0.16_hu_0.14_hg_0.7_hc_0.1_hlg_0.6",
	}
	assertFallback(t, svc.ResolveEngine(context.Background(), autoCfg), "abi hash mismatch")

	// Missing abi_hash in stamp when running Hyprland reports abiHash -> fallback.
	rawNoHash, _ := json.Marshal(anim.ABIStamp{
		HyprlandTag:    "v0.57.2",
		HyprlandCommit: "abc1234567890",
		SOPath:         svc.SOPath(),
		SOSHA256:       mustHashFile(t, svc.SOPath()),
		BuiltAt:        "2026-12-10T20:00:00Z",
	})
	if err := os.WriteFile(svc.ABIStampPath(), rawNoHash, 0o600); err != nil {
		t.Fatalf("write legacy abi.json: %v", err)
	}
	assertFallback(t, svc.ResolveEngine(context.Background(), autoCfg), "missing abi_hash")

	seedValidHyprimate(t, svc, []byte("fake-elf-so"))
	hypr.version = hypripc.VersionInfo{Tag: "v0.57.2", Commit: "abc1234567890"}
	if err := os.WriteFile(svc.SOPath(), []byte("tampered-elf"), 0o600); err != nil {
		t.Fatalf("overwrite .so: %v", err)
	}
	assertFallback(t, svc.ResolveEngine(context.Background(), autoCfg), "sha256 mismatch")

	seedValidHyprimate(t, svc, []byte("fake-elf-so"))
	hypr.versionErr = errFakeHypr
	assertFallback(t, svc.ResolveEngine(context.Background(), autoCfg), "version check failed")

	// TTY / offline mode (Hypr == nil, Runner present): check against Hyprland --version.
	offlineSvc := anim.New(anim.Deps{
		HomeDir: home,
		Runner:  &fakeBuildRunner{hyprOut: "Hyprland 0.58.0 built from branch main at commit deadbeef (tag: v0.58.0)\n"},
	})
	assertFallback(t, offlineSvc.ResolveEngine(context.Background(), autoCfg), "abi mismatch: built for v0.57.2, running v0.58.0")
}

func TestApplyDryRunDoesNotWriteOrReload(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	hypr := &fakeHypr{version: hypripc.VersionInfo{Tag: "v0.57.2", Commit: "abc1234567890"}}
	svc := anim.New(anim.Deps{HomeDir: home, WaylandDisplay: "wayland-1", Hypr: hypr})
	seedValidHyprimate(t, svc, []byte("elf-v057"))

	dry, err := svc.Apply(context.Background(), anim.ApplyOptions{DryRun: true})
	if err != nil {
		t.Fatalf("dry-run Apply: %v", err)
	}
	if !dry.DryRun || dry.Written || hypr.reloads != 0 {
		t.Fatalf("dry-run Apply = %+v, reloads=%d", dry, hypr.reloads)
	}
}

func TestApplyReleasesOpenWindowsFromTheOldStyle(t *testing.T) {
	t.Parallel()

	hypr := &fakeHypr{
		version: hypripc.VersionInfo{Tag: "v0.57.2", Commit: "abc1234567890"},
		plugins: []hypripc.PluginInfo{{Name: "hyprimate"}},
	}
	svc := anim.New(anim.Deps{HomeDir: t.TempDir(), WaylandDisplay: "wayland-1", Hypr: hypr})
	seedValidHyprimate(t, svc, []byte("elf-v057"))
	apply := func(style anim.WindowStyle) []string {
		t.Helper()
		hypr.ops = nil
		preset := anim.DefaultConfig().ToPreset()
		preset.WindowStyle = style
		if _, err := svc.ApplyThemePreset(context.Background(), string(style), preset, anim.ApplyOptions{}); err != nil {
			t.Fatalf("apply %s: %v", style, err)
		}
		return hypr.ops
	}
	apply(anim.StyleSmoke)

	want := []string{"eval", "reload"}
	if got := apply(anim.StylePaper); !slices.Equal(got, want) {
		t.Fatalf("IPC on a new style = %v, want %v", got, want)
	}
	last := hypr.evals[len(hypr.evals)-1]
	for _, off := range []string{"open = { enabled = false }", "movement = { enabled = false }"} {
		if !strings.Contains(last, off) {
			t.Errorf("eval %q does not turn off %q", last, off)
		}
	}
	if got := apply(anim.StylePaper); !slices.Equal(got, []string{"reload"}) {
		t.Errorf("IPC without a change = %v, want only a reload: running effects are left alone", got)
	}
	hypr.evalErr = errFakeHypr
	if got := apply(anim.StyleSmoke); !slices.Equal(got, want) {
		t.Errorf("IPC when Hyprland refuses the eval = %v, want %v", got, want)
	}
}

func TestApplyValidHyprimateReloadsBeforeAndAfterLoad(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	hypr := &fakeHypr{version: hypripc.VersionInfo{Tag: "v0.57.2", Commit: "abc1234567890"}}
	notifier := &fakeNotifier{}
	svc := anim.New(anim.Deps{
		HomeDir:        home,
		WaylandDisplay: "wayland-1",
		Hypr:           hypr,
		Notifier:       notifier,
	})
	seedValidHyprimate(t, svc, []byte("elf-v057"))

	rep, err := svc.Apply(context.Background(), anim.ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply valid ABI: %v", err)
	}
	if !rep.Written || rep.PluginAction != "loaded" || !rep.Reloaded || rep.Notified {
		t.Fatalf("Apply valid ABI report = %+v", rep)
	}
	wantOps := []string{"reload", "load", "reload"}
	if !slices.Equal(hypr.ops, wantOps) {
		t.Errorf("hypr IPC order = %v, want %v (must reload wobble=false before PluginLoad)", hypr.ops, wantOps)
	}

	// ReloadPlugin=true (rebuild-hyprimate) must unload the old .so and load the new one.
	hypr.ops = nil
	hypr.plugins = []hypripc.PluginInfo{{Name: "hyprimate"}}
	rep2, err := svc.Apply(context.Background(), anim.ApplyOptions{ReloadPlugin: true})
	if err != nil || rep2.PluginAction != "reloaded" {
		t.Fatalf("Apply ReloadPlugin = (%+v, %v), want reloaded", rep2, err)
	}
	wantReloadOps := []string{"unload", "reload", "load", "reload"}
	if !slices.Equal(hypr.ops, wantReloadOps) {
		t.Errorf("rebuild IPC order = %v, want %v", hypr.ops, wantReloadOps)
	}
}

func TestApplyFallbackUnloadsAndNotifies(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	hypr := &fakeHypr{
		version: hypripc.VersionInfo{Tag: "v0.58.0", Commit: "newcommit"},
		plugins: []hypripc.PluginInfo{{Name: "hyprimate"}},
	}
	notifier := &fakeNotifier{}
	svc := anim.New(anim.Deps{
		HomeDir:        home,
		WaylandDisplay: "wayland-1",
		Hypr:           hypr,
		Notifier:       notifier,
	})
	seedValidHyprimate(t, svc, []byte("elf-v057"))

	fb, err := svc.Apply(context.Background(), anim.ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply fallback: %v", err)
	}
	assertFallback(t, fb.Resolution, "abi mismatch")
	if fb.PluginAction != "unloaded" || !fb.Notified || len(notifier.calls) != 1 {
		t.Fatalf("Apply fallback action=%q notified=%t calls=%v", fb.PluginAction, fb.Notified, notifier.calls)
	}
	if !strings.Contains(notifier.calls[0][1], "kaiki anim rebuild-hyprimate") {
		t.Errorf("fallback notifications = %v", notifier.calls)
	}

	// Quiet=true must suppress repeated fallback notifications.
	quietRep, err := svc.Apply(context.Background(), anim.ApplyOptions{Quiet: true})
	if err != nil || quietRep.Notified || len(notifier.calls) != 1 {
		t.Errorf("quiet fallback = (%+v, %v), calls=%d", quietRep, err, len(notifier.calls))
	}
}

func TestResolveEngineResolvesSymlinkSOPath(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	libDir := filepath.Join(home, ".local", "lib")
	if err := os.MkdirAll(libDir, 0o750); err != nil {
		t.Fatalf("mkdir libDir: %v", err)
	}
	realSO := filepath.Join(libDir, "hyprimate.so")
	if err := os.WriteFile(realSO, []byte("real-elf"), 0o600); err != nil {
		t.Fatalf("write realSO: %v", err)
	}

	svc := anim.New(anim.Deps{
		HomeDir: home,
		Hypr: &fakeHypr{version: hypripc.VersionInfo{
			Tag:     "v0.57.2",
			Commit:  "abc1234567890",
			ABIHash: "abc1234567890_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6",
		}},
	})
	if err := os.MkdirAll(svc.HyprimateDir(), 0o750); err != nil {
		t.Fatalf("mkdir hyprimate dir: %v", err)
	}
	if err := os.Symlink(realSO, svc.SOPath()); err != nil {
		t.Fatalf("symlink hyprimate.so: %v", err)
	}
	raw, _ := json.Marshal(anim.ABIStamp{
		HyprlandTag:    "v0.57.2",
		HyprlandCommit: "abc1234567890",
		ABIHash:        "abc1234567890_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6",
		SOPath:         svc.SOPath(),
		SOSHA256:       mustHashFile(t, realSO),
		BuiltAt:        "2026-12-16T10:00:00Z",
	})
	if err := os.WriteFile(svc.ABIStampPath(), raw, 0o600); err != nil {
		t.Fatalf("write abi.json: %v", err)
	}

	res := svc.ResolveEngine(context.Background(), anim.DefaultConfig())
	if res.EffectiveEngine != anim.EngineHyprimate || res.Fallback {
		t.Fatalf("ResolveEngine = %+v, want hyprimate", res)
	}
	if res.SOPath != realSO {
		t.Errorf("res.SOPath = %q, want resolved %q", res.SOPath, realSO)
	}
}

func TestApplyPluginLoadFailureFallsBackToNative(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	hypr := &fakeHypr{
		version: hypripc.VersionInfo{
			Tag:     "v0.57.2",
			Commit:  "abc1234567890",
			ABIHash: "abc1234567890_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6",
		},
		loadErr: errFakeHypr,
	}
	notifier := &fakeNotifier{}
	svc := anim.New(anim.Deps{
		HomeDir:        home,
		WaylandDisplay: "wayland-1",
		Hypr:           hypr,
		Notifier:       notifier,
	})
	seedValidHyprimate(t, svc, []byte("elf-v057"))

	rep, err := svc.Apply(context.Background(), anim.ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply should succeed with native fallback on PluginLoad failure, got err=%v", err)
	}
	if rep.Resolution.EffectiveEngine != anim.EngineNative || !rep.Resolution.Fallback || rep.PluginAction != "fallback" || !rep.Reloaded {
		t.Fatalf("unexpected fallback report: %+v", rep)
	}
	if !rep.Notified || len(notifier.calls) != 1 {
		t.Errorf("expected 1 fallback notification, got notified=%t calls=%v", rep.Notified, notifier.calls)
	}
	wantOps := []string{"reload", "load", "reload"}
	if !slices.Equal(hypr.ops, wantOps) {
		t.Errorf("hypr ops = %v, want %v", hypr.ops, wantOps)
	}
	luaBytes, readErr := os.ReadFile(svc.OutputLuaPath())
	if readErr != nil {
		t.Fatalf("read animations.lua: %v", readErr)
	}
	luaStr := string(luaBytes)
	if strings.Contains(luaStr, "plugin = {") || strings.Contains(luaStr, "hyprimate_loaded") {
		t.Errorf("animations.lua on disk must be native after PluginLoad failure")
	}
}

func TestStatusDetectsPluginConfigErrorsAndSuppressMaximizeRule(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	hyprDir := filepath.Join(home, ".config", "hypr")
	if err := os.MkdirAll(hyprDir, 0o750); err != nil {
		t.Fatalf("mkdir hypr: %v", err)
	}
	svc := anim.New(anim.Deps{
		HomeDir:        home,
		WaylandDisplay: "wayland-1",
		Hypr: &fakeHypr{
			version: hypripc.VersionInfo{Tag: "v0.57.2"},
			plugins: []hypripc.PluginInfo{{Name: "hyprimate"}},
			configErrs: []string{
				"=[C]:-1: unknown config key 'plugin.hyprimate.window.style'",
				"=[C]:-1: unrelated error",
			},
		},
	})

	// Commented rule must not be counted.
	luaPath := filepath.Join(hyprDir, "hyprland.lua")
	if err := os.WriteFile(luaPath, []byte("-- hl.window_rule({ suppress_event = \"maximize\" })\n"), 0o600); err != nil {
		t.Fatalf("write commented hyprland.lua: %v", err)
	}
	st1, err := svc.Status(context.Background())
	if err != nil || !st1.PluginLoaded || st1.SuppressMaximizeRule {
		t.Errorf("commented rule Status = (%+v, %v), want SuppressMaximizeRule=false", st1, err)
	}
	if len(st1.HyprimateErrors) != 1 || !strings.Contains(st1.HyprimateErrors[0], "plugin.hyprimate.window.style") {
		t.Errorf("HyprimateErrors = %v, want only hyprimate config error", st1.HyprimateErrors)
	}

	if err := os.WriteFile(luaPath, []byte("hl.window_rule({ suppress_event = \"maximize\" })\n"), 0o600); err != nil {
		t.Fatalf("write active hyprland.lua: %v", err)
	}
	st2, err := svc.Status(context.Background())
	if err != nil || !st2.PluginLoaded || !st2.SuppressMaximizeRule {
		t.Errorf("active rule Status = (%+v, %v), want SuppressMaximizeRule=true", st2, err)
	}
}

func assertFallback(t *testing.T, r anim.Resolution, wantReason string) {
	t.Helper()
	if r.EffectiveEngine != anim.EngineNative || !r.Fallback || !strings.Contains(r.FallbackReason, wantReason) {
		t.Errorf("resolution = %+v, want native fallback containing %q", r, wantReason)
	}
}

func mustHashFile(t *testing.T, p string) string {
	t.Helper()
	hash, err := anim.ComputeFileSHA256(p)
	if err != nil {
		t.Fatalf("hash %s: %v", p, err)
	}
	return hash
}

func seedValidHyprimate(t *testing.T, svc *anim.Service, content []byte) {
	t.Helper()
	if err := os.MkdirAll(svc.HyprimateDir(), 0o750); err != nil {
		t.Fatalf("mkdir hyprimate dir: %v", err)
	}
	if err := os.WriteFile(svc.SOPath(), content, 0o600); err != nil {
		t.Fatalf("write hyprimate.so: %v", err)
	}
	raw, _ := json.Marshal(anim.ABIStamp{
		HyprlandTag:    "v0.57.2",
		HyprlandCommit: "abc1234567890",
		ABIHash:        "abc1234567890_aq_0.16_hu_0.14_hg_0.8_hc_0.1_hlg_0.6",
		SOPath:         svc.SOPath(),
		SOSHA256:       mustHashFile(t, svc.SOPath()),
		BuiltAt:        "2026-12-10T20:00:00Z",
	})
	if err := os.WriteFile(svc.ABIStampPath(), raw, 0o600); err != nil {
		t.Fatalf("write abi.json: %v", err)
	}
}

func TestPerThemePresetsOverrideSwitchAndReset(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := anim.New(anim.Deps{HomeDir: home})

	yomiPreset := anim.ThemePreset{WindowStyle: anim.StyleSwarm, Intensity: anim.IntensityFull, Speed: anim.SpeedSmooth}
	kagePreset := anim.ThemePreset{WindowStyle: anim.StyleSmoke, Intensity: anim.IntensityFull, Speed: anim.SpeedSmooth}

	rep, err := svc.ApplyThemePreset(context.Background(), "yomi", yomiPreset, anim.ApplyOptions{Quiet: true})
	if err != nil || rep.Config.WindowStyle != anim.StyleSwarm {
		t.Fatalf("ApplyThemePreset(yomi) = (%+v, %v), want swarm", rep, err)
	}
	rep, err = svc.ApplyThemePreset(context.Background(), "kage", kagePreset, anim.ApplyOptions{Quiet: true})
	if err != nil || rep.Config.WindowStyle != anim.StyleSmoke {
		t.Fatalf("ApplyThemePreset(kage) = (%+v, %v), want smoke", rep, err)
	}

	// Customize kage to burn and verify yomi stays swarm while kage stays burn across switches.
	blurOff := false
	if _, err := svc.UpdateConfigForTheme("kage", anim.ThemePreset{WindowStyle: anim.StyleBurn, BlurEnabled: &blurOff}); err != nil {
		t.Fatalf("UpdateConfigForTheme(kage): %v", err)
	}

	rep, err = svc.ApplyThemePreset(context.Background(), "yomi", yomiPreset, anim.ApplyOptions{Quiet: true})
	if err != nil || rep.Config.WindowStyle != anim.StyleSwarm || !rep.Config.BlurEnabled {
		t.Fatalf("switched back to yomi = (%+v, %v), want swarm + blur=true", rep.Config, err)
	}
	rep, err = svc.ApplyThemePreset(context.Background(), "kage", kagePreset, anim.ApplyOptions{Quiet: true})
	if err != nil || rep.Config.WindowStyle != anim.StyleBurn || rep.Config.BlurEnabled {
		t.Fatalf("switched back to kage = (%+v, %v), want burn + blur=false", rep.Config, err)
	}

	// Reset kage override back to theme default (smoke).
	resetCfg, err := svc.ResetThemeOverride("kage", kagePreset)
	if err != nil || resetCfg.WindowStyle != anim.StyleSmoke || !resetCfg.BlurEnabled {
		t.Fatalf("ResetThemeOverride(kage) = (%+v, %v), want smoke + blur=true", resetCfg, err)
	}
	if _, exists := resetCfg.Themes["kage"]; exists {
		t.Errorf("kage override still present in Themes map after reset")
	}
}

// The notification popups and hub are layer surfaces of the shell; with blur on
// they get the same frosted backdrop as the other KaikiDE panels.
func TestRenderBlursNotificationLayers(t *testing.T) {
	t.Parallel()
	cfg := anim.DefaultConfig()
	cfg.BlurEnabled = true
	lua := anim.RenderAnimationsLua(cfg, anim.Resolution{RequestedEngine: anim.EngineAuto, EffectiveEngine: anim.EngineNative})
	for _, ns := range []string{`"kaiki-notifications"`, `"kaiki-notification-hub"`, `"kaiki-apps-hub"`} {
		if !strings.Contains(lua, ns) {
			t.Errorf("layer blur rules miss %s", ns)
		}
	}
}

// The corner radius and the border width belong to the theme and ui.json.
// animations.lua loads after theme.lua, so a value here would override them.
func TestRenderLeavesWindowGeometryToTheTheme(t *testing.T) {
	t.Parallel()
	cfg := anim.DefaultConfig()
	for _, res := range []anim.Resolution{
		{RequestedEngine: anim.EngineAuto, EffectiveEngine: anim.EngineNative},
		{RequestedEngine: anim.EngineAuto, EffectiveEngine: anim.EngineHyprimate, SOPath: "/tmp/hyprimate.so"},
	} {
		lua := anim.RenderAnimationsLua(cfg, res)
		windows, _, found := strings.Cut(lua, "local function launcher_window(")
		if !found {
			t.Fatalf("%s engine: no rules for the launcher", res.EffectiveEngine)
		}
		for _, banned := range []string{"rounding = ", "border_size"} {
			if strings.Contains(windows, banned) {
				t.Errorf("%s engine: animations.lua sets %q:\n%s", res.EffectiveEngine, banned, lua)
			}
		}
		if !strings.Contains(lua, "rounding_power = 2.4,") {
			t.Errorf("%s engine: animations.lua lost the corner curve", res.EffectiveEngine)
		}
	}
}

// A looping border redraws the screen on every frame, even on an idle desktop,
// so it runs only for someone who asked for it.
func TestBorderShimmerRunsOnlyWhenAskedFor(t *testing.T) {
	t.Parallel()

	res := anim.Resolution{EffectiveEngine: anim.EngineNative}
	cfg := anim.DefaultConfig()
	if lua := anim.RenderAnimationsLua(cfg, res); !strings.Contains(lua, `leaf = "borderangle", enabled = false`) {
		t.Error("default config loops the border animation, want it off")
	}
	cfg.BorderShimmer = true
	if lua := anim.RenderAnimationsLua(cfg, res); !strings.Contains(lua, `leaf = "borderangle", enabled = true`) {
		t.Error("border_shimmer: true does not turn the border animation on")
	}
}

// The launcher's rules give its veil the blur that the rule for hyprimate takes from every
// window, so they come after it, and with every engine: the launcher is tiled without them.
func TestRenderPlacesTheLauncherAfterTheBlurRules(t *testing.T) {
	t.Parallel()
	for _, res := range []anim.Resolution{
		{RequestedEngine: anim.EngineAuto, EffectiveEngine: anim.EngineNative},
		{RequestedEngine: anim.EngineAuto, EffectiveEngine: anim.EngineHyprimate, SOPath: "/tmp/hyprimate.so"},
	} {
		for _, blur := range []bool{true, false} {
			cfg := anim.DefaultConfig()
			cfg.BlurEnabled = blur
			lua := anim.RenderAnimationsLua(cfg, res)
			veil := strings.Index(lua, `"kaiki-launcher-veil"`)
			if veil < 0 || veil < strings.Index(lua, `"hyprimate-no-window-blur"`) {
				t.Errorf("%s engine, blur %t: the veil's rule is at %d, want it after the blur rule", res.EffectiveEngine, blur, veil)
			}
			if !strings.Contains(lua, `hl.on("window.update_state"`) {
				t.Errorf("%s engine, blur %t: nothing brings the launcher back", res.EffectiveEngine, blur)
			}
		}
	}
}
