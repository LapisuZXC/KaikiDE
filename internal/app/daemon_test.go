package app_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestDaemonEndToEndCLIWatcherAndShutdown(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	addBaseThemes(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))

	cancelDaemon, doneCh := startTestDaemon(t, sockPath)
	assertDaemonPingAndSingleInstance(t, sockPath)
	assertDaemonCLIThroughSocket(t)
	assertDaemonVaultWatcherPublishes(t, sockPath, tmp)

	cancelDaemon()
	if code := <-doneCh; code != 0 {
		t.Fatalf("daemon exit code = %d, want 0", code)
	}
	if _, err := os.Stat(sockPath); !os.IsNotExist(err) {
		t.Errorf("socket %s not cleaned up after shutdown (err=%v)", sockPath, err)
	}
}

func assertDaemonPingAndSingleInstance(t *testing.T, sockPath string) {
	t.Helper()
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatalf("dial daemon: %v", err)
	}
	defer func() { _ = client.Close() }()

	var ping protocol.PingResult
	if err := client.Call(context.Background(), protocol.MethodPing, nil, &ping); err != nil {
		t.Fatalf("v1/ping: %v", err)
	}
	if ping.Version != app.Version || ping.ProtocolVersion != protocol.ProtocolVersion {
		t.Errorf("ping = %+v, want version=%s proto=%s", ping, app.Version, protocol.ProtocolVersion)
	}

	var out2, err2 bytes.Buffer
	if code := app.RunDaemon(context.Background(), []string{"--socket=" + sockPath}, &out2, &err2, app.Hardware{}); code != 1 {
		t.Errorf("second daemon exit code = %d, want 1 (stderr=%q)", code, err2.String())
	}
}

func assertDaemonCLIThroughSocket(t *testing.T) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"calendar", "--json", "add", "--day=2026-12-11", "--time=10:00", "RPC task"}, &stdout, &stderr); code != 0 {
		t.Fatalf("calendar add via daemon code=%d err=%q", code, stderr.String())
	}
	var item calendar.DayItem
	if err := json.Unmarshal(stdout.Bytes(), &item); err != nil || item.Title != "RPC task" {
		t.Fatalf("calendar add result = (%+v, %v)", item, err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"calendar", "set-vault", "nonexistent"}, &stdout, &stderr); code != 1 {
		t.Errorf("set-vault missing code = %d, want 1", code)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"theme", "--json", "switch", "--dry-run", "yomi"}, &stdout, &stderr); code != 0 {
		t.Fatalf("theme switch dry-run via daemon code=%d err=%q", code, stderr.String())
	}
	var rep theme.ApplyReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || rep.ThemeID != "yomi" || !rep.DryRun {
		t.Errorf("theme switch report = (%+v, %v)", rep, err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"anim", "--json", "apply", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("anim apply dry-run via daemon code=%d err=%q", code, stderr.String())
	}
}

func assertDaemonVaultWatcherPublishes(t *testing.T, sockPath, tmp string) {
	t.Helper()
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatalf("dial subscriber: %v", err)
	}
	defer func() { _ = client.Close() }()

	sub, err := client.Subscribe(context.Background(), []protocol.Topic{protocol.TopicCalendar})
	if err != nil {
		t.Fatalf("subscribe calendar: %v", err)
	}

	dailyDir := filepath.Join(tmp, "data", "kaiki", "calendar", "daily_notes")
	if err := os.MkdirAll(dailyDir, 0o750); err != nil {
		t.Fatalf("mkdir dailyDir: %v", err)
	}
	// Create a hidden temp file next to the real note; watcher must filter it and only emit noteFile.
	if err := os.WriteFile(filepath.Join(dailyDir, ".kaiki-tmp-noise"), []byte("tmp"), 0o600); err != nil {
		t.Fatalf("write noise file: %v", err)
	}
	noteFile := filepath.Join(dailyDir, "2026-12-12.md")
	if err := os.WriteFile(noteFile, []byte("- [ ] External edit from Obsidian\n"), 0o600); err != nil {
		t.Fatalf("write noteFile: %v", err)
	}

	waitForWatchedFileEvent(t, sub, noteFile)
}

func TestWaybarPomodoroStreamAndReconnect(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	cancelD1, doneD1 := startTestDaemon(t, sockPath)

	lines, cancelWB, wbDone := startTestWaybar(t, "pomodoro")

	if first := nextWaybarPayload(t, lines); first.Class != "idle" {
		t.Fatalf("initial waybar payload = %+v, want class=idle", first)
	}
	mustRunCLIOK(t, "pomodoro", "toggle")
	if running := waitWaybarClass(t, lines, "focus"); running.Class != "focus" {
		t.Fatalf("after toggle payload = %+v, want class=focus", running)
	}
	mustRunCLIOK(t, "pomodoro", "reset")
	if idle := waitWaybarClass(t, lines, "idle"); idle.Class != "idle" {
		t.Fatalf("after live reset payload = %+v, want class=idle", idle)
	}

	cancelD1()
	if code := <-doneD1; code != 0 {
		t.Fatalf("daemon #1 exit code = %d, want 0", code)
	}
	cancelD2, doneD2 := startTestDaemon(t, sockPath)
	defer func() {
		cancelD2()
		<-doneD2
	}()

	mustRunCLIOK(t, "pomodoro", "toggle")
	if afterReconnect := waitWaybarClass(t, lines, "focus"); afterReconnect.Class != "focus" {
		t.Fatalf("after reconnect toggle = %+v, want focus", afterReconnect)
	}

	cancelWB()
	if code := <-wbDone; code != 0 {
		t.Errorf("waybar exit code = %d, want 0", code)
	}
}

func TestWaybarThemeStreamReceivesSwitchEvent(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	addBaseThemes(t)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()

	lines, cancelWB, wbDone := startTestWaybar(t, "theme")
	if initial := nextWaybarPayload(t, lines); !strings.Contains(initial.Tooltip, "kage") || !strings.Contains(initial.Tooltip, "Right click: settings") {
		t.Fatalf("initial theme payload = %+v, want kage", initial)
	}

	mustRunCLIOK(t, "theme", "switch", "yomi", "--no-notify")
	if switched := nextWaybarPayload(t, lines); !strings.Contains(switched.Tooltip, "yomi") {
		t.Errorf("switched theme payload = %+v, want yomi", switched)
	}

	cancelWB()
	if code := <-wbDone; code != 0 {
		t.Errorf("waybar theme exit code = %d, want 0", code)
	}
}

func TestDaemonThemeSwitchAppliesPerThemeAnimations(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	addBaseThemes(t)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()

	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatalf("dial daemon: %v", err)
	}
	defer func() { _ = client.Close() }()

	// Switching to yomi applies bundled swarm anim + outline clock; switching to kage applies smoke anim + editorial clock.
	mustRunCLIOK(t, "theme", "switch", "yomi", "--no-notify")
	var st anim.StatusReport
	if err := client.Call(context.Background(), protocol.MethodAnimStatus, nil, &st); err != nil || st.Config.WindowStyle != anim.StyleSwarm {
		t.Fatalf("yomi anim status = (%+v, %v), want swarm", st, err)
	}
	var ov overlay.Config
	if err := client.Call(context.Background(), protocol.MethodOverlayStatus, nil, &ov); err != nil || ov.Clock.Style != overlay.StyleOutline {
		t.Fatalf("yomi overlay status = (%+v, %v), want outline", ov, err)
	}

	mustRunCLIOK(t, "theme", "switch", "kage", "--no-notify")
	if err := client.Call(context.Background(), protocol.MethodAnimStatus, nil, &st); err != nil || st.Config.WindowStyle != anim.StyleSmoke {
		t.Fatalf("kage anim status = (%+v, %v), want smoke", st, err)
	}
	if err := client.Call(context.Background(), protocol.MethodOverlayStatus, nil, &ov); err != nil || ov.Clock.Style != overlay.StyleEditorial {
		t.Fatalf("kage overlay status = (%+v, %v), want editorial", ov, err)
	}

	// Customizing kage via v1/anim.set and v1/overlay.set must not overwrite yomi's presets.
	customKage := st.Config
	customKage.WindowStyle = anim.StyleBurn
	var setRes struct {
		Config anim.Config `json:"config"`
	}
	if err := client.Call(context.Background(), protocol.MethodAnimSet, customKage, &setRes); err != nil || setRes.Config.WindowStyle != anim.StyleBurn {
		t.Fatalf("v1/anim.set kage = (%+v, %v), want burn", setRes, err)
	}
	ov.Clock.Style = overlay.StyleCyber
	if err := client.Call(context.Background(), protocol.MethodOverlaySet, ov, &ov); err != nil || ov.Clock.Style != overlay.StyleCyber {
		t.Fatalf("v1/overlay.set kage = (%+v, %v), want cyber", ov, err)
	}

	mustRunCLIOK(t, "theme", "switch", "yomi", "--no-notify")
	if err := client.Call(context.Background(), protocol.MethodAnimStatus, nil, &st); err != nil || st.Config.WindowStyle != anim.StyleSwarm {
		t.Fatalf("yomi anim status after kage override = (%+v, %v), want swarm", st, err)
	}
	if err := client.Call(context.Background(), protocol.MethodOverlayStatus, nil, &ov); err != nil || ov.Clock.Style != overlay.StyleOutline {
		t.Fatalf("yomi overlay status after kage override = (%+v, %v), want outline", ov, err)
	}

	mustRunCLIOK(t, "theme", "switch", "kage", "--no-notify")
	if err := client.Call(context.Background(), protocol.MethodAnimStatus, nil, &st); err != nil || st.Config.WindowStyle != anim.StyleBurn {
		t.Fatalf("kage anim status after switch back = (%+v, %v), want preserved burn", st, err)
	}
	if err := client.Call(context.Background(), protocol.MethodOverlayStatus, nil, &ov); err != nil || ov.Clock.Style != overlay.StyleCyber {
		t.Fatalf("kage overlay status after switch back = (%+v, %v), want preserved cyber", ov, err)
	}

	if err := client.Call(context.Background(), protocol.MethodOverlaySet, map[string]any{"reset_theme": true}, &ov); err != nil || ov.Clock.Style != overlay.StyleEditorial {
		t.Fatalf("v1/overlay.set reset_theme kage = (%+v, %v), want editorial", ov, err)
	}
}

func setupTestDaemonSocket(t *testing.T) string {
	t.Helper()
	tmp := setupIsolatedEnv(t)
	runDir := filepath.Join(tmp, "run")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatalf("mkdir runDir: %v", err)
	}
	return filepath.Join(runDir, "kaiki.sock")
}

func startTestWaybar(t *testing.T, module string) (<-chan protocol.WaybarPayload, context.CancelFunc, <-chan int) {
	t.Helper()
	pr, pw := io.Pipe()
	wbCtx, cancelWB := context.WithCancel(context.Background())
	wbDone := make(chan int, 1)
	go func() {
		var stderr bytes.Buffer
		code := app.RunCLI(wbCtx, []string{"waybar", module}, pw, &stderr)
		_ = pw.Close()
		wbDone <- code
	}()
	return readWaybarPayloadsAsync(t, pr), cancelWB, wbDone
}

func mustRunCLIOK(t *testing.T, args ...string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	if code := app.RunCLI(context.Background(), args, &out, &errBuf); code != 0 {
		t.Fatalf("RunCLI(%v) code=%d err=%q", args, code, errBuf.String())
	}
}

func startTestDaemon(t *testing.T, sockPath string) (context.CancelFunc, <-chan int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	doneCh := make(chan int, 1)
	go func() {
		var stdout, stderr bytes.Buffer
		doneCh <- app.RunDaemon(ctx, nil, &stdout, &stderr, app.Hardware{})
	}()

	deadline := time.After(3 * time.Second)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case code := <-doneCh:
			cancel()
			t.Fatalf("daemon exited prematurely with code %d", code)
		case <-deadline:
			cancel()
			t.Fatalf("timed out waiting for daemon socket %s", sockPath)
		case <-ticker.C:
			c, err := ipc.Dial(context.Background(), sockPath)
			if err == nil {
				_ = c.Close()
				return cancel, doneCh
			}
		}
	}
}

func readWaybarPayloadsAsync(t *testing.T, r io.Reader) <-chan protocol.WaybarPayload {
	t.Helper()
	ch := make(chan protocol.WaybarPayload, 32)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			var p protocol.WaybarPayload
			if err := json.Unmarshal(sc.Bytes(), &p); err == nil {
				ch <- p
			}
		}
	}()
	return ch
}

func nextWaybarPayload(t *testing.T, ch <-chan protocol.WaybarPayload) protocol.WaybarPayload {
	t.Helper()
	select {
	case p, ok := <-ch:
		if !ok {
			t.Fatal("waybar stream closed unexpectedly")
		}
		return p
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for waybar payload")
		return protocol.WaybarPayload{}
	}
}

func waitWaybarClass(t *testing.T, ch <-chan protocol.WaybarPayload, wantClass string) protocol.WaybarPayload {
	t.Helper()
	deadline := time.After(4 * time.Second)
	for {
		select {
		case p, ok := <-ch:
			if !ok {
				t.Fatalf("waybar stream closed before class %q", wantClass)
			}
			if p.Class == wantClass {
				return p
			}
		case <-deadline:
			t.Fatalf("timed out waiting for waybar class %q", wantClass)
		}
	}
}
