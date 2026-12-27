package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// switchTheme gives the settings files the theme's own values to return to.
func switchTheme(t *testing.T, client *ipc.Client, id string) {
	t.Helper()
	mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": id, "no_notify": true}, nil)
}

func wantRefused(t *testing.T, client *ipc.Client, method string, params any, code int) {
	t.Helper()
	err := client.Call(context.Background(), method, params, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != code {
		t.Errorf("%s %v err = %v, want code %d", method, params, err, code)
	}
}

// R in the hub resets the field it is on. The rest of the user's preset is
// what one keypress used to delete.
func TestDaemonAnimSetResetsSingleFields(t *testing.T) {
	client, _ := settingsDaemon(t)
	switchTheme(t, client, "kage")
	var own anim.StatusReport
	mustCall(t, client, protocol.MethodAnimStatus, nil, &own)

	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"speed": "fast", "window_style": "paper", "blur_enabled": !own.Config.BlurEnabled}, nil)
	var res struct {
		Config  anim.Config `json:"config"`
		ThemeID string      `json:"theme_id"`
	}
	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"reset": []string{"speed"}}, &res)
	if res.ThemeID != "kage" {
		t.Errorf("reply theme_id = %q, want kage", res.ThemeID)
	}
	if res.Config.Speed != own.Config.Speed || res.Config.WindowStyle != anim.StylePaper || res.Config.BlurEnabled == own.Config.BlurEnabled {
		t.Errorf("after reset of speed: %+v, want speed %q and the other two kept", res.Config, own.Config.Speed)
	}

	res.Config.Themes = nil // decoding into a used map would keep its entries
	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"reset": []string{"window_style", "blur_enabled"}}, &res)
	if _, ok := res.Config.Themes["kage"]; ok {
		t.Errorf("themes = %+v, want no entry once nothing differs from the theme", res.Config.Themes)
	}
	wantRefused(t, client, protocol.MethodAnimSet, map[string]any{"reset": []string{"warp"}}, protocol.CodeValidationFailed)
}

// The hub names the theme it shows: a switch that lands first must not make
// the click an override of the new theme.
func TestDaemonSettingsWritesNameTheirTheme(t *testing.T) {
	client, _ := settingsDaemon(t)
	addBaseThemes(t)
	switchTheme(t, client, "kage")
	switchTheme(t, client, "yomi")
	var before anim.StatusReport
	mustCall(t, client, protocol.MethodAnimStatus, nil, &before)

	var res struct {
		Config  anim.Config `json:"config"`
		ThemeID string      `json:"theme_id"`
	}
	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"theme_id": "kage", "speed": "fast"}, &res)
	if res.ThemeID != "kage" || res.Config.Themes["kage"].Speed != anim.SpeedFast || res.Config.Themes["kage"].WindowStyle != anim.StyleSmoke {
		t.Errorf("anim.set for kage = %+v, want kage's own look with speed fast", res)
	}
	if _, ok := res.Config.Themes["yomi"]; ok || res.Config.Speed != before.Config.Speed || res.Config.WindowStyle != before.Config.WindowStyle {
		t.Errorf("anim.set for kage changed yomi: %+v", res.Config)
	}

	var clock struct {
		overlay.Config
		ThemeID string `json:"theme_id"`
	}
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"theme_id": "kage", "clock": map[string]any{"size": "S"}}, &clock)
	if clock.ThemeID != "kage" || clock.Themes["kage"].Size != "S" || clock.Clock.Size == "S" {
		t.Errorf("overlay.set for kage = %+v, want only kage's entry changed", clock)
	}
	if _, ok := clock.Themes["yomi"]; ok {
		t.Errorf("overlay.set for kage pinned yomi: %+v", clock.Themes)
	}

	res.Config.Themes, clock.Themes = nil, nil // decoding into a used map would keep its entries
	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"theme_id": "kage", "reset_theme": true}, &res)
	if _, ok := res.Config.Themes["kage"]; ok || res.Config.WindowStyle != before.Config.WindowStyle {
		t.Errorf("reset_theme for kage = %+v, want its entry gone and yomi as it was", res.Config)
	}
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"theme_id": "kage", "reset_theme": true}, &clock)
	if _, ok := clock.Themes["kage"]; ok {
		t.Errorf("reset_theme for kage kept the clock entry: %+v", clock.Themes)
	}
	if err := client.Call(context.Background(), protocol.MethodAnimSet, map[string]any{"theme_id": "nope", "speed": "fast"}, nil); err == nil {
		t.Error("anim.set for an unknown theme succeeded")
	}
}

func TestDaemonOverlaySetResetsSingleFields(t *testing.T) {
	client, _ := settingsDaemon(t)
	switchTheme(t, client, "kage")
	var own overlay.Config
	mustCall(t, client, protocol.MethodOverlayStatus, nil, &own)

	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"clock": map[string]any{"style": "cyber", "size": "S", "enabled": false}}, nil)
	var got overlay.Config
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"reset": []string{"clock.style"}}, &got)
	if got.Clock.Style != own.Clock.Style || got.Clock.Size != "S" || got.Clock.Enabled {
		t.Errorf("after reset of clock.style: %+v, want style %q, size S, off", got.Clock, own.Clock.Style)
	}
	got.Themes = nil // decoding into a used map would keep its entries
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"reset": []string{"clock.enabled", "clock.size"}}, &got)
	if got.Clock != own.Clock {
		t.Errorf("after all resets: %+v, want %+v", got.Clock, own.Clock)
	}
	if _, ok := got.Themes["kage"]; ok {
		t.Errorf("themes = %+v, want no entry once nothing differs from the theme", got.Themes)
	}
	wantRefused(t, client, protocol.MethodOverlaySet, map[string]any{"reset": []string{"style"}}, protocol.CodeInvalidParams)
}

func TestDaemonFontsSetResetsSingleFields(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	switchTheme(t, client, "kage")
	var own theme.FontsCatalog
	mustCall(t, client, protocol.MethodThemeFontsList, nil, &own)

	mustCall(t, client, protocol.MethodThemeFontsSet, map[string]any{"ui": "Inter", "mono": "Iosevka", "size": 13}, nil)
	var got theme.FontsCatalog
	mustCall(t, client, protocol.MethodThemeFontsSet, map[string]any{"reset": []string{"ui"}}, &got)
	if got.Active.UI != own.Active.UI || got.Active.Mono != "Iosevka" || got.Active.Size != 13 {
		t.Errorf("after reset of ui: %+v, want ui %q and the rest kept", got.Active, own.Active.UI)
	}
	mustCall(t, client, protocol.MethodThemeFontsSet, map[string]any{"reset": []string{"mono", "size"}}, &got)
	if got.HasOverride {
		t.Errorf("has_override after every field was reset: %s", readSettings(t, cfgDir, "fonts.json"))
	}
	if err := client.Call(context.Background(), protocol.MethodThemeFontsSet, map[string]any{"reset": []string{"serif"}}, nil); err == nil {
		t.Error("reset of an unknown font field succeeded")
	}
}

// A broken fonts.json leaves the theme's own fonts in force; the hub must be
// able to say why the user's are not.
func TestDaemonFontsListNamesABrokenStore(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	switchTheme(t, client, "kage")
	if err := os.WriteFile(filepath.Join(cfgDir, "fonts.json"), []byte(`{"themes": {},}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var got theme.FontsCatalog
	mustCall(t, client, protocol.MethodThemeFontsList, nil, &got)
	if !strings.Contains(got.FileError, "fonts.json") || got.Active.UI == "" {
		t.Errorf("fonts_list over a broken store: file_error %q, active %+v", got.FileError, got.Active)
	}
}

func TestDaemonNotifySettingsResetsSingleFields(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	def := notify.DefaultSettings()
	def.LayoutChoice = "" // beside the settings on the wire, not in them
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"layout": "stacks", "popup": map[string]any{"low_ms": 9000, "max": 2}}, nil)

	var got notify.SettingsStatus
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"reset": []string{"popup.low_ms"}}, &got)
	if got.Layout != "stacks" || got.Popup.Max != 2 || got.Popup.LowMS != def.Popup.LowMS {
		t.Errorf("after reset of popup.low_ms: %+v, want the layout and max kept", got.Settings)
	}
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"reset": []string{"layout", "popup.max"}}, &got)
	if got.Settings != def {
		t.Errorf("after all resets: %+v, want %+v", got.Settings, def)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(readSettings(t, cfgDir, "notifications.json")), &keys); err != nil || len(keys) != 0 {
		t.Errorf("notifications.json keys = %v (%v), want none left", keys, err)
	}
	wantRefused(t, client, protocol.MethodNotifySettings, map[string]any{"reset": []string{"rules"}}, protocol.CodeValidationFailed)

	// The older form still resets everything.
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"layout": "stacks"}, nil)
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"reset": true}, &got)
	if got.Settings != def {
		t.Errorf("reset: true = %+v, want %+v", got.Settings, def)
	}
}
