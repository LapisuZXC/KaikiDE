package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// The hub sends one changed field per key press; each lands, the shell hears
// of it on the desktop topic, and an idle change reaches hypridle.conf.
func TestDaemonDesktopSetTakesPartialPatches(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicDesktop)

	var st desktop.Status
	mustCall(t, client, protocol.MethodDesktopSet, goldenParams(t, "request_desktop_set_patch.golden.json", protocol.MethodDesktopSet), &st)
	assertNextEvent(t, sub, protocol.TopicDesktop, "updated")
	mustCall(t, client, protocol.MethodDesktopSet, map[string]any{"idle": map[string]any{"lock": 600}}, &st)
	if st.Values.OSD.VolumeStep != 2 || st.Values.Idle.Lock != 600 || st.Values.Idle.DPMS != 330 || st.Values.OSD.TimeoutMS != 1500 ||
		!slices.Equal(st.Overridden, []string{"idle.lock", "osd.volume_step"}) {
		t.Errorf("after two patches = %+v (overridden %v)", st.Values, st.Overridden)
	}
	hypridleConf := filepath.Join(filepath.Dir(cfgDir), "hypr", "hypridle.conf")
	if raw, err := os.ReadFile(filepath.Clean(hypridleConf)); err != nil || !strings.Contains(string(raw), "timeout = 600\n") {
		t.Errorf("hypridle.conf = (%q, %v), want the lock at 600 s", raw, err)
	}

	// A hand edit shows on the next status.
	if err := os.WriteFile(filepath.Join(cfgDir, "desktop.json"), []byte(`{"osd": {"timeout_ms": 4000}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mustCall(t, client, protocol.MethodDesktopStatus, nil, &st)
	if st.Values.OSD.TimeoutMS != 4000 || st.Values.OSD.VolumeStep != 5 {
		t.Errorf("status after a hand edit = %+v", st.Values)
	}
	mustCall(t, client, protocol.MethodDesktopSet, map[string]any{"reset": []string{"osd.timeout_ms"}}, &st)
	if st.Values != st.Defaults {
		t.Errorf("after resetting the row = %+v", st.Values)
	}

	var rpcErr *protocol.RPCError
	err := client.Call(context.Background(), protocol.MethodDesktopSet, map[string]any{"osd": map[string]any{"volume_step": 900}}, nil)
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("desktop.set volume_step 900 err = %v, want invalid_params", err)
	}

	// The user's own hypridle.conf: idle changes are refused, the file stays.
	const own = "listener {\n    timeout = 42\n}\n"
	if err := os.WriteFile(hypridleConf, []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	err = client.Call(context.Background(), protocol.MethodDesktopSet, map[string]any{"idle": map[string]any{"lock": 120}}, nil)
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeValidationFailed || !strings.Contains(rpcErr.Message, "hypridle.conf") {
		t.Errorf("idle change over a user's hypridle.conf err = %v, want validation_failed naming it", err)
	}
	st = desktop.Status{} // a decode into the old one would keep its sources
	mustCall(t, client, protocol.MethodDesktopStatus, nil, &st)
	if raw, _ := os.ReadFile(filepath.Clean(hypridleConf)); string(raw) != own || st.Hypridle.ManagedBy != hypridleConf {
		t.Errorf("the user's hypridle.conf: content %q, managed_by %q", raw, st.Hypridle.ManagedBy)
	}
	// The hub's Open button asks v1/config.open for a listed id, never a path.
	if st.Hypridle.OpenID != "hypr/hypridle.conf" {
		t.Errorf("open_id = %q, want the listed id of hypridle.conf", st.Hypridle.OpenID)
	}
	if _, ok := st.Sources["idle.lock"]; ok || st.Sources["osd.volume_step"].Layer != origin.Default {
		t.Errorf("sources with the user's hypridle.conf = %+v, want no idle source", st.Sources)
	}

	// A template of the user's with fixed times is opened by its id too.
	if err := os.Remove(hypridleConf); err != nil {
		t.Fatal(err)
	}
	tmpl := filepath.Join(cfgDir, "templates", "hypridle.conf.tmpl")
	if err := os.MkdirAll(filepath.Dir(tmpl), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmpl, []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	mustCall(t, client, protocol.MethodDesktopStatus, nil, &st)
	if st.Hypridle.ManagedBy != tmpl || st.Hypridle.OpenID != "templates/hypridle.conf.tmpl" {
		t.Errorf("the user's template: managed_by %q open_id %q", st.Hypridle.ManagedBy, st.Hypridle.OpenID)
	}
}

// The CLI covers every field the hub writes, with or without kaikid.
func TestRunCLIDesktopCoversEveryField(t *testing.T) {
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
			run := func(wantCode int, args ...string) desktop.Status {
				t.Helper()
				var stdout, stderr bytes.Buffer
				code := app.RunCLI(context.Background(), append([]string{"desktop", "--json"}, args...), &stdout, &stderr)
				if code != wantCode {
					t.Fatalf("desktop %v code=%d err=%q", args, code, stderr.String())
				}
				var st desktop.Status
				if code == 0 {
					if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
						t.Fatalf("desktop %v printed %q: %v", args, stdout.String(), err)
					}
				}
				return st
			}

			run(0, "set", "--idle-lock=600")
			st := run(0, "set", "--style=plain", "--launcher=eyes", "--idle-dpms=off", "--idle-suspend=1800", "--osd-volume-step=2", "--osd-brightness-step=5", "--osd-timeout=3000", "--osd-show=off")
			want := desktop.Settings{
				Style:    "plain",
				Launcher: "eyes",
				Idle:     desktop.Idle{Lock: 600, DPMS: 0, Suspend: 1800},
				OSD:      desktop.OSD{VolumeStep: 2, BrightnessStep: 5, TimeoutMS: 3000},
			}
			if st.Values != want || !slices.Equal(st.Overridden, desktop.Fields()) {
				t.Errorf("after setting every field = %+v (overridden %v), want %+v", st.Values, st.Overridden, want)
			}
			if raw := readSettings(t, cfgDir, "desktop.json"); !strings.Contains(raw, `"lock": 600`) || !strings.Contains(raw, `"dpms": 0`) {
				t.Errorf("desktop.json:\n%s", raw)
			}
			st = run(0, "reset", "idle.dpms", "osd.volume_step")
			if st.Values.Idle.DPMS != 330 || st.Values.OSD.VolumeStep != 5 || st.Values.Idle.Lock != 600 {
				t.Errorf("after resetting two fields = %+v", st.Values)
			}
			if st = run(0, "status"); st.Values.OSD.TimeoutMS != 3000 {
				t.Errorf("status = %+v", st.Values)
			}
			if st = run(0, "reset"); len(st.Overridden) != 0 {
				t.Errorf("after a full reset overridden = %v", st.Overridden)
			}

			run(1, "set", "--idle-lock=5")
			run(2, "set")
			run(2, "set", "--style=grid")
			run(2, "set", "--launcher=wofi")
			run(2, "set", "--osd-timeout=soon")
			run(2, "set", "--osd-show=maybe")
			run(2, "reset", "idle.hibernate")
			run(2, "frobnicate")
		})
	}
}

func TestRunCLIDesktopStatusText(t *testing.T) {
	tmp := setupIsolatedEnv(t)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"desktop", "set", "--idle-lock=90", "--idle-suspend=off"}, &stdout, &stderr); code != 0 {
		t.Fatalf("desktop set code=%d err=%q", code, stderr.String())
	}
	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"desktop", "status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("desktop code=%d err=%q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"idle.lock", "1 min 30 s", "(default: 5 min)", "idle.suspend", "never", "osd.volume_step", "5%", "osd.timeout_ms", "1500 ms", "desktop.json"} {
		if !strings.Contains(out, want) {
			t.Errorf("status text lacks %q:\n%s", want, out)
		}
	}

	// The user's own file: said plainly, and an idle change is refused with exit 1.
	conf := filepath.Join(tmp, "config", "hypr", "hypridle.conf")
	if err := os.WriteFile(conf, []byte("general {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"desktop", "status"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "managed by your "+conf) {
		t.Errorf("status beside a user's hypridle.conf: code=%d out:\n%s", code, stdout.String())
	}
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"desktop", "set", "--idle-lock=120"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), conf) {
		t.Errorf("idle set beside a user's hypridle.conf: code=%d err=%q", code, stderr.String())
	}
}

// The volume key moves by the step from desktop.json; a broken file costs
// only the setting, not the key.
func TestRunCLIOSDUsesTheDesktopSteps(t *testing.T) {
	tmp := setupIsolatedEnv(t)
	cfg := filepath.Join(tmp, "config", "kaiki")
	if err := os.MkdirAll(cfg, 0o750); err != nil {
		t.Fatal(err)
	}
	for content, want := range map[string]string{
		`{"osd": {"volume_step": 2, "brightness_step": 25}}`: "would run: wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 2%+\n",
		`{"osd": {"volume_step": 2},}`:                       "would run: wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 5%+\n",
	} {
		if err := os.WriteFile(filepath.Join(cfg, "desktop.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), []string{"osd", "--dry-run", "volume", "up"}, &stdout, &stderr); code != 0 || !strings.HasPrefix(stdout.String(), want) {
			t.Errorf("osd --dry-run over %s: code=%d out=%q, want it to start with %q", content, code, stdout.String(), want)
		}
		if broken := strings.Contains(content, ",}"); broken != strings.Contains(stderr.String(), "desktop.json") {
			t.Errorf("osd --dry-run over %s: stderr = %q", content, stderr.String())
		}
	}
}
