package app_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	if !cfg.Clock.Enabled || cfg.ActivateLinux.Enabled {
		t.Fatalf("default overlay cfg = %+v", cfg)
	}
	assertOverlayTextContains(t, []string{"clock", "--style=japanese", "--position=bottom-left", "--size=L"}, "style=japanese")
	assertOverlayTextContains(t, []string{"activate", "--enabled=true", "--lang=en"}, "lang=en")
	assertOverlayTextContains(t, []string{"toggle", "clock"}, "enabled=false")

	for _, bad := range [][]string{
		{"overlay", "bogus"},
		{"overlay", "status", "extra"},
		{"overlay", "clock", "--enabled=maybe"},
		{"overlay", "activate", "extra"},
		{"overlay", "toggle", "unknown"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), bad, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code=%d, want 2 (stderr=%q)", bad, code, stderr.String())
		}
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

	toggled := mustRunOverlayJSON(t, "toggle", "activate")
	if !toggled.ActivateLinux.Enabled {
		t.Fatalf("after toggle activate = %+v", toggled)
	}
	assertNextOverlayEvent(t, sub, "toggled")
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
