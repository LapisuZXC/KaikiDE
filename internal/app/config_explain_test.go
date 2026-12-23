package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type explainRow struct {
	Field string `json:"field"`
	Value any    `json:"value"`
	origin.Source
}

func explainJSON(t *testing.T, args ...string) map[string]explainRow {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, append([]string{"config", "explain", "--json"}, args...)...); code != 0 {
		t.Fatalf("config explain %v: code=%d err=%q", args, code, stderr.String())
	}
	var rows []explainRow
	if err := json.Unmarshal(stdout.Bytes(), &rows); err != nil {
		t.Fatalf("config explain --json: %v\n%s", err, stdout.String())
	}
	byField := map[string]explainRow{}
	for _, r := range rows {
		byField[r.Field] = r
	}
	return byField
}

// Without kaikid: a value names its layer and file before and after an override.
func TestConfigExplainFollowsAnOverride(t *testing.T) {
	tmp := setupIsolatedEnv(t)
	mustRunCLIOK(t, "theme", "switch", "kage", "--no-notify")
	animFile := filepath.Join(tmp, "config", "kaiki", "anim.json")

	before := explainJSON(t, "anim.window_style")
	if got := before["anim.window_style"]; len(before) != 1 || got.Value != "smoke" || got.Layer != origin.Theme || got.Theme != "kage" || got.File != "" {
		t.Fatalf("before the override: %+v", before)
	}

	mustRunCLIOK(t, "anim", "set", "--style=burn", "--no-apply")
	after := explainJSON(t, "anim")
	if got := after["anim.window_style"]; got.Value != "burn" || got.Layer != origin.UserTheme || got.Theme != "kage" || got.File != animFile {
		t.Errorf("after the override: %+v", got)
	}
	// The override is saved as a whole look, but only the changed field is
	// the user's.
	if got := after["anim.speed"]; got.Value != "smooth" || got.Layer != origin.Theme {
		t.Errorf("anim.speed after overriding the style: %+v, want the theme's", got)
	}
	if got := after["anim.engine"]; got.Layer != origin.Default {
		t.Errorf("anim.engine after overriding the style: %+v, want the default", got)
	}
	if len(after) != 8 {
		t.Errorf("anim explains %d fields, want 8: %+v", len(after), after)
	}
}

func TestConfigExplainListsEveryDomain(t *testing.T) {
	tmp := setupIsolatedEnv(t)
	mustRunCLIOK(t, "theme", "switch", "kage", "--no-notify")
	mustRunCLIOK(t, "sound", "volume", "35")
	mustRunCLIOK(t, "notify", "settings", "--popup-max=2")
	mustRunCLIOK(t, "desktop", "set", "--osd-volume-step=2")

	rows := explainJSON(t)
	want := map[string]struct {
		value any
		layer origin.Layer
	}{
		"anim.engine":                         {"auto", origin.Default},
		"overlay.clock.style":                 {"editorial", origin.Theme},
		"overlay.clock.enabled":               {true, origin.Default},
		"fonts.ui":                            {"JetBrainsMono Nerd Font", origin.Theme},
		"fonts.size":                          {float64(10), origin.Theme},
		"ui.radius":                           {float64(14), origin.Theme},
		"ui.cursor":                           {"Bibata-Modern-Classic", origin.Theme},
		"desktop.idle.lock":                   {float64(300), origin.Default},
		"desktop.osd.volume_step":             {float64(2), origin.User},
		"sound.volume":                        {float64(35), origin.User},
		"sound.theme":                         {"kaiki-shrine", origin.Default},
		"sound.events.device-added.enabled":   {true, origin.Default},
		"sound.events.desktop-logout.enabled": {false, origin.Default},
		"notify.layout":                       {"talismans", origin.Default},
		"notify.popup.max":                    {float64(2), origin.User},
		"notify.popup.low_ms":                 {float64(4000), origin.Default},
	}
	for field, w := range want {
		if got := rows[field]; got.Value != w.value || got.Layer != w.layer {
			t.Errorf("%s = %+v, want value %v from %s", field, got, w.value, w.layer)
		}
	}
	if got := rows["sound.volume"].File; got != filepath.Join(tmp, "config", "kaiki", "sounds.json") {
		t.Errorf("sound.volume file = %q", got)
	}
}

func TestConfigExplainTextShortensHomeAndNamesBuiltinThemes(t *testing.T) {
	setupIsolatedEnv(t)
	t.Setenv("XDG_CONFIG_HOME", "") // under $HOME, so the path can be shortened
	mustRunCLIOK(t, "theme", "switch", "kage", "--no-notify")
	mustRunCLIOK(t, "anim", "set", "--speed=fast", "--no-apply")

	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "config", "explain", "anim.speed"); code != 0 {
		t.Fatalf("code=%d err=%q", code, stderr.String())
	}
	if got := strings.Join(strings.Fields(stdout.String()), " "); got != "anim.speed fast user-theme ~/.config/kaiki/anim.json (themes.kage)" {
		t.Errorf("explain anim.speed = %q", got)
	}
	if code := runCLI(t, &stdout, &stderr, "config", "explain", "overlay.clock.style"); code != 0 {
		t.Fatalf("code=%d err=%q", code, stderr.String())
	}
	if got := strings.Join(strings.Fields(stdout.String()), " "); got != "overlay.clock.style editorial theme built-in theme kage" {
		t.Errorf("explain overlay.clock.style = %q", got)
	}
	if code := runCLI(t, &stdout, &stderr, "config", "explain", "overlay.clock.enabled"); code != 0 {
		t.Fatalf("code=%d err=%q", code, stderr.String())
	}
	if got := strings.Join(strings.Fields(stdout.String()), " "); got != "overlay.clock.enabled true default -" {
		t.Errorf("explain overlay.clock.enabled = %q", got)
	}
}

func TestConfigExplainRefusesWhatItDoesNotKnow(t *testing.T) {
	setupIsolatedEnv(t)
	var stdout, stderr bytes.Buffer
	if code := runCLI(t, &stdout, &stderr, "config", "explain", "nope.field"); code != 2 || !strings.Contains(stderr.String(), "anim, overlay, fonts, ui, desktop, sound") {
		t.Errorf("unknown domain: code=%d err=%q", code, stderr.String())
	}
	if code := runCLI(t, &stdout, &stderr, "config", "explain", "anim.nope"); code != 1 || !strings.Contains(stderr.String(), "anim.window_style") {
		t.Errorf("unknown field: code=%d err=%q", code, stderr.String())
	}
	if code := runCLI(t, &stdout, &stderr, "config", "explain", "a", "b"); code != 2 {
		t.Errorf("two arguments: code=%d", code)
	}
	if code := runCLI(t, &stdout, &stderr, "config", "bogus"); code != 2 {
		t.Errorf("unknown subcommand: code=%d", code)
	}
	if code := runCLI(t, &stdout, &stderr, "config", "--help"); code != 0 || !strings.Contains(stdout.String(), "explain") {
		t.Errorf("help: code=%d out=%q", code, stdout.String())
	}
}

// A broken file must not hide the other domains: its error is reported and
// the rest is still explained.
func TestConfigExplainReportsABrokenFileAndGoesOn(t *testing.T) {
	tmp := setupIsolatedEnv(t)
	path := filepath.Join(tmp, "config", "kaiki", "anim.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"engine":`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI(t, &stdout, &stderr, "config", "explain")
	if code != 1 || !strings.Contains(stderr.String(), "anim.json") || !strings.Contains(stdout.String(), "sound.volume") {
		t.Errorf("code=%d err=%q out has sound: %v", code, stderr.String(), strings.Contains(stdout.String(), "sound.volume"))
	}
}

// The status RPCs carry the same sources, so the hub and the CLI agree.
func TestDaemonStatusRPCsCarrySources(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	mustRunCLIOK(t, "theme", "switch", "kage", "--no-notify")
	cancel, done := startTestDaemon(t, sockPath)
	defer func() { cancel(); <-done }()
	client := dialTestDaemon(t, sockPath)
	defer func() { _ = client.Close() }()

	type withSources struct {
		Sources origin.Sources `json:"sources"`
	}
	for method, field := range map[string]string{
		protocol.MethodAnimStatus:     "window_style",
		protocol.MethodOverlayStatus:  "clock.style",
		protocol.MethodThemeFontsList: "ui",
		protocol.MethodThemeUIStatus:  "radius",
	} {
		var res withSources
		if err := client.Call(context.Background(), method, nil, &res); err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		if got := res.Sources[field]; got != (origin.Source{Layer: origin.Theme, Theme: "kage"}) {
			t.Errorf("%s sources[%q] = %+v, want the kage theme", method, field, got)
		}
	}
	var snd withSources
	if err := client.Call(context.Background(), protocol.MethodSoundStatus, nil, &snd); err != nil || snd.Sources["volume"] != (origin.Source{Layer: origin.Default}) {
		t.Errorf("sound sources[volume] = (%+v, %v), want default", snd.Sources["volume"], err)
	}

	// The acceptance walk of the spec, through kaikid as the hub does it: a
	// value names its layer before an override, after it, and after Theme
	// Default.
	if got := explainJSON(t, "overlay.clock.style")["overlay.clock.style"]; got.Value != "editorial" || got.Layer != origin.Theme {
		t.Errorf("explain before the override = %+v", got)
	}
	set := func(params map[string]any) {
		t.Helper()
		if err := client.Call(context.Background(), protocol.MethodOverlaySet, params, nil); err != nil {
			t.Fatalf("overlay.set %v: %v", params, err)
		}
	}
	set(map[string]any{"clock": map[string]any{"style": "cyber"}})
	if got := explainJSON(t, "overlay.clock.style")["overlay.clock.style"]; got.Value != "cyber" || got.Layer != origin.UserTheme || got.Theme != "kage" || !strings.HasSuffix(got.File, "/kaiki/overlay.json") {
		t.Errorf("explain after the override = %+v", got)
	}
	set(map[string]any{"reset_theme": true})
	if got := explainJSON(t, "overlay.clock.style")["overlay.clock.style"]; got.Value != "editorial" || got.Layer != origin.Theme {
		t.Errorf("explain after Theme Default = %+v", got)
	}
}
