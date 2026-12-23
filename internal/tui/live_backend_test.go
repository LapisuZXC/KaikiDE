package tui_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
	"github.com/LapisuZXC/KaikiDE/internal/tui"
)

func TestLiveBackendThemeRPCs(t *testing.T) {
	t.Parallel()

	sock, gotSwitched, _ := startCalendarThemeRPCServer(t)
	lb := tui.NewLiveBackend(tui.LiveDeps{SocketPath: sock})
	ctx := context.Background()

	if cur, err := lb.CurrentTheme(ctx); err != nil || cur.ID != "cyber" {
		t.Fatalf("CurrentTheme = (%+v, %v)", cur, err)
	}
	if err := lb.SwitchTheme(ctx, "sakura"); err != nil || *gotSwitched != "sakura" {
		t.Fatalf("SwitchTheme = (%v, got=%q)", err, *gotSwitched)
	}
}

func TestLiveBackendCalendarRPCs(t *testing.T) {
	t.Parallel()

	sock, _, gotLines := startCalendarThemeRPCServer(t)
	lb := tui.NewLiveBackend(tui.LiveDeps{SocketPath: sock})
	ctx := context.Background()

	if items, err := lb.CalendarDay(ctx, "2026-12-11"); err != nil || len(items) != 1 || items[0].LineIdx != 0 {
		t.Fatalf("CalendarDay = (%+v, %v)", items, err)
	}
	if _, err := lb.CalendarAdd(ctx, "2026-12-11", "Added", "10:00-11:00"); err != nil {
		t.Fatalf("CalendarAdd: %v", err)
	}
	seen := calendar.DayItem{LineIdx: 0, Title: "Zero-idx task", Line: "- [ ] Zero-idx task"}
	if _, err := lb.CalendarToggle(ctx, "2026-12-11", seen); err != nil {
		t.Fatalf("CalendarToggle: %v", err)
	}
	if err := lb.CalendarDelete(ctx, "2026-12-11", seen); err != nil {
		t.Fatalf("CalendarDelete: %v", err)
	}
	want := `{"day":"2026-12-11","line_idx":0,"line":"- [ ] Zero-idx task"}`
	if !slices.Equal(*gotLines, []string{want, want}) {
		t.Errorf("toggle and delete params = %q, want %q twice", *gotLines, want)
	}
}

func startCalendarThemeRPCServer(t *testing.T) (string, *string, *[]string) {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	srv := ipc.NewServer(sock)
	var gotLines []string
	var gotSwitched string

	srv.Handle(protocol.MethodThemeCurrent, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return theme.ResolvedTheme{ID: "cyber", Colors: theme.Palette{Accent1: "#00f0ff"}}, nil
	})
	srv.Handle(protocol.MethodThemeSwitch, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p struct {
			Target string `json:"target"`
		}
		_ = json.Unmarshal(raw, &p)
		gotSwitched = p.Target
		return map[string]string{"theme_id": p.Target}, nil
	})
	srv.Handle(protocol.MethodCalendarDay, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return map[string]any{"day": "2026-12-11", "items": []calendar.DayItem{{LineIdx: 0, Title: "Zero-idx task"}}}, nil
	})
	srv.Handle(protocol.MethodCalendarAdd, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return calendar.DayItem{LineIdx: 2, Title: "Added", TimeStr: "10:00-11:00"}, nil
	})
	srv.Handle(protocol.MethodCalendarToggle, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		gotLines = append(gotLines, string(raw))
		return calendar.DayItem{LineIdx: 0, Done: true}, nil
	})
	srv.Handle(protocol.MethodCalendarDelete, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		gotLines = append(gotLines, string(raw))
		return map[string]any{"deleted": true}, nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ctx)
	}()
	<-srv.Ready()
	t.Cleanup(func() {
		cancel()
		_ = srv.Shutdown(context.Background())
		<-done
	})
	return sock, &gotSwitched, &gotLines
}

func TestLiveBackendCanceledCtxSkipsLocalFallback(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	calSvc := calendar.New(calendar.Deps{HomeDir: tmp, ConfigDir: tmp, StateDir: tmp, DataDir: tmp})
	lb := tui.NewLiveBackend(tui.LiveDeps{
		SocketPath: filepath.Join(tmp, "missing.sock"),
		Calendar:   calSvc,
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := lb.CalendarAdd(ctx, "2026-12-11", "Must Not Write", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled CalendarAdd err = %v, want context.Canceled", err)
	}
	if _, err := lb.PomodoroToggle(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled PomodoroToggle err = %v, want context.Canceled", err)
	}
	if _, _, err := lb.Subscribe(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Subscribe err = %v, want context.Canceled", err)
	}
	items, err := calSvc.LoadDayItems("2026-12-11")
	if err != nil || len(items) != 0 {
		t.Errorf("canceled RPC must not mutate local calendar: items=%+v err=%v", items, err)
	}
}

func TestLiveBackendLocalFallbackAndNilDeps(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	calSvc := calendar.New(calendar.Deps{HomeDir: tmp, ConfigDir: tmp, StateDir: tmp, DataDir: tmp})
	themeSvc := theme.New(theme.Deps{HomeDir: tmp, ConfigDir: tmp, CacheDir: tmp})
	lb := tui.NewLiveBackend(tui.LiveDeps{
		SocketPath: filepath.Join(tmp, "missing.sock"),
		Calendar:   calSvc,
		Theme:      themeSvc,
	})
	ctx := context.Background()

	if themes, err := lb.ListThemes(ctx); err != nil || len(themes) == 0 {
		t.Fatalf("local fallback ListThemes = (%d, %v)", len(themes), err)
	}
	if _, err := lb.CalendarAdd(ctx, "2026-12-11", "Offline Task", ""); err != nil {
		t.Fatalf("local fallback CalendarAdd: %v", err)
	}
	items, err := lb.CalendarDay(ctx, "2026-12-11")
	if err != nil || len(items) != 1 || items[0].Title != "Offline Task" {
		t.Fatalf("local fallback CalendarDay = (%+v, %v)", items, err)
	}

	empty := tui.NewLiveBackend(tui.LiveDeps{})
	if _, err := empty.ListThemes(ctx); !errors.Is(err, tui.ErrNoBackend) {
		t.Errorf("nil theme service err = %v, want ErrNoBackend", err)
	}
	if _, err := empty.CalendarDay(ctx, "2026-12-11"); !errors.Is(err, tui.ErrNoBackend) {
		t.Errorf("nil calendar service err = %v, want ErrNoBackend", err)
	}
}
