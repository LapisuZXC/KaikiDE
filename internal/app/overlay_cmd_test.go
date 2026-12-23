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

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func TestRunCLIOverlayFallbackAndBadArgs(t *testing.T) {
	setupIsolatedEnv(t)

	cfg := mustRunOverlayJSON(t, "status")
	if !cfg.Clock.Enabled {
		t.Fatalf("default overlay cfg = %+v", cfg)
	}
	assertOverlayTextContains(t, []string{"clock", "--style=japanese", "--position=bottom-left", "--size=L"}, "style=japanese")
	assertOverlayTextContains(t, []string{"toggle", "clock"}, "enabled=false")

	for _, bad := range [][]string{
		{"overlay", "bogus"},
		{"overlay", "status", "extra"},
		{"overlay", "clock", "--enabled=maybe"},
		{"overlay", "toggle", "unknown"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), bad, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code=%d, want 2 (stderr=%q)", bad, code, stderr.String())
		}
	}
}

// The watermark's commands stay known for a release: a keybind that still
// calls one is told where it went, with or without kaikid.
func TestRunCLIOverlayRemovedWatermarkCommands(t *testing.T) {
	tmp := setupIsolatedEnv(t)

	for _, args := range [][]string{
		{"overlay", "activate"},
		{"overlay", "activate", "--enabled=true", "--lang=ru"},
		{"overlay", "toggle", "activate"},
		{"overlay", "toggle", "activate-linux"},
		{"overlay", "--json", "toggle", "activate"},
	} {
		var stdout, stderr bytes.Buffer
		code := app.RunCLI(context.Background(), args, &stdout, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), "removed in 0.5, see CHANGELOG") || stdout.Len() != 0 {
			t.Errorf("RunCLI(%v) = code %d, out %q, err %q; want 2 and the removal note", args, code, stdout.String(), stderr.String())
		}
	}
	if _, err := os.Stat(filepath.Join(tmp, "config", "kaiki", "overlay.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a removed command created overlay.json (stat err = %v)", err)
	}
}

func TestDaemonOverlayRPCAndTopicEvent(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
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

	sub, err := client.Subscribe(context.Background(), []protocol.Topic{protocol.TopicOverlay})
	if err != nil {
		t.Fatalf("subscribe overlay: %v", err)
	}

	saved := mustRunOverlayJSON(t, "clock", "--style=cyber", "--size=S")
	if saved.Clock.Style != overlay.StyleCyber || saved.Clock.Size != overlay.SizeS {
		t.Fatalf("saved overlay = %+v", saved)
	}
	assertNextOverlayEvent(t, sub, "updated")

	toggled := mustRunOverlayJSON(t, "toggle", "clock")
	if toggled.Clock.Enabled {
		t.Fatalf("after toggle clock = %+v", toggled)
	}
	assertNextOverlayEvent(t, sub, "toggled")

	var cfg overlay.Config
	err = client.Call(context.Background(), protocol.MethodOverlayToggle, map[string]any{"target": "activate"}, &cfg)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("overlay.toggle activate err = %v, want invalid_params", err)
	}
}

func mustRunOverlayJSON(t *testing.T, subArgs ...string) overlay.Config {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"overlay", "--json"}, subArgs...)
	if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("overlay %v code=%d err=%q", subArgs, code, stderr.String())
	}
	var cfg overlay.Config
	if err := json.Unmarshal(stdout.Bytes(), &cfg); err != nil {
		t.Fatalf("decode overlay %v: %v", subArgs, err)
	}
	return cfg
}

func assertOverlayTextContains(t *testing.T, subArgs []string, want string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"overlay"}, subArgs...)
	if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), want) {
		t.Fatalf("overlay %v code=%d out=%q err=%q, want %q", subArgs, code, stdout.String(), stderr.String(), want)
	}
}

func assertNextOverlayEvent(t *testing.T, sub *ipc.Subscription, wantType string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ev, err := sub.Next(ctx)
	if err != nil || ev.Topic != protocol.TopicOverlay || ev.Type != wantType {
		t.Fatalf("overlay event = (%+v, %v), want overlay/%s", ev, err, wantType)
	}
}
