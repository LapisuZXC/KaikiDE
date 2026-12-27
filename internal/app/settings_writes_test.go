package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type animSetReply struct {
	Config anim.Config      `json:"config"`
	Apply  anim.ApplyReport `json:"apply"`
}

// settingsDaemon starts an isolated kaikid and returns a client and the
// directory that holds its settings files.
func settingsDaemon(t *testing.T) (*ipc.Client, string) {
	t.Helper()
	sockPath := setupTestDaemonSocket(t)
	cancelD, doneD := startTestDaemon(t, sockPath)
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		cancelD()
		t.Fatalf("dial daemon: %v", err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		cancelD()
		<-doneD
	})
	return client, filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "config", "kaiki")
}

func mustCall(t *testing.T, client *ipc.Client, method string, params, dst any) {
	t.Helper()
	if err := client.Call(context.Background(), method, params, dst); err != nil {
		t.Fatalf("%s %v: %v", method, params, err)
	}
}

// The hub sends one changed field per click. Two clicks in a row must both
// land, whatever the second client believed the rest of the config to be.
func TestDaemonAnimSetTakesPartialPatches(t *testing.T) {
	client, _ := settingsDaemon(t)

	var res animSetReply
	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"engine": "native"}, &res)
	if !res.Apply.Written {
		t.Errorf("anim.set did not apply: %+v", res.Apply)
	}
	// "themes" from a client is a stale copy of the daemon's own map; it is not a setting to send.
	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"blur_enabled": false, "themes": map[string]any{}}, &res)

	var st anim.StatusReport
	mustCall(t, client, protocol.MethodAnimStatus, nil, &st)
	for name, cfg := range map[string]anim.Config{"anim.set result": res.Config, "anim.status": st.Config} {
		if cfg.Engine != anim.EngineNative || cfg.BlurEnabled || !cfg.DragEnabled || !cfg.NativeWobble || cfg.BorderShimmer || cfg.Intensity != anim.IntensityFull {
			t.Errorf("%s = %+v, want native engine, blur off and the rest untouched", name, cfg)
		}
		if len(cfg.Themes) != 1 {
			t.Errorf("%s themes = %+v, want the active theme's preset kept", name, cfg.Themes)
		}
	}

	err := client.Call(context.Background(), protocol.MethodAnimSet, map[string]any{"speed": "warp"}, &res)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeValidationFailed {
		t.Errorf("anim.set bogus speed err = %v, want validation_failed", err)
	}
}

func TestDaemonAnimSetNoApplySavesAndAnnounces(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicAnim)

	var res animSetReply
	mustCall(t, client, protocol.MethodAnimSet, map[string]any{"speed": "fast", "no_apply": true}, &res)
	if res.Config.Speed != anim.SpeedFast || res.Apply.Written {
		t.Errorf("anim.set no_apply = %+v, want speed fast saved and nothing applied", res)
	}
	assertNextEvent(t, sub, protocol.TopicAnim, "updated")
	if raw := readSettings(t, cfgDir, "anim.json"); !strings.Contains(raw, `"speed": "fast"`) {
		t.Errorf("anim.json after no_apply:\n%s", raw)
	}
	lua := filepath.Join(filepath.Dir(filepath.Dir(cfgDir)), "cache", "kaiki", "animations.lua")
	if _, statErr := os.Stat(lua); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("animations.lua written despite no_apply (stat err = %v)", statErr)
	}
}

// `kaiki anim set` must go through kaikid when it runs: the daemon holds the
// lock for anim.json, and the hub learns of the change only from its event.
func TestRunCLIAnimSetGoesThroughDaemon(t *testing.T) {
	_, cfgDir := settingsDaemon(t)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicAnim)

	var stdout, stderr bytes.Buffer
	args := []string{"anim", "--json", "set", "--speed=fast", "--blur=false", "--no-apply"}
	if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("anim set code=%d err=%q", code, stderr.String())
	}
	var saved anim.Config
	if err := json.Unmarshal(stdout.Bytes(), &saved); err != nil || saved.Speed != anim.SpeedFast || saved.BlurEnabled || !saved.DragEnabled {
		t.Errorf("anim set --no-apply printed (%+v, %v), want speed fast, blur off, drag on", saved, err)
	}
	assertNextEvent(t, sub, protocol.TopicAnim, "updated")

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"anim", "--json", "set", "--style=paper"}, &stdout, &stderr); code != 0 {
		t.Fatalf("anim set --style code=%d err=%q", code, stderr.String())
	}
	var rep anim.ApplyReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || !rep.Written || rep.Config.WindowStyle != anim.StylePaper || rep.Config.Speed != anim.SpeedFast {
		t.Errorf("anim set printed (%+v, %v), want an apply report with paper and the earlier speed", rep, err)
	}
	assertNextEvent(t, sub, protocol.TopicAnim, "updated")
	if raw := readSettings(t, cfgDir, "anim.json"); !strings.Contains(raw, `"window_style": "paper"`) || !strings.Contains(raw, `"speed": "fast"`) {
		t.Errorf("anim.json after two CLI sets:\n%s", raw)
	}
}

// Without kaikid the CLI still merges its flags into the file on disk.
func TestRunCLIAnimSetFallbackMergesFlags(t *testing.T) {
	tmp := setupIsolatedEnv(t)

	for _, flag := range []string{"--engine=native", "--drag=false"} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), []string{"anim", "set", flag, "--no-apply"}, &stdout, &stderr); code != 0 {
			t.Fatalf("anim set %s code=%d err=%q", flag, code, stderr.String())
		}
	}
	raw := readSettings(t, filepath.Join(tmp, "config", "kaiki"), "anim.json")
	var cfg anim.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil || cfg.Engine != anim.EngineNative || cfg.DragEnabled || !cfg.BlurEnabled {
		t.Errorf("anim.json = (%+v, %v), want native engine, drag off, blur on", cfg, err)
	}
}

func TestDaemonOverlaySetTakesPartialPatches(t *testing.T) {
	client, cfgDir := settingsDaemon(t)

	var cfg overlay.Config
	// A shell from before 0.5 may still be running during an update and send
	// the removed watermark's block: it is ignored, and nothing is written.
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"activate_linux": map[string]any{"enabled": true, "lang": "ru"}}, &cfg)
	if !cfg.Clock.Enabled || len(cfg.Themes) != 0 {
		t.Fatalf("overlay.set with the removed watermark block = %+v, want the config as it was", cfg)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "overlay.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the removed watermark block wrote overlay.json (stat err = %v)", err)
	}
	// On/off is global: switching it must not pin the theme's clock.
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"clock": map[string]any{"enabled": false}}, &cfg)
	if cfg.Clock.Enabled || len(cfg.Themes) != 0 {
		t.Fatalf("overlay.set clock off = %+v, want it off, no per-theme clock", cfg)
	}
	before := cfg.Clock

	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"clock": map[string]any{"style": "cyber"}}, &cfg)
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"clock": map[string]any{"size": "L"}, "themes": map[string]any{}}, &cfg)
	if cfg.Clock.Style != overlay.StyleCyber || cfg.Clock.Size != overlay.SizeL || cfg.Clock.Position != before.Position || cfg.Clock.Enabled {
		t.Errorf("overlay after two clock patches = %+v, want cyber/L with the rest untouched", cfg)
	}
	if len(cfg.Themes) != 1 {
		t.Errorf("themes = %+v, want one override for the active theme", cfg.Themes)
	}
	if raw := readSettings(t, cfgDir, "overlay.json"); strings.Count(raw, `"enabled"`) != 1 || strings.Contains(raw, "activate_linux") {
		t.Errorf("overlay.json records enabled per theme:\n%s", raw)
	}

	err := client.Call(context.Background(), protocol.MethodOverlaySet, map[string]any{"clock": map[string]any{"style": "bogus"}}, &cfg)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("overlay.set bogus style err = %v, want invalid_params", err)
	}
}

// The golden patch requests of internal/protocol, sent as they are: each
// changes the one field it names and nothing else.
func TestDaemonAppliesGoldenPatchRequests(t *testing.T) {
	client, _ := settingsDaemon(t)

	var animRes animSetReply
	mustCall(t, client, protocol.MethodAnimSet, goldenParams(t, "request_anim_set_patch.golden.json", protocol.MethodAnimSet), &animRes)
	want := anim.DefaultConfig()
	if got := animRes.Config; got.BlurEnabled || got.Engine != want.Engine || got.Intensity != want.Intensity || got.Speed != want.Speed ||
		!got.DragEnabled || !got.NativeWobble || got.BorderShimmer || animRes.Apply.Written {
		t.Errorf("golden anim.set patch = %+v, want blur off, nothing applied, the rest untouched", animRes)
	}

	var before, after overlay.Config
	mustCall(t, client, protocol.MethodOverlayStatus, nil, &before)
	mustCall(t, client, protocol.MethodOverlaySet, goldenParams(t, "request_overlay_set_patch.golden.json", protocol.MethodOverlaySet), &after)
	wantClock := before.Clock
	wantClock.Size = overlay.SizeL
	if after.Clock != wantClock {
		t.Errorf("golden overlay.set patch = %+v, want %+v with size L", after, before)
	}
}

func goldenParams(t *testing.T, name, wantMethod string) json.RawMessage {
	t.Helper()
	line, err := os.ReadFile(filepath.Clean(filepath.Join("..", "protocol", "testdata", name)))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	req, rpcErr := protocol.DecodeRequest(line)
	if rpcErr != nil || req.Method != wantMethod {
		t.Fatalf("golden %s = (%+v, %v), want a %s request", name, req, rpcErr, wantMethod)
	}
	return req.Params
}

func TestDaemonToggledOffClockSurvivesThemeSwitch(t *testing.T) {
	client, _ := settingsDaemon(t)
	addBaseThemes(t)

	var cfg overlay.Config
	mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": "kage", "no_notify": true}, nil)
	mustCall(t, client, protocol.MethodOverlaySet, map[string]any{"clock": map[string]any{"style": "cyber"}}, &cfg)
	mustCall(t, client, protocol.MethodOverlayToggle, map[string]any{"target": "clock"}, &cfg)
	if cfg.Clock.Enabled {
		t.Fatalf("toggle clock = %+v, want disabled", cfg.Clock)
	}
	for _, id := range []string{"yomi", "kage"} {
		mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": id, "no_notify": true}, nil)
		mustCall(t, client, protocol.MethodOverlayStatus, nil, &cfg)
		if cfg.Clock.Enabled {
			t.Errorf("after switching to %s the clock is back on: %+v", id, cfg.Clock)
		}
	}
	if cfg.Clock.Style != overlay.StyleCyber {
		t.Errorf("kage lost its saved clock style: %+v", cfg.Clock)
	}
}

// The CLI sends only its flags, with or without kaikid.
func TestRunCLIOverlaySendsOnlyItsFlags(t *testing.T) {
	for _, withDaemon := range []bool{true, false} {
		name := "fallback"
		if withDaemon {
			name = "daemon"
		}
		t.Run(name, func(t *testing.T) {
			var cfgDir string
			if withDaemon {
				_, cfgDir = settingsDaemon(t)
			} else {
				cfgDir = filepath.Join(setupIsolatedEnv(t), "config", "kaiki")
			}
			mustRunOverlayJSON(t, "clock", "--enabled=false")
			if raw := readSettings(t, cfgDir, "overlay.json"); strings.Contains(raw, `"themes"`) {
				t.Errorf("overlay clock --enabled created a per-theme clock:\n%s", raw)
			}
			mustRunOverlayJSON(t, "clock", "--style=cyber")
			cfg := mustRunOverlayJSON(t, "clock", "--size=L")
			if cfg.Clock.Style != overlay.StyleCyber || cfg.Clock.Size != overlay.SizeL || cfg.Clock.Enabled {
				t.Errorf("after three overlay commands = %+v, want cyber/L with the clock off", cfg)
			}
		})
	}
}

// A settings file with a typo is reported and left as the user wrote it.
func TestDaemonLeavesBrokenSettingsFilesUntouched(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	const broken = `{"themes": {"kage": {"ui": "Inter"},}}`
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}

	for file, call := range map[string]struct {
		method string
		params map[string]any
	}{
		"fonts.json":   {protocol.MethodThemeFontsSet, map[string]any{"ui": "Inter"}},
		"ui.json":      {protocol.MethodThemeUISet, map[string]any{"radius": 8}},
		"desktop.json": {protocol.MethodDesktopSet, map[string]any{"osd": map[string]any{"volume_step": 2}}},
		"anim.json":    {protocol.MethodAnimSet, map[string]any{"speed": "fast"}},
		"overlay.json": {protocol.MethodOverlaySet, map[string]any{"clock": map[string]any{"size": "L"}}},
	} {
		path := filepath.Join(cfgDir, file)
		if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		err := client.Call(context.Background(), call.method, call.params, nil)
		var rpcErr *protocol.RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeValidationFailed || !strings.Contains(rpcErr.Message, file) {
			t.Errorf("%s over a broken %s: err = %v, want validation_failed naming the file", call.method, file, err)
		}
		if got := readSettings(t, cfgDir, file); got != broken {
			t.Errorf("broken %s was rewritten:\n%s", file, got)
		}
	}
}

// subscribeOnOwnConn listens on a second connection: a client that is waiting
// for a reply does not keep the events that arrive before it.
func subscribeOnOwnConn(t *testing.T, cfgDir string, topic protocol.Topic) *ipc.Subscription {
	t.Helper()
	sockPath := filepath.Join(filepath.Dir(filepath.Dir(cfgDir)), "run", "kaiki.sock")
	listener, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatalf("dial subscriber: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	sub, err := listener.Subscribe(context.Background(), []protocol.Topic{topic})
	if err != nil {
		t.Fatalf("subscribe %s: %v", topic, err)
	}
	return sub
}

// When the apply step fails, anim.json already holds the change. The hub must
// still hear of it, or it keeps showing the old value over a new file.
func TestDaemonAnimSetAnnouncesSavedConfigWhenApplyFails(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicAnim)
	// A directory where animations.lua goes makes the write, and so the apply, fail.
	lua := filepath.Join(filepath.Dir(filepath.Dir(cfgDir)), "cache", "kaiki", "animations.lua")
	if err := os.MkdirAll(filepath.Join(lua, "blocker"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := client.Call(context.Background(), protocol.MethodAnimSet, map[string]any{"speed": "fast"}, nil); err == nil {
		t.Fatal("anim.set succeeded although animations.lua cannot be written")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ev, err := sub.Next(ctx)
	var data animSetReply
	if err != nil || ev.Type != "updated" || json.Unmarshal(ev.Data, &data) != nil || data.Config.Speed != anim.SpeedFast {
		t.Errorf("event after a failed apply = (%+v, %v), want anim/updated carrying speed fast", ev, err)
	}
}

// A settings file that cannot be read must not make a theme switch fail, but
// the skipped clock and animation sync has to be visible somewhere.
func TestThemeSwitchReportsSettingsItCouldNotSync(t *testing.T) {
	const broken = `{"clock": {"style": "cyber",},}`
	breakFiles := func(t *testing.T, cfgDir string) {
		t.Helper()
		if err := os.MkdirAll(cfgDir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"overlay.json", "anim.json"} {
			if err := os.WriteFile(filepath.Join(cfgDir, name), []byte(broken), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	assertReported := func(t *testing.T, where, log string) {
		t.Helper()
		for _, name := range []string{"overlay.json", "anim.json"} {
			if !strings.Contains(log, name) {
				t.Errorf("%s does not mention the broken %s:\n%s", where, name, log)
			}
		}
	}

	t.Run("daemon", func(t *testing.T) {
		sockPath := setupTestDaemonSocket(t)
		cfgDir := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "config", "kaiki")
		breakFiles(t, cfgDir)
		addBaseThemes(t)
		ctx, cancel := context.WithCancel(context.Background())
		var stdout, daemonLog bytes.Buffer
		done := make(chan int, 1)
		go func() { done <- app.RunDaemon(ctx, nil, &stdout, &daemonLog, app.Hardware{}) }()
		client := dialTestDaemon(t, sockPath)
		err := client.Call(context.Background(), protocol.MethodThemeSwitch, map[string]any{"target": "yomi", "no_notify": true}, nil)
		_ = client.Close()
		cancel()
		<-done
		if err != nil {
			t.Fatalf("theme.switch with broken settings files: %v", err)
		}
		assertReported(t, "kaikid's stderr", daemonLog.String())
	})

	t.Run("fallback", func(t *testing.T) {
		breakFiles(t, filepath.Join(setupIsolatedEnv(t), "config", "kaiki"))
		addBaseThemes(t)
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), []string{"theme", "switch", "yomi", "--no-notify"}, &stdout, &stderr); code != 0 {
			t.Fatalf("theme switch code=%d err=%q", code, stderr.String())
		}
		assertReported(t, "kaiki's stderr", stderr.String())
	})
}

func readSettings(t *testing.T, cfgDir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(cfgDir, name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(raw)
}

func assertNextEvent(t *testing.T, sub *ipc.Subscription, topic protocol.Topic, wantType string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ev, err := sub.Next(ctx)
	if err != nil || ev.Topic != topic || ev.Type != wantType {
		t.Fatalf("event = (%+v, %v), want %s/%s", ev, err, topic, wantType)
	}
}
