package tui_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
	"github.com/LapisuZXC/KaikiDE/internal/tui"
)

func TestPickModelFilterNavAndCancel(t *testing.T) {
	t.Parallel()

	items := []menu.PickItem{
		{ID: "en", Label: "Alpha", Description: "English item"},
		{ID: "jp", Label: "日本語メニュー", Description: "Japanese item"},
	}
	var m tea.Model = tui.NewPickModel("Select", items, tui.DefaultPalette())
	m, _ = m.Update(keyMsg("/"))
	for _, r := range "日本語" {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if !strings.Contains(m.View(), "日本語メニュー") || strings.Contains(m.View(), "Alpha") {
		t.Fatalf("filtered view = %s", m.View())
	}
	m, _ = m.Update(keyMsg("enter"))
	pm := m.(tui.PickModel)
	if pm.Canceled() || pm.Selected().ID != "jp" {
		t.Fatalf("selected = (%+v, canceled=%t), want jp", pm.Selected(), pm.Canceled())
	}

	var c tea.Model = tui.NewPickModel("Select", items, tui.DefaultPalette())
	c, _ = c.Update(keyMsg("esc"))
	if !c.(tui.PickModel).Canceled() {
		t.Error("expected Esc to cancel PickModel")
	}
}

func TestConfirmAndSecretModels(t *testing.T) {
	t.Parallel()

	var cm tea.Model = tui.NewConfirmModel("Reboot?", tui.DefaultPalette())
	if cm.(tui.ConfirmModel).Confirmed() {
		t.Fatal("ConfirmModel must default to No")
	}
	cm, _ = cm.Update(keyMsg("y"))
	if !cm.(tui.ConfirmModel).Confirmed() {
		t.Error("y must confirm ConfirmModel")
	}

	var sm tea.Model = tui.NewSecretModel("Wi-Fi Password", tui.DefaultPalette())
	for _, r := range "hunter2" {
		sm, _ = sm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if strings.Contains(sm.View(), "hunter2") {
		t.Errorf("SecretModel view must mask password, got: %s", sm.View())
	}
	sm, _ = sm.Update(keyMsg("enter"))
	if got := sm.(tui.SecretModel).Value(); got != "hunter2" {
		t.Errorf("SecretModel.Value = %q, want hunter2", got)
	}
}

func TestLiveBackendRPC(t *testing.T) {
	t.Parallel()

	sock, _ := startFakeTUIDaemon(t)
	lb := tui.NewLiveBackend(tui.LiveDeps{SocketPath: sock})
	ctx := context.Background()

	themes, err := lb.ListThemes(ctx)
	if err != nil || len(themes) != 1 || themes[0].ID != "daemon-theme" {
		t.Fatalf("ListThemes via RPC = (%+v, %v)", themes, err)
	}
	pomo, err := lb.PomodoroStatus(ctx)
	if err != nil || pomo.RemainingSec != 900 {
		t.Fatalf("PomodoroStatus via RPC = (%+v, %v)", pomo, err)
	}
}

func TestLiveBackendSubscribe(t *testing.T) {
	t.Parallel()

	sock, srv := startFakeTUIDaemon(t)
	lb := tui.NewLiveBackend(tui.LiveDeps{SocketPath: sock})
	evCh, stopSub, err := lb.Subscribe(context.Background())
	if err != nil || evCh == nil {
		t.Fatalf("Subscribe = (%v, %v)", evCh, err)
	}
	defer stopSub()

	if err := srv.Publish(protocol.TopicTheme, "switched", nil); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	select {
	case ev := <-evCh:
		if string(ev.Topic) != "theme" {
			t.Errorf("event topic = %q, want theme", ev.Topic)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for subscribed theme event")
	}
}

func startFakeTUIDaemon(t *testing.T) (string, *ipc.Server) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	srv := ipc.NewServer(sock)
	srv.Handle(protocol.MethodThemeList, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return []theme.Summary{{ID: "daemon-theme", Label: "Daemon", Active: true}}, nil
	})
	srv.Handle(protocol.MethodPomodoroStatus, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return calendar.PomodoroState{Status: "running", Phase: "focus", FocusMin: 25, BreakMin: 5, RemainingSec: 900}, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = srv.Serve(ctx)
	}()
	<-srv.Ready()
	t.Cleanup(func() {
		cancel()
		_ = srv.Shutdown(context.Background())
		<-serveDone
	})
	return sock, srv
}

func TestLiveBackendOfflineFallback(t *testing.T) {
	t.Parallel()

	offline := tui.NewLiveBackend(tui.LiveDeps{SocketPath: filepath.Join(t.TempDir(), "missing.sock")})
	offCh, offStop, offErr := offline.Subscribe(context.Background())
	offStop()
	if offErr != nil || offCh != nil || len(offline.PowerActions()) != 6 {
		t.Errorf("offline fallback = (ch=%v err=%v actions=%d)", offCh, offErr, len(offline.PowerActions()))
	}
}
