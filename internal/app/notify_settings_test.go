package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func writeNotifySettingsFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// nextNotifySettings waits for the settings event that carries want; the
// file watcher repeats an event, so earlier ones are passed over.
func nextNotifySettings(t *testing.T, sub *ipc.Subscription, want notify.Settings) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			t.Fatalf("no notify/settings event with %+v: %v", want, err)
		}
		var st notify.SettingsStatus
		if ev.Topic == protocol.TopicNotify && ev.Type == "settings" && json.Unmarshal(ev.Data, &st) == nil && st.Settings == want {
			return
		}
	}
}

// The settings hub reads the settings and sends one changed field per click;
// kaikid merges each into notifications.json and keeps the rest of the file.
func TestDaemonNotifySettingsReadsAndPatches(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := notifySettingsFile(sockPath)
	writeNotifySettingsFile(t, path, `{"layout": "stacks", "rules": {"telegram": {"mute": true}}, "mine": 1}`)
	client, cfgDir := notifySettingsDaemon(t, sockPath)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicNotify)

	var st notify.SettingsStatus
	mustCall(t, client, protocol.MethodNotifySettings, nil, &st)
	want := notify.Settings{Layout: "stacks", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 7000, Max: 4}}
	if st.Settings != want || st.Defaults.Layout != "talismans" || st.Ranges.PopupMax.Max != 6 || len(st.Layouts) != 2 {
		t.Fatalf("v1/notify.settings = %+v, want %+v with defaults, layouts and ranges", st, want)
	}

	mustCall(t, client, protocol.MethodNotifySettings, goldenParams(t, "request_notify_settings_patch.golden.json", protocol.MethodNotifySettings), &st)
	want.Popup.Max = 2
	if st.Settings != want {
		t.Errorf("after the golden patch = %+v, want %+v", st.Settings, want)
	}
	nextNotifySettings(t, sub, want)
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"history": false, "popup": map[string]any{"low_ms": 2000}}, &st)
	want.History, want.Popup.LowMS = false, 2000
	if st.Settings != want {
		t.Errorf("after the second patch = %+v, want %+v", st.Settings, want)
	}
	nextNotifySettings(t, sub, want)

	keys := readSettingsMap(t, path)
	if string(keys["mine"]) != "1" || !strings.Contains(string(keys["rules"]), "telegram") || string(keys["layout"]) != `"stacks"` {
		t.Errorf("notifications.json lost a key it was not asked to change: %v", keys)
	}
	var rules notify.State
	mustCall(t, client, protocol.MethodNotifyState, nil, &rules)
	if !rules.Rules["telegram"].Mute {
		t.Errorf("rules after a settings patch = %+v, want telegram still muted", rules.Rules)
	}

	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"reset": true}, &st)
	if st.Settings != st.Defaults {
		t.Errorf("after reset = %+v, want the defaults %+v", st.Settings, st.Defaults)
	}
	if keys := readSettingsMap(t, path); len(keys) != 2 || keys["rules"] == nil || keys["mine"] == nil {
		t.Errorf("after reset the file holds %v, want only rules and mine", keys)
	}
}

func notifySettingsDaemon(t *testing.T, sockPath string) (*ipc.Client, string) {
	t.Helper()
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
	return client, filepath.Dir(notifySettingsFile(sockPath))
}

func TestDaemonNotifySettingsRefusesBadValuesAndBrokenFiles(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := notifySettingsFile(sockPath)
	client, _ := notifySettingsDaemon(t, sockPath)

	// The value already in force: nothing to write, so no file appears.
	var st notify.SettingsStatus
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"layout": "talismans", "popup": map[string]any{"max": 4}}, &st)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a patch that changes nothing wrote the file (stat err = %v)", err)
	}

	for name, tc := range map[string]struct {
		file  string
		patch map[string]any
	}{
		"a popup count out of range": {`{"layout": "stacks"}`, map[string]any{"popup": map[string]any{"max": 9}}},
		"an unknown layout":          {`{"layout": "stacks"}`, map[string]any{"layout": "grid"}},
		"a file that is not JSON":    {`{broken`, map[string]any{"history": false}},
		"a popup that is no object":  {`{"popup": "long"}`, map[string]any{"history": false}},
		"a read of a broken file":    {`{broken`, nil},
	} {
		writeNotifySettingsFile(t, path, tc.file)
		var params any
		if tc.patch != nil {
			params = tc.patch
		}
		err := client.Call(context.Background(), protocol.MethodNotifySettings, params, &st)
		var rpcErr *protocol.RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeValidationFailed {
			t.Errorf("%s: err = %v, want validation_failed", name, err)
		}
		if raw, _ := os.ReadFile(filepath.Clean(path)); string(raw) != tc.file {
			t.Errorf("%s: the file was rewritten to %s", name, raw)
		}
	}
}

// An edit by hand or by a command that ran without kaikid reaches the shell
// too: kaikid follows the file.
func TestDaemonAnnouncesAHandEditOfNotifySettings(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := notifySettingsFile(sockPath)
	_, cfgDir := notifySettingsDaemon(t, sockPath)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicNotify)
	// Whether the watch is in place yet or not: kaikid reads the file once
	// more when it is.
	writeNotifySettingsFile(t, path, `{"popup": {"normal_ms": 12000}}`)
	nextNotifySettings(t, sub, notify.Settings{Layout: "talismans", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 12000, Max: 4}})
}

func runNotifyCLI(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), append([]string{"notify"}, args...), &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func TestRunCLINotifySettingsWithoutKaikid(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := notifySettingsFile(sockPath)

	out, errOut, code := runNotifyCLI(t, "settings")
	want := "layout        talismans\nhistory       on\npopup low     4000 ms\npopup normal  7000 ms\npopup max     4\n"
	if code != 0 || out != want {
		t.Fatalf("settings: code=%d out=%q err=%q", code, out, errOut)
	}

	out, _, code = runNotifyCLI(t, "--dry-run", "settings", "--popup-max=2")
	if code != 0 || !strings.HasPrefix(out, "would write to "+path+":\n") || !strings.Contains(out, "popup max     2\n") {
		t.Errorf("dry run: code=%d out=%q", code, out)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a dry run wrote the file (stat err = %v)", err)
	}

	writeNotifySettingsFile(t, path, `{"rules": {"telegram": {"mute": true}}}`)
	out, errOut, code = runNotifyCLI(t, "settings", "--json", "--layout=stacks", "--history=false", "--popup-low=2000", "--popup-normal=9000", "--popup-max=2")
	var st notify.SettingsStatus
	wantSt := notify.Settings{Layout: "stacks", History: false, Popup: notify.Popup{LowMS: 2000, NormalMS: 9000, Max: 2}}
	if code != 0 || json.Unmarshal([]byte(out), &st) != nil || st.Settings != wantSt {
		t.Fatalf("settings set: code=%d out=%q err=%q", code, out, errOut)
	}
	if keys := readSettingsMap(t, path); !strings.Contains(string(keys["rules"]), "telegram") || string(keys["history"]) != "false" {
		t.Errorf("notifications.json = %v, want the rules kept and history false", keys)
	}

	out, _, code = runNotifyCLI(t, "settings", "--reset")
	if code != 0 || out != want {
		t.Errorf("reset: code=%d out=%q, want the defaults", code, out)
	}

	for _, args := range [][]string{
		{"settings", "--popup-max=0"},
		{"settings", "--popup-low=500"},
		{"settings", "--layout=grid"},
		{"settings", "--history=maybe"},
		{"settings", "extra"},
	} {
		if _, _, code := runNotifyCLI(t, args...); code != 2 {
			t.Errorf("notify %v code = %d, want 2", args, code)
		}
	}

	writeNotifySettingsFile(t, path, `{broken`)
	if _, errOut, code := runNotifyCLI(t, "settings", "--popup-max=2"); code != 1 || !strings.Contains(errOut, path) {
		t.Errorf("broken file: code=%d err=%q, want 1 and the file's name", code, errOut)
	}
	if raw, _ := os.ReadFile(filepath.Clean(path)); string(raw) != `{broken` {
		t.Errorf("a broken file was overwritten: %q", raw)
	}
}

// With kaikid running the command goes through it, so the shell hears of the
// change at once.
func TestRunCLINotifySettingsGoesThroughKaikid(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	_, cfgDir := notifySettingsDaemon(t, sockPath)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicNotify)
	if out, errOut, code := runNotifyCLI(t, "settings", "--popup-max=3"); code != 0 || !strings.Contains(out, "popup max     3\n") {
		t.Fatalf("settings --popup-max=3: code=%d out=%q err=%q", code, out, errOut)
	}
	nextNotifySettings(t, sub, notify.Settings{Layout: "talismans", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 7000, Max: 3}})
}

// Fast mode has no settings panel, so the command line must reach every field
// the hub's section can send. A field added to the patch without a flag here
// fails the test.
func TestNotifySettingsCLICoversEveryPatchField(t *testing.T) {
	flags := map[string]struct {
		arg  string
		want func(notify.Settings) bool
	}{
		"layout":          {"--layout=stacks", func(s notify.Settings) bool { return s.Layout == "stacks" }},
		"history":         {"--history=false", func(s notify.Settings) bool { return !s.History }},
		"popup.low_ms":    {"--popup-low=1500", func(s notify.Settings) bool { return s.Popup.LowMS == 1500 }},
		"popup.normal_ms": {"--popup-normal=20000", func(s notify.Settings) bool { return s.Popup.NormalMS == 20000 }},
		"popup.max":       {"--popup-max=6", func(s notify.Settings) bool { return s.Popup.Max == 6 }},
		"reset":           {"--reset", func(s notify.Settings) bool { return s == notify.DefaultSettings() }},
	}
	var fields []string
	var walk func(prefix string, typ reflect.Type)
	walk = func(prefix string, typ reflect.Type) {
		for i := range typ.NumField() {
			f := typ.Field(i)
			name := prefix + strings.Split(f.Tag.Get("json"), ",")[0]
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				walk(name+".", ft)
				continue
			}
			fields = append(fields, name)
		}
	}
	walk("", reflect.TypeFor[notify.SettingsPatch]())
	if len(fields) != len(flags) {
		t.Errorf("patch fields %v, flags for %d of them", fields, len(flags))
	}
	for _, field := range fields {
		tc, ok := flags[field]
		if !ok {
			t.Errorf("v1/notify.settings takes %q, and `kaiki notify settings` has no flag for it", field)
			continue
		}
		setupTestDaemonSocket(t)
		out, errOut, code := runNotifyCLI(t, "settings", "--json", tc.arg)
		var st notify.SettingsStatus
		if code != 0 || json.Unmarshal([]byte(out), &st) != nil || !tc.want(st.Settings) {
			t.Errorf("settings %s: code=%d out=%q err=%q", tc.arg, code, out, errOut)
		}
	}
}

// Do Not Disturb outlives kaikid: a restart for an update does not start
// ringing in the middle of a call.
func TestDaemonKeepsDoNotDisturbAcrossRestarts(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	statePath := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "state", "kaiki", "dnd.json")
	setDND := func(mode string) {
		t.Helper()
		c, err := ipc.Dial(context.Background(), sockPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		mustCall(t, c, protocol.MethodNotifyDND, map[string]string{"mode": mode}, nil)
	}

	cancelD, doneD := startTestDaemon(t, sockPath)
	if notifyStateOf(t, sockPath).DND {
		t.Error("a first start has Do Not Disturb on")
	}
	setDND("on")
	cancelD()
	<-doneD
	if raw, err := os.ReadFile(filepath.Clean(statePath)); err != nil || strings.TrimSpace(string(raw)) != `{"dnd":true}` {
		t.Errorf("dnd.json = %q, %v; want {\"dnd\":true}", raw, err)
	}

	cancelD, doneD = startTestDaemon(t, sockPath)
	if !notifyStateOf(t, sockPath).DND {
		t.Error("Do Not Disturb was lost in the restart")
	}
	setDND("off")
	cancelD()
	<-doneD

	// A state file kaikid cannot read is not worth refusing to start over.
	if err := os.WriteFile(statePath, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	cancelD, doneD = startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	if notifyStateOf(t, sockPath).DND {
		t.Error("a broken dnd.json turned Do Not Disturb on")
	}
}
