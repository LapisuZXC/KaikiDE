package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/assets"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestDaemonUIRPCsOverSocket(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "run"))
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	addBaseThemes(t)

	sock := filepath.Join(tmp, "kaiki-ui-rpc.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- app.RunDaemon(ctx, []string{"--socket=" + sock}, &stdout, &stderr, app.Hardware{})
	}()

	client := dialTestDaemon(t, sock)
	defer func() { _ = client.Close() }()

	srcWall := filepath.Join(tmp, "wall.png")
	writeAppTestPNG(t, srcWall, image.NewRGBA(image.Rect(0, 0, 1920, 1080)))

	// 1. assets.import + assets.list
	var impRes struct {
		ThemeID  string                  `json:"theme_id"`
		Imported []assets.WallpaperEntry `json:"imported"`
	}
	if err := client.Call(context.Background(), protocol.MethodAssetsImport, map[string]any{
		"theme_id": "yomi",
		"paths":    []string{srcWall},
	}, &impRes); err != nil {
		t.Fatalf("v1/assets.import: %v", err)
	}
	if impRes.ThemeID != "yomi" || len(impRes.Imported) != 1 {
		t.Fatalf("unexpected import result: %+v", impRes)
	}

	var listRes struct {
		ThemeID string                  `json:"theme_id"`
		Items   []assets.WallpaperEntry `json:"items"`
	}
	if err := client.Call(context.Background(), protocol.MethodAssetsList, map[string]string{
		"theme_id": "yomi",
	}, &listRes); err != nil || len(listRes.Items) != 1 {
		t.Fatalf("v1/assets.list = (%+v, %v)", listRes, err)
	}

	// 2. anim.set
	cfg := anim.DefaultConfig()
	cfg.WindowStyle = anim.StylePaper
	var animRes struct {
		Config anim.Config      `json:"config"`
		Apply  anim.ApplyReport `json:"apply"`
	}
	if err := client.Call(context.Background(), protocol.MethodAnimSet, cfg, &animRes); err != nil {
		t.Fatalf("v1/anim.set: %v", err)
	}
	if animRes.Config.WindowStyle != anim.StylePaper || !animRes.Apply.Written {
		t.Fatalf("unexpected anim.set result: %+v", animRes)
	}

	// 3. theme.switch -> theme.wallpaper & theme.set_wallpaper
	var switchRep theme.ApplyReport
	if err := client.Call(context.Background(), protocol.MethodThemeSwitch, map[string]any{
		"target":    "yomi",
		"no_notify": true,
	}, &switchRep); err != nil {
		t.Fatalf("v1/theme.switch: %v", err)
	}

	var wpRes theme.WallpaperResult
	if err := client.Call(context.Background(), protocol.MethodThemeWallpaper, map[string]any{
		"direction": "next",
		"no_notify": true,
	}, &wpRes); err != nil || wpRes.ThemeID != "yomi" {
		t.Fatalf("v1/theme.wallpaper = (%+v, %v)", wpRes, err)
	}

	var setWPRes theme.WallpaperResult
	if err := client.Call(context.Background(), protocol.MethodThemeSetWallpaper, map[string]any{
		"path":      impRes.Imported[0].Path,
		"no_notify": true,
	}, &setWPRes); err != nil || setWPRes.Path != impRes.Imported[0].Path {
		t.Fatalf("v1/theme.set_wallpaper = (%+v, %v)", setWPRes, err)
	}

	// The hub marks the wallpaper in use, so the list names it.
	var used struct {
		Current string `json:"current"`
	}
	if err := client.Call(context.Background(), protocol.MethodAssetsList, map[string]string{
		"theme_id": "yomi",
	}, &used); err != nil || used.Current != setWPRes.Path {
		t.Fatalf("v1/assets.list current = (%q, %v), want %q", used.Current, err, setWPRes.Path)
	}

	// 4. keybinds.list
	var binds []menu.KeybindEntry
	if err := client.Call(context.Background(), protocol.MethodKeybindsList, map[string]string{
		"category": "apps",
	}, &binds); err != nil || len(binds) == 0 {
		t.Fatalf("v1/keybinds.list = (%d entries, %v)", len(binds), err)
	}

	// Fonts in other apps: targets.json through the hub's page.
	var fontApps theme.FontAppsStatus
	if err := client.Call(context.Background(), protocol.MethodThemeFontAppsSet, map[string]any{"add": " Pritunl "}, &fontApps); err != nil || len(fontApps.Apps) != 1 || fontApps.Apps[0].Program != "Pritunl" {
		t.Fatalf("v1/theme.font_apps_set = (%+v, %v)", fontApps, err)
	}
	fontApps = theme.FontAppsStatus{}
	if err := client.Call(context.Background(), protocol.MethodThemeFontApps, nil, &fontApps); err != nil || len(fontApps.Apps) != 1 || fontApps.Open == nil {
		t.Fatalf("v1/theme.font_apps = (%+v, %v)", fontApps, err)
	}
	if err := client.Call(context.Background(), protocol.MethodThemeFontAppsSet, map[string]any{"add": "a/b"}, nil); err == nil {
		t.Error("v1/theme.font_apps_set took a path for a program")
	}

	// 5. theme.fonts_import -> theme.fonts_list -> theme.fonts_set -> theme.fonts_delete
	srcFont := filepath.Join(tmp, "TestFont.ttf")
	if err := os.WriteFile(srcFont, append([]byte{0x00, 0x01, 0x00, 0x00}, []byte("dummy-ttf")...), 0o600); err != nil {
		t.Fatal(err)
	}
	var fontImp theme.FontImportResult
	if err := client.Call(context.Background(), protocol.MethodThemeFontsImport, map[string]any{
		"paths": []string{srcFont},
	}, &fontImp); err != nil || len(fontImp.Imported) != 1 {
		t.Fatalf("v1/theme.fonts_import = (%+v, %v)", fontImp, err)
	}
	var fontCat theme.FontsCatalog
	if err := client.Call(context.Background(), protocol.MethodThemeFontsSet, map[string]any{
		"ui":   "Inter",
		"size": 12,
	}, &fontCat); err != nil || !fontCat.HasOverride || fontCat.Active.UI != "Inter" || fontCat.Active.Size != 12 {
		t.Fatalf("v1/theme.fonts_set = (%+v, %v)", fontCat, err)
	}
	var fontList theme.FontsCatalog
	if err := client.Call(context.Background(), protocol.MethodThemeFontsList, struct{}{}, &fontList); err != nil || len(fontList.Imported) != 1 || fontList.Active.UI != "Inter" {
		t.Fatalf("v1/theme.fonts_list = (%+v, %v)", fontList, err)
	}
	if err := client.Call(context.Background(), protocol.MethodThemeFontsSet, map[string]any{
		"reset_theme": true,
	}, &fontCat); err != nil || fontCat.HasOverride || fontCat.Active.UI != "JetBrainsMono Nerd Font" {
		t.Fatalf("v1/theme.fonts_set reset = (%+v, %v)", fontCat, err)
	}
	var delRes map[string]any
	if err := client.Call(context.Background(), protocol.MethodThemeFontsDelete, map[string]string{
		"name": "TestFont.ttf",
	}, &delRes); err != nil || delRes["deleted"] != "TestFont.ttf" {
		t.Fatalf("v1/theme.fonts_delete = (%+v, %v)", delRes, err)
	}

	// 6. theme.export -> theme.import -> switch -> mutate overrides -> delete while active
	// Seed sibling "yomi" overrides so we verify delete does not disturb them.
	if err := client.Call(context.Background(), protocol.MethodThemeFontsSet, map[string]any{
		"theme_id": "yomi",
		"ui":       "Inter",
	}, &fontCat); err != nil {
		t.Fatalf("seed yomi fonts: %v", err)
	}
	var ovAny map[string]any
	if err := client.Call(context.Background(), protocol.MethodOverlaySet, map[string]any{
		"clock":          map[string]any{"enabled": true, "style": "outline", "position": "top-left", "size": "M"},
		"activate_linux": map[string]any{"enabled": false, "lang": "ru"},
	}, &ovAny); err != nil {
		t.Fatalf("seed yomi overlay: %v", err)
	}

	bundleOut := filepath.Join(tmp, "yomi-rpc.kaiki-theme.tar.gz")
	var expRep theme.ExportReport
	if err := client.Call(context.Background(), protocol.MethodThemeExport, map[string]any{
		"id":     "yomi",
		"output": bundleOut,
	}, &expRep); err != nil || expRep.ThemeID != "yomi" || expRep.Bytes == 0 {
		t.Fatalf("v1/theme.export = (%+v, %v)", expRep, err)
	}
	var impBundleRep theme.ImportReport
	if err := client.Call(context.Background(), protocol.MethodThemeImport, map[string]any{
		"path": bundleOut,
		"as":   "rpc-clone",
	}, &impBundleRep); err != nil || impBundleRep.ThemeID != "rpc-clone" {
		t.Fatalf("v1/theme.import = (%+v, %v)", impBundleRep, err)
	}
	if err := client.Call(context.Background(), protocol.MethodThemeSwitch, map[string]any{
		"target":    "rpc-clone",
		"no_notify": true,
	}, &switchRep); err != nil {
		t.Fatalf("switch to rpc-clone: %v", err)
	}
	if err := client.Call(context.Background(), protocol.MethodThemeFontsSet, map[string]any{
		"ui": "DejaVu Sans",
	}, &fontCat); err != nil {
		t.Fatalf("fonts_set on rpc-clone: %v", err)
	}
	cloneAnim := anim.DefaultConfig()
	cloneAnim.WindowStyle = anim.StyleBurn
	if err := client.Call(context.Background(), protocol.MethodAnimSet, cloneAnim, &animRes); err != nil {
		t.Fatalf("anim.set on rpc-clone: %v", err)
	}
	if err := client.Call(context.Background(), protocol.MethodOverlaySet, map[string]any{
		"clock":          map[string]any{"enabled": true, "style": "cyber", "position": "center", "size": "L"},
		"activate_linux": map[string]any{"enabled": false, "lang": "ru"},
	}, &ovAny); err != nil {
		t.Fatalf("overlay_set on rpc-clone: %v", err)
	}

	var summaries []theme.Summary
	if err := client.Call(context.Background(), protocol.MethodThemeList, struct{}{}, &summaries); err != nil {
		t.Fatalf("v1/theme.list: %v", err)
	}
	foundClone := false
	for _, s := range summaries {
		if s.ID == "kage" && !s.Builtin {
			t.Errorf("built-in kage marked Builtin=false")
		}
		if s.ID == "rpc-clone" {
			foundClone = true
			if s.Builtin {
				t.Errorf("user rpc-clone marked Builtin=true")
			}
		}
	}
	if !foundClone {
		t.Errorf("v1/theme.list did not include imported rpc-clone: %+v", summaries)
	}
	var delThemeRep theme.DeleteReport
	if err := client.Call(context.Background(), protocol.MethodThemeDelete, map[string]any{
		"id":        "rpc-clone",
		"no_backup": true,
	}, &delThemeRep); err != nil || !delThemeRep.RemovedThemeFile || !delThemeRep.CleanedState {
		t.Fatalf("v1/theme.delete = (%+v, %v)", delThemeRep, err)
	}
	// Deleting the active theme must switch away automatically and scrub all per-theme stores.
	var curAfter theme.ResolvedTheme
	if err := client.Call(context.Background(), protocol.MethodThemeCurrent, struct{}{}, &curAfter); err != nil || curAfter.ID == "rpc-clone" {
		t.Fatalf("theme.current after deleting active rpc-clone = (%+v, %v)", curAfter, err)
	}
	for _, cfgRel := range []string{"kaiki/anim.json", "kaiki/fonts.json"} {
		b, readErr := os.ReadFile(filepath.Clean(filepath.Join(tmp, "config", cfgRel)))
		if readErr == nil && strings.Contains(string(b), "rpc-clone") {
			t.Errorf("%s still contains rpc-clone after delete:\n%s", cfgRel, string(b))
		}
	}
	if ovRaw, readErr := os.ReadFile(filepath.Clean(filepath.Join(tmp, "cache", "kaiki", "overlay.json"))); readErr == nil &&
		(strings.Contains(string(ovRaw), "rpc-clone") || !strings.Contains(string(ovRaw), "yomi")) {
		t.Errorf("overlay.json cleanup broken:\n%s", string(ovRaw))
	}
	if fontsRaw, readErr := os.ReadFile(filepath.Clean(filepath.Join(tmp, "config", "kaiki", "fonts.json"))); readErr != nil || !strings.Contains(string(fontsRaw), "yomi") {
		t.Errorf("yomi lost from fonts.json: (%v, %s)", readErr, string(fontsRaw))
	}
	if animRaw, readErr := os.ReadFile(filepath.Clean(filepath.Join(tmp, "config", "kaiki", "anim.json"))); readErr != nil ||
		strings.Contains(string(animRaw), "rpc-clone") || !strings.Contains(string(animRaw), "kage") {
		t.Errorf("anim.json sibling preservation broken: (%v, %s)", readErr, string(animRaw))
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("RunDaemon exit = %d (stderr=%q)", code, stderr.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("daemon shutdown timed out")
	}
}

func dialTestDaemon(t *testing.T, sock string) *ipc.Client {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		c, err := ipc.Dial(ctx, sock)
		cancel()
		if err == nil {
			var ping protocol.PingResult
			if callErr := c.Call(context.Background(), protocol.MethodPing, json.RawMessage(`{}`), &ping); callErr == nil {
				return c
			}
			_ = c.Close()
		}
	}
	t.Fatalf("timed out dialing test daemon at %s", sock)
	return nil
}
