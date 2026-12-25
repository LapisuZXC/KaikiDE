package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type featuresGot struct {
	Features []struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	} `json:"features"`
	Problem string `json:"problem"`
}

func (f featuresGot) calendarOn() bool {
	for _, p := range f.Features {
		if p.ID == "calendar" {
			return p.Enabled
		}
	}
	return false
}

func setFeature(t *testing.T, client *ipc.Client, on bool) {
	t.Helper()
	var got featuresGot
	mustCall(t, client, protocol.MethodFeaturesSet, map[string]any{"id": "calendar", "enabled": on}, &got)
	if got.calendarOn() != on {
		t.Fatalf("after set %v: %+v", on, got)
	}
}

func wantRPCCode(t *testing.T, client *ipc.Client, method string, params any, code int) {
	t.Helper()
	err := client.Call(context.Background(), method, params, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != code {
		t.Errorf("%s: error = %v, want code %d", method, err, code)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out: %s", what)
}

// partMethods reads the protocol's own list, so a method added to the calendar
// later is held to the switch too.
func partMethods(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile("../protocol/methods.go")
	if err != nil {
		t.Fatal(err)
	}
	var methods []string
	for _, m := range regexp.MustCompile(`"(v1/(?:calendar|pomodoro)\.[a-z_]+)"`).FindAllStringSubmatch(string(src), -1) {
		methods = append(methods, m[1])
	}
	if len(methods) < 10 {
		t.Fatalf("found only %v", methods)
	}
	return methods
}

func TestEveryMethodOfAnOffPartIsUnavailable(t *testing.T) {
	client, _ := settingsDaemon(t)
	setFeature(t, client, false)
	for _, method := range partMethods(t) {
		wantRPCCode(t, client, method, map[string]any{}, protocol.CodeUnavailable)
	}
	mustCall(t, client, protocol.MethodThemeList, nil, nil)
	setFeature(t, client, true)
	mustCall(t, client, protocol.MethodPomodoroStatus, nil, nil)
}

func TestFeaturesSetRefusesBadRequests(t *testing.T) {
	client, cfg := settingsDaemon(t)
	wantRPCCode(t, client, protocol.MethodFeaturesSet, map[string]any{"id": "calendar"}, protocol.CodeInvalidParams)
	wantRPCCode(t, client, protocol.MethodFeaturesSet, map[string]any{"enabled": false}, protocol.CodeInvalidParams)
	wantRPCCode(t, client, protocol.MethodFeaturesSet, map[string]any{"id": "theme", "enabled": false}, protocol.CodeNotFound)
	if _, err := os.Stat(filepath.Join(cfg, "features.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused request left a file: %v", err)
	}
}

func TestABrokenFileDoesNotSwitchAPartOnOverARestart(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	home := filepath.Dir(filepath.Dir(sockPath))
	path := filepath.Join(home, "config", "kaiki", "features.json")
	// By hand, so that the choice is kaikid's to remember, not the command's.
	mustWriteAppFile(t, path, `{"disabled": ["calendar"]}`)
	cancel, done := startTestDaemon(t, sockPath)
	cancel()
	<-done
	mustWriteAppFile(t, path, "{")

	cancel, done = startTestDaemon(t, sockPath)
	t.Cleanup(func() { cancel(); <-done })
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	var got featuresGot
	mustCall(t, client, protocol.MethodFeaturesList, nil, &got)
	if got.calendarOn() || got.Problem == "" {
		t.Errorf("after the restart: %+v", got)
	}
	wantRPCCode(t, client, protocol.MethodCalendarDay, nil, protocol.CodeUnavailable)
	if code, _, errOut := kaikiExit("calendar", "day"); code != 3 {
		t.Errorf("calendar day = %d %q", code, errOut)
	}
}

func TestAnOffCalendarMakesNoNotesFolderUntilItIsOn(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	home := filepath.Dir(filepath.Dir(sockPath))
	mustWriteAppFile(t, filepath.Join(home, "config", "kaiki", "features.json"), `{"disabled": ["calendar"]}`)
	cancel, done := startTestDaemon(t, sockPath)
	t.Cleanup(func() { cancel(); <-done })
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	notes := func() []string {
		var dirs []string
		for path, kind := range treeOf(t, home) {
			if kind == "dir" && strings.HasPrefix(path, "data/kaiki/") {
				dirs = append(dirs, path)
			}
		}
		return dirs
	}
	time.Sleep(300 * time.Millisecond)
	if got := notes(); len(got) > 0 {
		t.Fatalf("an off calendar made %v", got)
	}
	setFeature(t, client, true)
	eventually(t, "the notes folder of a calendar switched on", func() bool { return len(notes()) > 0 })
}

func TestSwitchingOffPausesTheTimerAndEmptiesTheBarCell(t *testing.T) {
	client, _ := settingsDaemon(t)
	var st calendar.PomodoroState
	mustCall(t, client, protocol.MethodPomodoroToggle, nil, &st)
	if st.Status != calendar.PomoStatusRunning {
		t.Fatalf("status = %q", st.Status)
	}
	lines, stop, done := startTestWaybar(t, "pomodoro")
	t.Cleanup(func() { stop(); <-done })
	waitWaybarClass(t, lines, "focus")

	setFeature(t, client, false)
	if p := waitWaybarClass(t, lines, "off"); p.Text != "" {
		t.Errorf("the cell of an off part shows %q", p.Text)
	}
	setFeature(t, client, true)
	waitWaybarClass(t, lines, "paused")
	mustCall(t, client, protocol.MethodPomodoroStatus, nil, &st)
	if st.Status != calendar.PomoStatusPaused || st.RemainingSec < 1 {
		t.Errorf("after off and on: %+v", st)
	}
}

func TestABarCellStartedWhileOffComesBack(t *testing.T) {
	client, _ := settingsDaemon(t)
	setFeature(t, client, false)
	lines, stop, done := startTestWaybar(t, "pomodoro")
	t.Cleanup(func() { stop(); <-done })
	waitWaybarClass(t, lines, "off")
	setFeature(t, client, true)
	waitWaybarClass(t, lines, "idle")
}

func TestAHandEditAppliesAndABrokenFileChangesNothing(t *testing.T) {
	client, cfg := settingsDaemon(t)
	path := filepath.Join(cfg, "features.json")
	list := func() featuresGot {
		var got featuresGot
		mustCall(t, client, protocol.MethodFeaturesList, nil, &got)
		return got
	}
	eventually(t, "the edit applies", func() bool {
		// Written again each time: the watch may not be in place yet.
		mustWriteAppFile(t, path, `{"disabled": ["calendar"]}`)
		time.Sleep(400 * time.Millisecond)
		return !list().calendarOn()
	})
	mustWriteAppFile(t, path, `{"disabled": [`)
	eventually(t, "the problem is reported", func() bool { return list().Problem != "" })
	if list().calendarOn() {
		t.Error("a broken file switched the calendar on")
	}
	wantRPCCode(t, client, protocol.MethodFeaturesSet, map[string]any{"id": "calendar", "enabled": true}, protocol.CodeValidationFailed)
	mustWriteAppFile(t, path, `{}`)
	eventually(t, "a repaired file applies", func() bool { got := list(); return got.calendarOn() && got.Problem == "" })
}

func TestASwitchIsAnnouncedOnce(t *testing.T) {
	client, cfg := settingsDaemon(t)
	watcher, err := ipc.Dial(context.Background(), filepath.Join(filepath.Dir(filepath.Dir(cfg)), "run", "kaiki.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watcher.Close() })
	sub, err := watcher.Subscribe(context.Background(), []protocol.Topic{protocol.TopicFeatures})
	if err != nil {
		t.Fatal(err)
	}
	setFeature(t, client, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ev, err := sub.Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got featuresGot
	if err := json.Unmarshal(ev.Data, &got); err != nil || got.calendarOn() {
		t.Errorf("event %s: %v", ev.Data, err)
	}
	// The settings watcher sees the same file change and must stay quiet.
	quiet, cancelQuiet := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancelQuiet()
	if ev, err := sub.Next(quiet); err == nil {
		t.Errorf("a second event: %s", ev.Data)
	}
}

func TestParallelSwitchesAndCallsSettle(t *testing.T) {
	client, cfg := settingsDaemon(t)
	sock := filepath.Join(filepath.Dir(filepath.Dir(cfg)), "run", "kaiki.sock")
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			c, err := ipc.Dial(context.Background(), sock)
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = c.Close() }()
			for n := range 10 {
				if err := c.Call(context.Background(), protocol.MethodFeaturesSet, map[string]any{"id": "calendar", "enabled": (i+n)%2 == 0}, nil); err != nil {
					t.Error(err)
				}
				// Either answer is right here; a hang or a race is not.
				_ = c.Call(context.Background(), protocol.MethodPomodoroToggle, nil, nil)
			}
		})
	}
	wg.Wait()
	setFeature(t, client, false)
	wantRPCCode(t, client, protocol.MethodPomodoroToggle, nil, protocol.CodeUnavailable)
}

func kaikiExit(args ...string) (code int, out, errOut string) {
	var stdout, stderr bytes.Buffer
	code = app.RunCLI(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestCommandsOfAnOffPartWithoutKaikid(t *testing.T) {
	home := setupIsolatedEnv(t)
	if code, out, errOut := kaikiExit("feature", "off", "calendar"); code != 0 || !strings.Contains(out, "switched off") {
		t.Fatalf("off = %d %q %q", code, out, errOut)
	}
	before := treeOf(t, home)
	tests := []struct {
		args []string
		code int
	}{
		{[]string{"calendar", "add", "Call"}, 3},
		{[]string{"calendar", "--json", "day"}, 3},
		{[]string{"pomodoro", "toggle"}, 3},
		{[]string{"tui", "pomodoro"}, 3},
		{[]string{"ui", "calendar"}, 0},
		{[]string{"ui", "--mode=pretty", "settings", "calendar"}, 0},
	}
	for _, tt := range tests {
		code, _, errOut := kaikiExit(tt.args...)
		if code != tt.code || !strings.Contains(errOut, "kaiki feature on calendar") {
			t.Errorf("%v = %d, stderr %q; want %d and the way back", tt.args, code, errOut, tt.code)
		}
	}
	if code, _, _ := kaikiExit("calendar", "help"); code != 0 {
		t.Errorf("help of an off part = %d", code)
	}
	if after := treeOf(t, home); !maps.Equal(before, after) {
		t.Errorf("a command of an off part wrote something:\n%v\n%v", before, after)
	}
	if code, _, _ := kaikiExit("feature", "on", "calendar"); code != 0 {
		t.Errorf("on = %d", code)
	}
	if code, _, errOut := kaikiExit("calendar", "day"); code != 0 {
		t.Errorf("calendar day after on = %d %q", code, errOut)
	}
}

func TestFeatureCommand(t *testing.T) {
	home := setupIsolatedEnv(t)
	before := treeOf(t, home)
	if code, out, _ := kaikiExit("feature", "off", "--dry-run", "calendar"); code != 0 || !strings.Contains(out, "would switch off") || !strings.Contains(out, "stays:") {
		t.Errorf("dry run = %d %q", code, out)
	}
	if after := treeOf(t, home); !maps.Equal(before, after) {
		t.Errorf("a dry run wrote %v", after)
	}
	if code, out, _ := kaikiExit("feature", "on", "calendar"); code != 0 || !strings.Contains(out, "already on") {
		t.Errorf("on twice = %d %q", code, out)
	}
	for _, args := range [][]string{{"feature", "off"}, {"feature", "off", "theme"}, {"feature", "of", "calendar"}} {
		if code, _, _ := kaikiExit(args...); code != 2 {
			t.Errorf("%v = %d, want 2", args, code)
		}
	}
	code, out, _ := kaikiExit("feature", "--json", "list")
	var got featuresGot
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || !got.calendarOn() {
		t.Errorf("list = %d %q %v", code, out, err)
	}
	mustWriteAppFile(t, filepath.Join(home, "config", "kaiki", "features.json"), "null")
	if code, _, errOut := kaikiExit("feature", "off", "calendar"); code != 1 || !strings.Contains(errOut, "features.json") {
		t.Errorf("broken file = %d %q", code, errOut)
	}
	if code, _, errOut := kaikiExit("pomodoro", "status"); code != 0 || !strings.Contains(errOut, "taking") {
		t.Errorf("a command under a broken file = %d %q", code, errOut)
	}
}
