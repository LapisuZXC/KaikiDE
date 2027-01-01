package theme_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/platform/wcag"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

type fakeHypr struct {
	mu       sync.Mutex
	reloaded int
	cursor   string
	curSize  int
	err      error
	monitors []hypripc.Monitor
}

func (f *fakeHypr) Monitors(context.Context) ([]hypripc.Monitor, error) { return f.monitors, nil }

func (f *fakeHypr) Reload(context.Context) error {
	f.mu.Lock()
	f.reloaded++
	err := f.err
	f.mu.Unlock()
	return err
}

func (f *fakeHypr) Exec(context.Context, string) error { return nil }

func (*fakeHypr) ExecOn(context.Context, string, string) error { return nil }

func (*fakeHypr) Clients(context.Context) ([]hypripc.ClientInfo, error) { return nil, nil }

func (f *fakeHypr) SetCursor(_ context.Context, cur string, size int) error {
	f.mu.Lock()
	f.cursor = cur
	f.curSize = size
	err := f.err
	f.mu.Unlock()
	return err
}

type fakeKitty struct {
	mu     sync.Mutex
	colors map[string]string
}

func (f *fakeKitty) BroadcastColors(_ context.Context, colors map[string]string) error {
	f.mu.Lock()
	f.colors = colors
	f.mu.Unlock()
	return nil
}

type fakeRunner struct {
	mu       sync.Mutex
	calls    [][]string
	qdbusOut string
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	r.mu.Lock()
	r.calls = append(r.calls, append([]string{name}, args...))
	qdbusOut := r.qdbusOut
	r.mu.Unlock()
	if name == "qdbus6" && len(args) == 0 {
		return qdbusOut, "", nil
	}
	return "", "", nil
}

func (r *fakeRunner) hasCall(bin string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.calls {
		if len(c) > 0 && c[0] == bin {
			return true
		}
	}
	return false
}

func (r *fakeRunner) hasCallWithArg(bin, arg string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.calls {
		if len(c) > 0 && c[0] == bin && slices.Contains(c[1:], arg) {
			return true
		}
	}
	return false
}

type fakeSignaler struct {
	mu   sync.Mutex
	sent []syscall.Signal
}

func (s *fakeSignaler) SignalPID(_ int, sig syscall.Signal) error {
	s.mu.Lock()
	s.sent = append(s.sent, sig)
	s.mu.Unlock()
	return nil
}

func TestApplyGracefulSkipOnCleanArchAndDryRun(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	})

	dry, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{DryRun: true, NoNotify: true})
	if err != nil {
		t.Fatalf("Apply dry-run failed: %v", err)
	}
	if !dry.DryRun || dry.ThemeID != "yomi" || dry.Failed != 0 || dry.Skipped != 22 {
		t.Errorf("dry-run report = %+v, want all 22 skipped on clean arch", dry)
	}
	if _, err := os.Stat(filepath.Join(home, ".cache", "kaiki", "state.json")); !os.IsNotExist(err) {
		t.Errorf("dry-run must not write state.json")
	}
}

func TestApplyAll18TargetsAndRuntimeInvariants(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	vaultDir := filepath.Join(home, "vault")
	seedInstalledAppDirs(t, home, vaultDir)
	procDir := seedFakeProc(t)

	hypr := &fakeHypr{}
	kitty := &fakeKitty{}
	runner := &fakeRunner{}
	sig := &fakeSignaler{}

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		WaylandDisplay: "wayland-1",
		Hypr:           hypr,
		Kitty:          kitty,
		Runner:         runner,
		Signaler:       sig,
		ProcDir:        procDir,
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})

	rep, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply yomi failed: %v", err)
	}
	if rep.Failed != 0 || rep.Skipped != 3 || rep.Applied != 19 {
		t.Fatalf("ApplyReport = %+v, want 19 applied, 3 skipped (login, telegram-restart, learnharness), 0 failed", rep)
	}

	assertGTK3LiveWrapperInvariant(t, home, "yomi")
	assertQtConfigs(t, home, "yomi")
	fcXML := readFileStr(t, filepath.Join(home, ".config", "fontconfig", "conf.d", "99-kaiki-theme.conf"))
	if !strings.Contains(fcXML, "<string>JetBrainsMono Nerd Font</string>") || !strings.Contains(fcXML, "<string>Noto Sans CJK JP</string>") {
		t.Errorf("fontconfig 99-kaiki-theme.conf missing theme fonts:\n%s", fcXML)
	}
	assertTelegramThemeZIP(t, filepath.Join(home, ".cache", "kaiki", "telegram", "kaiki.tdesktop-theme"))
	assertObsidianNonDestructiveMerge(t, vaultDir)
	assertWMAndTermOutputs(t, home)
	assertAppsAndReadersOutputs(t, home)
	assertLiveSideEffects(t, hypr, kitty, sig, runner)
}

func assertLiveSideEffects(t *testing.T, hypr *fakeHypr, kitty *fakeKitty, sig *fakeSignaler, runner *fakeRunner) {
	t.Helper()
	if hypr.reloaded != 1 || hypr.cursor != "Bibata-Modern-Classic" || hypr.curSize != 24 {
		t.Errorf("hypr IPC state = (%d, %q, %d)", hypr.reloaded, hypr.cursor, hypr.curSize)
	}
	if kitty.colors["background"] != "#0e0d12" || kitty.colors["color15"] != "#e6e3f0" {
		t.Errorf("kitty broadcast colors = %+v", kitty.colors)
	}
	if !slices.Contains(sig.sent, syscall.SIGUSR2) || !slices.Contains(sig.sent, syscall.Signal(42)) {
		t.Errorf("waybar signals = %v, want SIGUSR2 and SIGRTMIN+8(42)", sig.sent)
	}
	for _, bin := range []string{"swaync-client", "tmux", "gsettings", "dbus-send", "pywalfox", "awww", "notify-send"} {
		if !runner.hasCall(bin) {
			t.Errorf("expected runner call to %q, got %v", bin, runner.calls)
		}
	}
	// kaikid plays the theme-switch sound itself: the notification must not
	// add the ordinary notification sound on top.
	for _, c := range runner.calls {
		if c[0] == "notify-send" && slices.Contains(c, "kaiki-theme") && !slices.Contains(c, "boolean:suppress-sound:true") {
			t.Errorf("theme notification without the suppress-sound hint: %v", c)
		}
	}
}

func seedInstalledAppDirs(t *testing.T, home, vaultDir string) {
	t.Helper()
	for _, rel := range []string{
		".config/hypr", ".config/waybar", ".config/swaync", ".config/rofi",
		".config/kitty", ".config/nvim", ".config/obsidian", ".config/chromium",
		".config/qt6ct", ".local/share/TelegramDesktop", ".local/share/kaiki/wallpapers/yomi",
		".config/kaiki",
	} {
		if err := os.MkdirAll(filepath.Join(home, rel), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(vaultDir, ".obsidian"), 0o750); err != nil {
		t.Fatalf("mkdir vault .obsidian: %v", err)
	}
	writeJSONFile(t, filepath.Join(home, ".config", "obsidian", "obsidian.json"), `{"vaults":{"v1":{"path":`+mustQuoteJSON(vaultDir)+`}}}`)
	writeJSONFile(t, filepath.Join(vaultDir, ".obsidian", "appearance.json"), `{"baseFontSize":15,"enabledCssSnippets":["user-custom"]}`)
	writeJSONFile(t, filepath.Join(home, ".local", "share", "kaiki", "wallpapers", "yomi", "01-yomi.png"), "png-stub")
	// Obsidian, Telegram and Chromium are opt-in; these tests cover every target.
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"), `{"builtin": {"obsidian": true, "telegram": true, "chromium": true}}`)
}

func seedFakeProc(t *testing.T) string {
	t.Helper()
	proc := t.TempDir()
	seedProc(t, proc, "4242", "waybar")
	seedProc(t, proc, "4243", "tmux: server")
	return proc
}

// seedProc puts a process into a stand-in for /proc.
func seedProc(t *testing.T, proc, pid, comm string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(proc, pid), 0o750); err != nil {
		t.Fatalf("mkdir proc pid: %v", err)
	}
	writeJSONFile(t, filepath.Join(proc, pid, "comm"), comm+"\n")
}

func assertGTK3LiveWrapperInvariant(t *testing.T, home, id string) {
	t.Helper()
	wrap := readFileStr(t, filepath.Join(home, ".local", "share", "themes", "kaiki-"+id, "gtk-3.0", "gtk.css"))
	if !strings.Contains(wrap, `@import url("file:///usr/share/themes/adw-gtk3-dark/gtk-3.0/gtk.css");`) {
		t.Errorf("gtk3 wrapper missing file:// @import: %q", wrap)
	}
	override := filepath.Join(home, ".config", "gtk-3.0", "gtk.css")
	info, err := os.Stat(override)
	if err != nil || info.Size() != 0 {
		t.Errorf("gtk-3.0/gtk.css must be 0 bytes (err=%v, size=%d)", err, sizeOrNeg(info))
	}
	ini := readFileStr(t, filepath.Join(home, ".config", "gtk-3.0", "settings.ini"))
	if !strings.Contains(ini, "gtk-theme-name=kaiki-"+id) {
		t.Errorf("gtk-3.0/settings.ini missing wrapper theme: %q", ini)
	}
}

func assertQtConfigs(t *testing.T, home, id string) {
	t.Helper()
	schemePath := filepath.Join(home, ".config", "qt6ct", "colors", "kaiki-"+id+".conf")
	scheme := readFileStr(t, schemePath)
	if !strings.Contains(scheme, "[ColorScheme]") || !strings.Contains(scheme, "active_colors=#ff") {
		t.Errorf("qt6ct color scheme invalid: %q", scheme)
	}
	conf := readFileStr(t, filepath.Join(home, ".config", "qt6ct", "qt6ct.conf"))
	if !strings.Contains(conf, "color_scheme_path="+schemePath) || !strings.Contains(conf, "style=Fusion") {
		t.Errorf("qt6ct.conf invalid: %q", conf)
	}
	kde := readFileStr(t, filepath.Join(home, ".config", "kdeglobals"))
	if !strings.Contains(kde, "[Colors:Window]") {
		t.Errorf("kdeglobals missing [Colors:Window]: %q", kde)
	}
}

func assertWMAndTermOutputs(t *testing.T, home string) {
	t.Helper()
	for path, needle := range map[string]string{
		".config/hypr/theme.lua":             `cursor = "Bibata-Modern-Classic"`,
		".config/hypr/hyprlock.conf":         "$LAYOUT",
		".config/waybar/theme.css":           "@define-color accent1 #c4b5dc;",
		".config/swaync/theme.css":           "@define-color bg0 #0e0d12;",
		".config/swaync/style.css":           `@import "theme.css";`,
		".config/rofi/theme.rasi":            "accent1: #c4b5dc;",
		".config/rofi/config.rasi":           `@import "theme.rasi"`,
		".config/kitty/theme.conf":           "background #0e0d12",
		".config/tmux/theme.conf":            `set -g status-style`,
		".config/nvim/lua/kaiki_palette.lua": `short = "YMI"`,
		".config/nvim/colors/kaiki.lua":      `vim.g.terminal_color_0 =`,
		".config/starship.toml":              `[character]`,
		".config/fastfetch/config.jsonc":     `"Theme"`,
	} {
		got := readFileStr(t, filepath.Join(home, path))
		if !strings.Contains(got, needle) {
			t.Errorf("%s missing %q", path, needle)
		}
	}
	hyprLua := readFileStr(t, filepath.Join(home, ".config", "hypr", "theme.lua"))
	if !strings.Contains(hyprLua, "rounding = 4,") || !strings.Contains(hyprLua, "border_size = 1,") {
		t.Errorf("hypr/theme.lua missing style-bundle rounding/border_size:\n%s", hyprLua)
	}
	if !strings.Contains(hyprLua, `idle_inhibit = "fullscreen"`) || !strings.Contains(hyprLua, "fullscreen_state_internal = 2") {
		t.Errorf("hypr/theme.lua does not keep the screen on for a fullscreen window:\n%s", hyprLua)
	}
	if !strings.Contains(hyprLua, `name = "float-kaiki-shell"`) || !strings.Contains(hyprLua, "float = true") {
		t.Errorf("hypr/theme.lua missing float-kaiki-shell window_rule:\n%s", hyprLua)
	}
	// theme.lua applies the geometry itself: a hyprland.lua that only loads the
	// file, and never reads the table it returns, still gets the theme's frame.
	for _, want := range []string{
		"general = { border_size = theme.border_size },",
		"decoration = { rounding = theme.rounding },",
	} {
		if !strings.Contains(hyprLua, want) {
			t.Errorf("hypr/theme.lua does not apply %q:\n%s", want, hyprLua)
		}
	}
	// The shell draws the frame of its own toplevel, so Hyprland must not draw a second one around it.
	for _, want := range []string{"rounding = 0,", "border_size = 0,", "no_shadow = true,", "no_blur = true,"} {
		if !strings.Contains(hyprLua, want) {
			t.Errorf("hypr/theme.lua float-kaiki-shell rule lacks %q:\n%s", want, hyprLua)
		}
	}
	hyprLock := readFileStr(t, filepath.Join(home, ".config", "hypr", "hyprlock.conf"))
	if !strings.Contains(hyprLock, "rgba(196,181,220, 0.85)") || !strings.Contains(hyprLock, "rounding = 4") {
		t.Errorf("hypr/hyprlock.conf missing themed input tokens:\n%s", hyprLock)
	}
	rofiTheme := readFileStr(t, filepath.Join(home, ".config", "rofi", "theme.rasi"))
	if !strings.Contains(rofiTheme, "ui-radius: 4px;") {
		t.Errorf("rofi/theme.rasi missing ui-radius:\n%s", rofiTheme)
	}
	nvimPal := readFileStr(t, filepath.Join(home, ".config", "nvim", "lua", "kaiki_palette.lua"))
	if !strings.Contains(nvimPal, `accent2_fg = `) {
		t.Errorf("kaiki_palette.lua missing accent2_fg:\n%s", nvimPal)
	}
	nvimColors := readFileStr(t, filepath.Join(home, ".config", "nvim", "colors", "kaiki.lua"))
	if !strings.Contains(nvimColors, `hi("@keyword"`) {
		t.Errorf("colors/kaiki.lua missing Treesitter highlights:\n%s", nvimColors)
	}
	kittyConf := readFileStr(t, filepath.Join(home, ".config", "kitty", "theme.conf"))
	if !strings.Contains(kittyConf, "text_fg_override_threshold 4.5 ratio") {
		t.Errorf("kitty/theme.conf missing text_fg_override_threshold:\n%s", kittyConf)
	}
}

func assertAppsAndReadersOutputs(t *testing.T, home string) {
	t.Helper()
	for path, needle := range map[string]string{
		".cache/wal/colors.json":                    `"color0"`,
		".cache/kaiki/chromium-theme/manifest.json": `"manifest_version": 3`,
		".config/zathura/zathurarc":                 `set recolor "true"`,
		".config/swayimg/init.lua":                  `swayimg.viewer.set_window_background(0xff0e0d12)`,
		".config/mpv/mpv.conf":                      `vo=gpu-next`,
		".config/mpv/script-opts/uosc.conf":         `foreground=c4b5dc`,
	} {
		got := readFileStr(t, filepath.Join(home, path))
		if !strings.Contains(got, needle) {
			t.Errorf("%s missing %q", path, needle)
		}
	}
	swayimgLua := readFileStr(t, filepath.Join(home, ".config", "swayimg", "init.lua"))
	if !strings.Contains(swayimgLua, "swayimg.text.color = 0xff") {
		t.Errorf("swayimg/init.lua missing valid swayimg.text.color assignment")
	}
}

func assertTelegramThemeZIP(t *testing.T, zipPath string) {
	t.Helper()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open telegram zip %s: %v", zipPath, err)
	}
	defer func() { _ = zr.Close() }()

	files := make(map[string][]byte)
	for _, f := range zr.File {
		rc, openErr := f.Open()
		if openErr != nil {
			t.Fatalf("open zip entry %s: %v", f.Name, openErr)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = data
	}
	colorsTxt := string(files["colors.tdesktop-theme"])
	if colorsTxt == "" || len(files["tiled.png"]) < 20 {
		t.Fatalf("telegram zip missing required files")
	}
	if strings.Contains(colorsTxt, "transparent") ||
		!strings.Contains(colorsTxt, "historyUnreadBarBg:") ||
		!strings.Contains(colorsTxt, "msgOutBg:") ||
		!strings.Contains(colorsTxt, "dialogsBg:") {
		t.Errorf("telegram theme violates invariants or incomplete palette: %q", colorsTxt)
	}
}

func assertObsidianNonDestructiveMerge(t *testing.T, vaultDir string) {
	t.Helper()
	raw := readFileStr(t, filepath.Join(vaultDir, ".obsidian", "appearance.json"))
	var ap map[string]any
	if err := json.Unmarshal([]byte(raw), &ap); err != nil {
		t.Fatalf("parse appearance.json: %v", err)
	}
	if ap["baseFontSize"] != float64(15) {
		t.Errorf("appearance.json clobbered baseFontSize: %+v", ap)
	}
	if ap["accentColor"] != "#c4b5dc" {
		t.Errorf("appearance.json accentColor = %v, want #c4b5dc", ap["accentColor"])
	}
	if snips, _ := ap["enabledCssSnippets"].([]any); len(snips) != 2 || snips[0] != "user-custom" || snips[1] != "kaiki" {
		t.Errorf("enabledCssSnippets = %v, want [user-custom kaiki]", snips)
	}
	css := readFileStr(t, filepath.Join(vaultDir, ".obsidian", "snippets", "kaiki.css"))
	if !strings.Contains(css, "--accent-h:") || !strings.Contains(css, "--h1-color:") {
		t.Errorf("obsidian kaiki.css missing full snippet tokens:\n%s", css)
	}
}

func TestQtTargetPreservesUnrelatedINISections(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	qt6Conf := filepath.Join(cfgDir, "qt6ct", "qt6ct.conf")
	kdePath := filepath.Join(cfgDir, "kdeglobals")
	if err := os.MkdirAll(filepath.Dir(qt6Conf), 0o700); err != nil {
		t.Fatal(err)
	}
	origQt6 := "[Appearance]\ncolor_scheme_path=/old/scheme.conf\ncustom_palette=false\nicon_theme=Adwaita\nstyle=kvantum\n\n[Interface]\ntoolbutton_style=4\n\n[Fonts]\nfixed=\"Fira Code,11\"\n"
	origKDE := "[General]\nTerminalApplication=kitty\nColorScheme=Old\n\n[KFileDialog Settings]\nShow hidden files=true\n"
	if err := os.WriteFile(qt6Conf, []byte(origQt6), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kdePath, []byte(origKDE), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := newWithBaseThemes(t, theme.Deps{
		ConfigDir: cfgDir,
		HomeDir:   home,
		CacheDir:  filepath.Join(home, ".cache"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".local", "share", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})
	if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	gotQt6 := readFileStr(t, qt6Conf)
	for _, want := range []string{
		"color_scheme_path=" + filepath.Join(cfgDir, "qt6ct", "colors", "kaiki-yomi.conf"),
		"custom_palette=true",
		"style=kvantum",
		"[Interface]",
		"toolbutton_style=4",
		"[Fonts]",
		`fixed="JetBrainsMono Nerd Font,10,-1,5,400,0,0,0,0,0,0,0,0,0,0,1"`,
		`general="JetBrainsMono Nerd Font,10,-1,5,400,0,0,0,0,0,0,0,0,0,0,1"`,
	} {
		if !strings.Contains(gotQt6, want) {
			t.Errorf("qt6ct.conf missing %q:\n%s", want, gotQt6)
		}
	}

	gotKDE := readFileStr(t, kdePath)
	for _, want := range []string{
		"TerminalApplication=kitty",
		"ColorScheme=Kaiki",
		"font=JetBrainsMono Nerd Font,10,-1,5,400,0,0,0,0,0,0,0,0,0,0,1",
		"fixed=JetBrainsMono Nerd Font,10,-1,5,400,0,0,0,0,0,0,0,0,0,0,1",
		"[KFileDialog Settings]",
		"Show hidden files=true",
		"[Colors:Window]",
	} {
		if !strings.Contains(gotKDE, want) {
			t.Errorf("kdeglobals missing %q:\n%s", want, gotKDE)
		}
	}
}

func TestCycleWallpaper(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	wpDir := filepath.Join(dataDir, "wallpapers", "yomi")
	if err := os.MkdirAll(wpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	w1 := filepath.Join(wpDir, "01.png")
	w2 := filepath.Join(wpDir, "02.jpg")
	if err := os.WriteFile(w1, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w2, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}

	stateFile := filepath.Join(dataDir, "state.json")
	runner := &fakeRunner{}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		DataDir:        dataDir,
		StateFile:      stateFile,
		WaylandDisplay: "wayland-1",
		Runner:         runner,
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	if err := svc.SaveState(theme.State{Theme: "yomi"}); err != nil {
		t.Fatal(err)
	}

	r1, err := svc.CycleWallpaper(context.Background(), "next", true)
	if err != nil || r1.Path != w1 || r1.Index != 0 || r1.Total != 2 {
		t.Fatalf("first next = (%+v, %v)", r1, err)
	}
	r2, err := svc.CycleWallpaper(context.Background(), "next", true)
	if err != nil || r2.Path != w2 || r2.Index != 1 {
		t.Fatalf("second next = (%+v, %v)", r2, err)
	}
	r3, err := svc.CycleWallpaper(context.Background(), "next", true)
	if err != nil || r3.Path != w1 || r3.Index != 0 {
		t.Fatalf("wrap next = (%+v, %v)", r3, err)
	}
	r4, err := svc.CycleWallpaper(context.Background(), "prev", false)
	if err != nil || r4.Path != w2 || r4.Index != 1 {
		t.Fatalf("wrap prev = (%+v, %v)", r4, err)
	}

	st := svc.LoadState()
	if st.Wallpapers["yomi"] != w2 {
		t.Errorf("persisted wallpaper = %q, want %q", st.Wallpapers["yomi"], w2)
	}

	runner.mu.Lock()
	calls := slices.Clone(runner.calls)
	runner.mu.Unlock()
	if len(calls) < 5 {
		t.Fatalf("expected 4 awww calls + notify-send, got %v", calls)
	}
	if calls[0][0] != "awww" || calls[0][1] != "img" || calls[0][2] != w1 || calls[0][6] != "30" {
		t.Errorf("unexpected first awww args: %v", calls[0])
	}
	if calls[3][0] != "awww" || calls[3][2] != w2 || calls[3][6] != "210" {
		t.Errorf("unexpected prev awww args: %v", calls[3])
	}
	if calls[4][0] != "notify-send" {
		t.Errorf("expected notify-send on noNotify=false, got %v", calls[4])
	}

	setRes, err := svc.SetWallpaper(context.Background(), w1, true)
	if err != nil || setRes.Path != w1 || setRes.Index != 0 || setRes.Total != 2 {
		t.Fatalf("SetWallpaper = (%+v, %v)", setRes, err)
	}
	if st := svc.LoadState(); st.Wallpapers["yomi"] != w1 {
		t.Errorf("SetWallpaper persisted %q, want %q", st.Wallpapers["yomi"], w1)
	}
}

func TestCycleWallpaperFallsBackToSystemWallpapersDir(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	sysDataDir := filepath.Join(home, "sys-kaiki")
	sysYomiDir := filepath.Join(sysDataDir, "wallpapers", "yomi")
	otherUserDir := filepath.Join(dataDir, "wallpapers", "legacy")
	if err := os.MkdirAll(sysYomiDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(otherUserDir, 0o700); err != nil {
		t.Fatal(err)
	}
	w1 := filepath.Join(sysYomiDir, "01.png")
	w2 := filepath.Join(sysYomiDir, "02.jpg")
	if err := os.WriteFile(w1, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w2, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Sibling theme folders must not leak into yomi's wallpapers.
	if err := os.WriteFile(filepath.Join(otherUserDir, "99-other.png"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:       home,
		DataDir:       dataDir,
		SystemDataDir: sysDataDir,
		StateFile:     filepath.Join(dataDir, "state.json"),
		LookPath:      func(string) (string, error) { return "", os.ErrNotExist },
	})
	if err := svc.SaveState(theme.State{Theme: "yomi"}); err != nil {
		t.Fatal(err)
	}

	r1, err := svc.CycleWallpaper(context.Background(), "next", true)
	if err != nil || r1.Path != w1 || r1.Total != 2 {
		t.Fatalf("CycleWallpaper(next) = (%+v, %v), want %q (total 2)", r1, err, w1)
	}
	r2, err := svc.CycleWallpaper(context.Background(), "prev", true)
	if err != nil || r2.Path != w2 || r2.Index != 1 {
		t.Fatalf("CycleWallpaper(prev) = (%+v, %v), want %q (index 1)", r2, err, w2)
	}
	if st := svc.LoadState(); st.Wallpapers["yomi"] != w2 {
		t.Errorf("persisted system wallpaper = %q, want %q", st.Wallpapers["yomi"], w2)
	}
}

func TestUserTemplateOverride(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	tplDir := filepath.Join(cfgDir, "kaiki", "templates")
	if err := os.MkdirAll(tplDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, app := range []string{"waybar", "swaync"} {
		if err := os.MkdirAll(filepath.Join(cfgDir, app), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	override := "/* user override {{ .ID }} {{ stripHash .Colors.Accent1 }} rgb={{ rgbCSV .Colors.Accent1 }} */\n"
	if err := os.WriteFile(filepath.Join(tplDir, "waybar.css.tmpl"), []byte(override), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})
	rep, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	for _, tr := range rep.Results {
		if tr.Status == "failed" {
			t.Errorf("target %s failed: %s", tr.Name, tr.Error)
		}
	}

	gotWaybar := readFileStr(t, filepath.Join(cfgDir, "waybar", "theme.css"))
	if !strings.Contains(gotWaybar, "/* user override yomi c4b5dc rgb=196,181,220 */") {
		t.Errorf("waybar did not use user override:\n%s", gotWaybar)
	}
	gotSwaync := readFileStr(t, filepath.Join(cfgDir, "swaync", "theme.css"))
	if !strings.Contains(gotSwaync, "@define-color accent1 #c4b5dc;") {
		t.Errorf("swaync did not fall back to embedded template:\n%s", gotSwaync)
	}
}

func TestInvalidUserTemplateReturnsError(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	tplDir := filepath.Join(cfgDir, "kaiki", "templates")
	if err := os.MkdirAll(tplDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfgDir, "waybar"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tplDir, "waybar.css.tmpl"), []byte("{{ .Broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})
	rep, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	var waybarStatus string
	for _, tr := range rep.Results {
		if tr.Name == "waybar" {
			waybarStatus = tr.Status
		}
	}
	if waybarStatus != "failed" {
		t.Errorf("waybar status = %q, want failed", waybarStatus)
	}
}

func readFileStr(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func mustQuoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestRofiTargetEntrypointSync(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	rofiDir := filepath.Join(cfgDir, "rofi")
	if err := os.MkdirAll(rofiDir, 0o750); err != nil {
		t.Fatal(err)
	}
	// An entry file that exists is the user's: it is never rewritten, whatever
	// it holds, dmenu.rasi included.
	customCfg := "/* user custom rofi */\n* {\n    bg0: #0a0d16;\n    accent1: #4ff0e5;\n}\nwindow { width: 600px; border-color: #ffffff; }\n"
	cfgPath := filepath.Join(rofiDir, "config.rasi")
	dmenuPath := filepath.Join(rofiDir, "dmenu.rasi")
	writeJSONFile(t, cfgPath, customCfg)
	writeJSONFile(t, dmenuPath, customCfg)

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	if _, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{}); err != nil {
		t.Fatalf("Apply(kage) failed: %v", err)
	}
	for _, p := range []string{cfgPath, dmenuPath} {
		if got := readFileStr(t, p); got != customCfg {
			t.Errorf("%s was rewritten:\n%s", p, got)
		}
	}
	if gotTheme := readFileStr(t, filepath.Join(rofiDir, "theme.rasi")); !strings.Contains(gotTheme, "/* Auto-generated by kaiki theme (kage, dark) */") {
		t.Errorf("theme.rasi not updated to kage:\n%s", gotTheme)
	}
}

// rofi merges its built-in theme under ours, and that theme still styles
// widgets the launcher config never names (the error dialog's textbox, the
// -mesg separator) through its own palette variables. Left unset they fall back
// to a dark Solarized teal, which is unreadable on a dark KaikiDE theme.
func TestRofiThemeMapsBuiltinPalette(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	if err := os.MkdirAll(filepath.Join(cfgDir, "rofi"), 0o750); err != nil {
		t.Fatal(err)
	}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	for _, id := range []string{"yomi", "shiro"} {
		if _, err := svc.Apply(context.Background(), id, theme.ApplyOptions{}); err != nil {
			t.Fatalf("Apply(%s) failed: %v", id, err)
		}
		vars := rasiVars(readFileStr(t, filepath.Join(cfgDir, "rofi", "theme.rasi")))
		for builtin, own := range map[string]string{
			"foreground":     "fg0",
			"background":     "bg0",
			"separatorcolor": "border-in",
			"border-color":   "border-in",
		} {
			if vars[own] == "" {
				t.Fatalf("%s: theme.rasi has no %s variable", id, own)
			}
			if vars[builtin] != vars[own] {
				t.Errorf("%s: %s = %q, want the theme's %s %q", id, builtin, vars[builtin], own, vars[own])
			}
		}
		// The built-in theme paints every second row (element alternate.*)
		// with lightbg, a Solarized cream: alternate rows must look like
		// the others, and no built-in colour may stay rofi's own.
		for _, pair := range [][2]string{
			{"alternate-normal-background", "normal-background"},
			{"alternate-normal-foreground", "normal-foreground"},
			{"alternate-active-background", "active-background"},
			{"alternate-active-foreground", "active-foreground"},
			{"alternate-urgent-background", "urgent-background"},
			{"alternate-urgent-foreground", "urgent-foreground"},
		} {
			if vars[pair[0]] == "" || vars[pair[0]] != vars[pair[1]] {
				t.Errorf("%s: %s = %q, want it equal to %s %q", id, pair[0], vars[pair[0]], pair[1], vars[pair[1]])
			}
		}
		for _, name := range []string{"lightbg", "lightfg", "blue", "red", "selected-normal-background", "selected-normal-foreground", "selected-active-background", "selected-urgent-background"} {
			if vars[name] == "" {
				t.Errorf("%s: theme.rasi leaves rofi's built-in %s", id, name)
			}
		}
	}
}

// rasiVars reads the "name: value;" lines of a rasi file into a map.
func rasiVars(content string) map[string]string {
	vars := map[string]string{}
	for line := range strings.SplitSeq(content, "\n") {
		name, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || !strings.HasSuffix(value, ";") {
			continue
		}
		vars[name] = strings.TrimSuffix(strings.TrimSpace(value), ";")
	}
	return vars
}

func TestWallpaperSwitchUpdatesRofiBanner(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	rofiDir := filepath.Join(cfgDir, "rofi")
	wpDir := filepath.Join(home, ".local", "share", "kaiki", "wallpapers", "plain")
	if err := os.MkdirAll(rofiDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wpDir, 0o750); err != nil {
		t.Fatal(err)
	}
	w1 := filepath.Join(wpDir, "01-alpha.png")
	w2 := filepath.Join(wpDir, "02-beta.png")
	writeJSONFile(t, w1, "png-1")
	writeJSONFile(t, w2, "png-2")

	// A theme with a sprite shows that instead.
	if err := os.MkdirAll(filepath.Join(cfgDir, "kaiki", "themes"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "themes", "plain.json"), `{"id":"plain","extends":"kage","label":"Plain","fastfetch":{"logo":""}}`)

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})
	if err := svc.SaveState(theme.State{Theme: "plain", Wallpapers: map[string]string{}}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.SetWallpaper(context.Background(), w2, true); err != nil {
		t.Fatalf("SetWallpaper failed: %v", err)
	}
	themeRasi := filepath.Join(rofiDir, "theme.rasi")
	if got := readFileStr(t, themeRasi); !strings.Contains(got, w2) {
		t.Errorf("rofi/theme.rasi after SetWallpaper missing %q:\n%s", w2, got)
	}

	if _, err := svc.CycleWallpaper(context.Background(), "next", true); err != nil {
		t.Fatalf("CycleWallpaper failed: %v", err)
	}
	if got := readFileStr(t, themeRasi); !strings.Contains(got, w1) {
		t.Errorf("rofi/theme.rasi after CycleWallpaper missing %q:\n%s", w1, got)
	}
}

func TestSwayncStyleAndNeovimPluginsKeepUserFiles(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	swayncStyle := filepath.Join(cfgDir, "swaync", "style.css")
	if err := os.MkdirAll(filepath.Dir(swayncStyle), 0o750); err != nil {
		t.Fatal(err)
	}
	customCSS := "/* user swaync */\n@define-color bg0 #0a0d16;\n@define-color accent1 #4ff0e5;\n.control-center { background: #111111; }\n"
	writeJSONFile(t, swayncStyle, customCSS)

	pluginsDir := filepath.Join(cfgDir, "nvim", "lua", "plugins")
	if err := os.MkdirAll(pluginsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	userPlugin := filepath.Join(pluginsDir, "z_user.lua")
	writeJSONFile(t, userPlugin, "-- user custom plugin\nreturn {}\n")

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})
	if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{}); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	if got := readFileStr(t, swayncStyle); got != customCSS {
		t.Errorf("custom swaync style.css overwritten:\n%s", got)
	}
	gotKaikiPlugin := readFileStr(t, filepath.Join(pluginsDir, "z_kaiki.lua"))
	if !strings.Contains(gotKaikiPlugin, `vim.cmd.colorscheme, "kaiki"`) || !strings.Contains(gotKaikiPlugin, `fname ~= "kaiki.lua"`) {
		t.Errorf("z_kaiki.lua missing kaiki colorscheme/watcher:\n%s", gotKaikiPlugin)
	}
	if gotUser := readFileStr(t, userPlugin); !strings.Contains(gotUser, "-- user custom plugin") {
		t.Errorf("z_user.lua was unexpectedly modified:\n%s", gotUser)
	}
}

func TestQtTargetDolphinRepaintAndKDEAccent(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	if err := os.MkdirAll(filepath.Join(cfgDir, "qt6ct"), 0o750); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{
		qdbusOut: "org.kde.kded6\norg.kde.dolphin-4242\n",
	}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		ConfigDir:      cfgDir,
		CacheDir:       filepath.Join(home, ".cache"),
		DataDir:        filepath.Join(home, ".local", "share", "kaiki"),
		StateFile:      filepath.Join(home, ".cache", "kaiki", "state.json"),
		WaylandDisplay: "wayland-1",
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:         runner,
	})
	if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{}); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	kde := readFileStr(t, filepath.Join(cfgDir, "kdeglobals"))
	if !strings.Contains(kde, "LastUsedCustomAccentColor=196,181,220") {
		t.Errorf("kdeglobals missing LastUsedCustomAccentColor:\n%s", kde)
	}
	if !runner.hasCallWithArg("qdbus6", "org.kde.dolphin-4242") {
		t.Errorf("expected qdbus6 dolphin repaint call, got %v", runner.calls)
	}
}

func TestHyprlockTargetDarkLightAndWallpaperSync(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	wpDir := filepath.Join(home, ".local", "share", "kaiki", "wallpapers", "yomi")
	if err := os.MkdirAll(filepath.Join(cfgDir, "hypr"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wpDir, 0o750); err != nil {
		t.Fatal(err)
	}
	w1 := filepath.Join(wpDir, "01-moon.png")
	w2 := filepath.Join(wpDir, "02-dusk.png")
	writeJSONFile(t, w1, "png-1")
	writeJSONFile(t, w2, "png-2")

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath: func(bin string) (string, error) {
			if bin == "hyprlock" {
				return "/usr/bin/hyprlock", nil
			}
			return "", os.ErrNotExist
		},
	})

	// Dark theme with wallpaper uses active wallpaper path and dark brightness 0.72.
	if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{}); err != nil {
		t.Fatalf("Apply(yomi) failed: %v", err)
	}
	lockPath := filepath.Join(cfgDir, "hypr", "hyprlock.conf")
	gotYomi := readFileStr(t, lockPath)
	if !strings.Contains(gotYomi, "path = "+w1) || !strings.Contains(gotYomi, "brightness = 0.72") {
		t.Errorf("yomi hyprlock.conf unexpected:\n%s", gotYomi)
	}

	// SetWallpaper syncs hyprlock.conf path immediately.
	if _, err := svc.SetWallpaper(context.Background(), w2, true); err != nil {
		t.Fatalf("SetWallpaper failed: %v", err)
	}
	if got := readFileStr(t, lockPath); !strings.Contains(got, "path = "+w2) {
		t.Errorf("hyprlock.conf after SetWallpaper missing %q:\n%s", w2, got)
	}

	// Light theme without wallpapers falls back to screenshot background and brightness 0.92.
	if _, err := svc.Apply(context.Background(), "shiro", theme.ApplyOptions{}); err != nil {
		t.Fatalf("Apply(shiro) failed: %v", err)
	}
	gotShiro := readFileStr(t, lockPath)
	if !strings.Contains(gotShiro, "path = screenshot") || !strings.Contains(gotShiro, "brightness = 0.92") {
		t.Errorf("shiro hyprlock.conf unexpected:\n%s", gotShiro)
	}
}

func sizeOrNeg(info os.FileInfo) int64 {
	if info == nil {
		return -1
	}
	return info.Size()
}

func TestThemeFontsPropagationAcrossTargetsAndNvimCompletion(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	userThemes := filepath.Join(cfgDir, "kaiki", "themes")
	vaultDir := filepath.Join(home, "Vault")
	for _, d := range []string{
		userThemes,
		filepath.Join(cfgDir, "nvim", "lua", "plugins"),
		filepath.Join(cfgDir, "obsidian"),
		filepath.Join(vaultDir, ".obsidian"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	writeJSONFile(t, filepath.Join(userThemes, "font-test.json"), `{
		"label": "Font Test",
		"fonts": {
			"ui": "IBM Plex Sans",
			"mono": "Iosevka Nerd Font",
			"cjk": "Noto Sans CJK SC",
			"size": 11
		},
		"colors": {"bg0": "#0e0d12", "accent1": "#c4b5dc"}
	}`)
	vaultJSON, _ := json.Marshal(vaultDir)
	writeJSONFile(t, filepath.Join(cfgDir, "obsidian", "obsidian.json"), `{"vaults":{"v1":{"path":`+string(vaultJSON)+`}}}`)
	writeJSONFile(t, filepath.Join(vaultDir, ".obsidian", "appearance.json"), `{}`)
	writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "targets.json"), `{"builtin": {"obsidian": true}}`)

	runner := &fakeRunner{}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		ConfigDir:      cfgDir,
		DataDir:        filepath.Join(home, ".local", "share", "kaiki"),
		StateFile:      filepath.Join(home, ".cache", "kaiki", "state.json"),
		UserThemesDir:  userThemes,
		WaylandDisplay: "wayland-1",
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:         runner,
	})
	rep, err := svc.Apply(context.Background(), "font-test", theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if rep.Failed != 0 {
		t.Fatalf("Apply had failures: %+v", rep.Results)
	}

	checks := []struct {
		rel  string
		want string
	}{
		{"gtk-3.0/settings.ini", "gtk-font-name=IBM Plex Sans 11"},
		{"hypr/hyprlock.conf", "font_family = Iosevka Nerd Font Bold"},
		{"hypr/hyprlock.conf", "font_family = IBM Plex Sans"},
		{"kitty/theme.conf", "font_family Iosevka Nerd Font"},
		{"zathura/zathurarc", `set font "Iosevka Nerd Font 11"`},
		{"mpv/mpv.conf", `osd-font="IBM Plex Sans"`},
		{"swayimg/init.lua", `swayimg.text.font = "Iosevka Nerd Font"`},
		{"swaync/style.css", `"IBM Plex Sans", "Noto Sans CJK SC"`},
		{"rofi/config.rasi", `font: "IBM Plex Sans 11";`},
		{"waybar/theme.css", `font-family: "IBM Plex Sans", "Iosevka Nerd Font", "JetBrainsMono Nerd Font", "Symbols Nerd Font", "Noto Sans CJK SC", sans-serif;`},
		{"fontconfig/conf.d/99-kaiki-theme.conf", "<string>IBM Plex Sans</string>"},
		{"fontconfig/conf.d/99-kaiki-theme.conf", "<string>Iosevka Nerd Font</string>"},
		{"fontconfig/conf.d/99-kaiki-theme.conf", "<string>Noto Sans CJK SC</string>"},
		{"nvim/lua/plugins/z_kaiki.lua", `"font-test"`},
	}
	for _, tc := range checks {
		got := readFileStr(t, filepath.Join(cfgDir, tc.rel))
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s missing %q:\n%s", tc.rel, tc.want, got)
		}
	}
	obsCSS := readFileStr(t, filepath.Join(vaultDir, ".obsidian", "snippets", "kaiki.css"))
	if !strings.Contains(obsCSS, `--font-interface-theme: "IBM Plex Sans"`) ||
		!strings.Contains(obsCSS, `--font-monospace-override: "Iosevka Nerd Font"`) {
		t.Errorf("obsidian kaiki.css missing font variables:\n%s", obsCSS)
	}
	if !runner.hasCallWithArg("gsettings", "IBM Plex Sans 11") || !runner.hasCallWithArg("gsettings", "Iosevka Nerd Font 11") {
		t.Errorf("expected gsettings UI and mono font calls, got %v", runner.calls)
	}
}

func TestDeclarativeTargetsApplySkipAndReload(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	tplDir := filepath.Join(cfgDir, "kaiki", "templates")
	btopDir := filepath.Join(cfgDir, "btop")
	for _, d := range []string{tplDir, btopDir} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	writeJSONFile(t, filepath.Join(tplDir, "btop.theme.tmpl"), "main_bg={{ .Colors.BG0 }}\nfont={{ .Fonts.Mono }}\n")
	writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "targets.json"), `{"targets": [
  {"name": "btop-custom", "template": "btop.theme.tmpl", "output": "~/.config/btop/themes/kaiki.theme",
   "if_bin": "btop", "if_path": "~/.config/btop", "reload_cmd": ["pkill", "-USR2", "btop"]},
  {"name": "missing-app", "template": "btop.theme.tmpl", "output": "~/.config/missing-app/kaiki.theme",
   "if_bin": "missing-app-bin"}
]}`)

	runner := &fakeRunner{}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		ConfigDir:      cfgDir,
		DataDir:        filepath.Join(home, ".local", "share", "kaiki"),
		StateFile:      filepath.Join(home, ".cache", "kaiki", "state.json"),
		WaylandDisplay: "wayland-1",
		LookPath: func(bin string) (string, error) {
			if bin == "btop" {
				return "/usr/bin/btop", nil
			}
			return "", os.ErrNotExist
		},
		Runner: runner,
	})
	var mu sync.Mutex
	steps := map[string]bool{}
	ctx := trace.WithRecorder(context.Background(), func(sp trace.Span) {
		mu.Lock()
		defer mu.Unlock()
		steps[sp.Name] = true
	})
	rep, err := svc.Apply(ctx, "yomi", theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	if rep.Failed != 0 {
		t.Fatalf("unexpected failed targets: %+v", rep.Results)
	}

	if steps["btop-custom"] || !steps["declared"] {
		t.Errorf("steps = %v, want the user's target without its name", steps)
	}

	gotOut := readFileStr(t, filepath.Join(btopDir, "themes", "kaiki.theme"))
	if !strings.Contains(gotOut, "main_bg=#0e0d12") || !strings.Contains(gotOut, "font=JetBrainsMono Nerd Font") {
		t.Errorf("btop declarative output unexpected:\n%s", gotOut)
	}
	if !runner.hasCallWithArg("pkill", "-USR2") {
		t.Errorf("expected pkill -USR2 btop reload call, got %v", runner.calls)
	}
	if pathExistsForTest(filepath.Join(cfgDir, "missing-app", "kaiki.theme")) {
		t.Errorf("missing-app should have been skipped when binary absent")
	}
}

func TestDeclarativeTargetsSecurityAndValidation(t *testing.T) {
	t.Parallel()

	t.Run("rejects traversal symlink and collisions", func(t *testing.T) {
		t.Parallel()
		outside := t.TempDir()
		home := t.TempDir()
		cfgDir := filepath.Join(home, ".config")
		if err := os.MkdirAll(filepath.Join(cfgDir, "kaiki"), 0o750); err != nil {
			t.Fatal(err)
		}
		escapeLink := filepath.Join(home, "escape-link")
		if err := os.Symlink(outside, escapeLink); err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "targets.json"), `{"targets": [
  {"name": "abs-etc", "template": "kitty.conf.tmpl", "output": "/etc/passwd"},
  {"name": "rel-escape", "template": "kitty.conf.tmpl", "output": "~/.config/../../etc/evil"},
  {"name": "sym-escape", "template": "kitty.conf.tmpl", "output": "~/escape-link/pwned.conf"},
  {"name": "bad-tpl", "template": "../secret.tmpl", "output": "~/.config/foo/out.conf"},
  {"name": "kitty", "template": "kitty.conf.tmpl", "output": "~/.config/foo/kitty.conf"}
]}`)

		svc := newWithBaseThemes(t, theme.Deps{
			HomeDir:   home,
			ConfigDir: cfgDir,
			StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
			LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
		})
		rep, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{DryRun: true, NoNotify: true})
		if err != nil {
			t.Fatalf("Apply dry-run returned err: %v", err)
		}
		if rep.Failed != 5 {
			t.Fatalf("rep.Failed = %d, want 5; results=%+v", rep.Failed, rep.Results)
		}
	})

	t.Run("rejects malformed json even in dry-run", func(t *testing.T) {
		t.Parallel()
		home := t.TempDir()
		cfgDir := filepath.Join(home, ".config")
		if err := os.MkdirAll(filepath.Join(cfgDir, "kaiki"), 0o750); err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "targets.json"), `{"targets": [broken`)

		svc := newWithBaseThemes(t, theme.Deps{
			HomeDir:   home,
			ConfigDir: cfgDir,
			StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
			LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
		})
		rep, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{DryRun: true, NoNotify: true})
		if err != nil {
			t.Fatalf("Apply dry-run returned err: %v", err)
		}
		if rep.Failed != 1 {
			t.Fatalf("rep.Failed = %d, want 1; results=%+v", rep.Failed, rep.Results)
		}
	})
}

func pathExistsForTest(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestFirefoxPywalfoxContrastAcrossAllThemesAndEdgePalettes(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	themesDir := filepath.Join(cfgDir, "kaiki", "themes")
	if err := os.MkdirAll(themesDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".mozilla"), 0o750); err != nil {
		t.Fatal(err)
	}

	writeJSONFile(t, filepath.Join(themesDir, "edge-light.json"), `{
  "id": "edge-light",
  "label": "Edge Light",
  "variant": "light",
  "colors": {
    "bg0": "#f4f4f6",
    "fg0": "#505050",
    "fg1": "#3a3a3a",
    "accent1": "#3563d8"
  }
}`)
	writeJSONFile(t, filepath.Join(themesDir, "edge-dark.json"), `{
  "id": "edge-dark",
  "label": "Edge Dark",
  "variant": "dark",
  "colors": {
    "bg0": "#121218",
    "bg1": "#3c3c4c",
    "accent1": "#7aa2f7"
  }
}`)

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		StateFile: filepath.Join(home, ".cache", "kaiki", "state.json"),
		LookPath:  func(string) (string, error) { return "", os.ErrNotExist },
	})

	cases := []struct {
		id      string
		variant string
	}{
		{"kage", "dark"},
		{"yomi", "dark"},
		{"shiro", "light"},
		{"edge-light", "light"},
		{"edge-dark", "dark"},
	}

	for _, tc := range cases {
		if _, err := svc.Apply(context.Background(), tc.id, theme.ApplyOptions{NoNotify: true}); err != nil {
			t.Fatalf("Apply(%s) failed: %v", tc.id, err)
		}
		var wal struct {
			Colors map[string]string `json:"colors"`
		}
		raw := readFileStr(t, filepath.Join(home, ".cache", "wal", "colors.json"))
		if err := json.Unmarshal([]byte(raw), &wal); err != nil {
			t.Fatalf("parse wal colors.json for %s: %v", tc.id, err)
		}
		assertPywalfoxWCAG(t, tc.id, tc.variant, wal.Colors)
	}
}

func assertPywalfoxWCAG(t *testing.T, id, variant string, colors map[string]string) {
	t.Helper()
	white := wcag.RGB{R: 255, G: 255, B: 255}
	c0 := mustParseHexTest(t, id, "color0", colors["color0"])
	c3 := mustParseHexTest(t, id, "color3", colors["color3"])
	c7 := mustParseHexTest(t, id, "color7", colors["color7"])
	c15 := mustParseHexTest(t, id, "color15", colors["color15"])

	c16 := pywalfoxDeriveTest(c0, 1.25, 0, 255)
	c18 := pywalfoxDeriveTest(c0, 1.85, 0, 255)
	c19 := pywalfoxDeriveTest(c7, 0.1, 205, 220)

	if variant == "light" {
		checkMinAA(t, id, "color16 (toolbar_field_text) on #ffffff", c16, white)
		checkMinAA(t, id, "color16 (tab_background_text) on color19", c16, c19)
		checkMinAA(t, id, "color0 (toolbar_field_text_focus) on #ffffff", c0, white)
		checkMinAA(t, id, "color3 (icons) on #ffffff", c3, white)
		return
	}
	checkMinAA(t, id, "color15 (toolbar_field_text) on color18", c15, c18)
	checkMinAA(t, id, "#ffffff (toolbar_field_text_focus) on color18", white, c18)
	checkMinAA(t, id, "color15 on color16 (toolbar)", c15, c16)
}

func checkMinAA(t *testing.T, id, label string, fg, bg wcag.RGB) {
	t.Helper()
	const minAA = 4.5
	if got := wcag.ContrastRatio(fg, bg); got < minAA {
		t.Errorf("%s %s contrast = %.2f:1 < %.1f:1 (fg=%s bg=%s)", id, label, got, minAA, fg.Hex(), bg.Hex())
	}
}

func mustParseHexTest(t *testing.T, id, slot, hexStr string) wcag.RGB {
	t.Helper()
	c, err := wcag.ParseHex(hexStr)
	if err != nil {
		t.Fatalf("%s invalid %s=%q: %v", id, slot, hexStr, err)
	}
	return c
}

func pywalfoxDeriveTest(c wcag.RGB, mod float64, minVal, maxVal float64) wcag.RGB {
	if c.R == 0 && c.G == 0 && c.B == 0 && mod > 0 {
		c = wcag.RGB{R: 0x0d, G: 0x0d, B: 0x0d}
	}
	scale := func(v uint8) uint8 {
		f := math.Round(float64(v) + float64(v)*mod)
		if f < minVal {
			f = minVal
		}
		if f > maxVal {
			f = maxVal
		}
		return uint8(f)
	}
	return wcag.RGB{R: scale(c.R), G: scale(c.G), B: scale(c.B)}
}
