package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestDaemonRPCCoverageAndValidationEdgeCases(t *testing.T) {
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

	assertThemeAndAnimReadRPCs(t, client)
	assertCalendarRPCFullCRUDAndValidation(t, client)
	assertPomodoroRPCAllActions(t, client)
}

func assertThemeAndAnimReadRPCs(t *testing.T, client *ipc.Client) {
	t.Helper()
	var themes []theme.Summary
	if err := client.Call(context.Background(), protocol.MethodThemeList, nil, &themes); err != nil || len(themes) != 3 {
		t.Fatalf("v1/theme.list = (len=%d, %v), want 3", len(themes), err)
	}
	var cur theme.ResolvedTheme
	if err := client.Call(context.Background(), protocol.MethodThemeCurrent, nil, &cur); err != nil || cur.ID != "kage" {
		t.Fatalf("v1/theme.current = (%+v, %v)", cur, err)
	}
	var st anim.StatusReport
	if err := client.Call(context.Background(), protocol.MethodAnimStatus, nil, &st); err != nil || st.Resolution.EffectiveEngine != anim.EngineNative {
		t.Fatalf("v1/anim.status = (%+v, %v)", st, err)
	}
}

func assertCalendarRPCFullCRUDAndValidation(t *testing.T, client *ipc.Client) {
	t.Helper()
	var vaults struct {
		Active calendar.Vault   `json:"active"`
		Vaults []calendar.Vault `json:"vaults"`
	}
	if err := client.Call(context.Background(), protocol.MethodCalendarVaults, nil, &vaults); err != nil || vaults.Active.Name != "Local" {
		t.Fatalf("v1/calendar.vaults = (%+v, %v)", vaults, err)
	}

	var added calendar.DayItem
	if err := client.Call(context.Background(), protocol.MethodCalendarAdd, map[string]any{
		"day": "2026-12-15", "title": "Review PR", "time": "11:00",
	}, &added); err != nil {
		t.Fatalf("v1/calendar.add: %v", err)
	}

	assertCalendarRPCInvalidParams(t, client)
	assertCalendarRPCRefusesAStaleLine(t, client, added)
	assertCalendarRPCToggleReadDelete(t, client, added.LineIdx)
}

func assertCalendarRPCInvalidParams(t *testing.T, client *ipc.Client) {
	t.Helper()
	// Missing line_idx must return -32602 InvalidParams rather than deleting line 0.
	assertRPCErrorCode(t, client.Call(context.Background(), protocol.MethodCalendarDelete, map[string]any{"day": "2026-12-15"}, nil), protocol.CodeInvalidParams)
	assertRPCErrorCode(t, client.Call(context.Background(), protocol.MethodCalendarToggle, map[string]any{"day": "2026-12-15"}, nil), protocol.CodeInvalidParams)
	// Partially zero month ({year:2026, month:0}) must error instead of substituting the current month.
	assertRPCErrorCode(t, client.Call(context.Background(), protocol.MethodCalendarMonth, map[string]any{"year": 2026, "month": 0}, nil), protocol.CodeInvalidParams)
}

// The line a client was shown guards its request; a request without one, from a
// client written for the earlier contract, is checked by number alone.
func assertCalendarRPCRefusesAStaleLine(t *testing.T, client *ipc.Client, added calendar.DayItem) {
	t.Helper()
	if added.Line != "- [ ] 11:00 Review PR" {
		t.Fatalf("added.Line = %q", added.Line)
	}
	stale := map[string]any{"day": "2026-12-15", "line_idx": added.LineIdx, "line": "- [ ] 10:00 Standup"}
	assertRPCErrorCode(t, client.Call(context.Background(), protocol.MethodCalendarDelete, stale, nil), protocol.CodeValidationFailed)
	assertRPCErrorCode(t, client.Call(context.Background(), protocol.MethodCalendarToggle, stale, nil), protocol.CodeValidationFailed)

	seen := map[string]any{"day": "2026-12-15", "line_idx": added.LineIdx, "line": added.Line}
	var toggled calendar.DayItem
	if err := client.Call(context.Background(), protocol.MethodCalendarToggle, seen, &toggled); err != nil || !toggled.Done {
		t.Fatalf("toggle of the line shown = (%+v, %v)", toggled, err)
	}
	seen["line"] = toggled.Line
	if err := client.Call(context.Background(), protocol.MethodCalendarToggle, seen, &toggled); err != nil || toggled.Done {
		t.Fatalf("toggle back = (%+v, %v)", toggled, err)
	}
}

func assertCalendarRPCToggleReadDelete(t *testing.T, client *ipc.Client, lineIdx int) {
	t.Helper()
	var toggled calendar.DayItem
	if err := client.Call(context.Background(), protocol.MethodCalendarToggle, map[string]any{
		"day": "2026-12-15", "line_idx": lineIdx,
	}, &toggled); err != nil || !toggled.Done {
		t.Fatalf("v1/calendar.toggle = (%+v, %v)", toggled, err)
	}
	var dayRes struct {
		Day   string             `json:"day"`
		Items []calendar.DayItem `json:"items"`
	}
	if err := client.Call(context.Background(), protocol.MethodCalendarDay, map[string]any{"day": "2026-12-15"}, &dayRes); err != nil || len(dayRes.Items) != 1 {
		t.Fatalf("v1/calendar.day = (%+v, %v)", dayRes, err)
	}
	var monthRes struct {
		Markers map[int]calendar.DayMarker `json:"markers"`
	}
	if err := client.Call(context.Background(), protocol.MethodCalendarMonth, map[string]any{"year": 2026, "month": 12}, &monthRes); err != nil || monthRes.Markers[15].Events != 1 {
		t.Fatalf("v1/calendar.month = (%+v, %v)", monthRes, err)
	}
	var delRes struct {
		Deleted bool `json:"deleted"`
	}
	if err := client.Call(context.Background(), protocol.MethodCalendarDelete, map[string]any{
		"day": "2026-12-15", "line_idx": lineIdx,
	}, &delRes); err != nil || !delRes.Deleted {
		t.Fatalf("v1/calendar.delete = (%+v, %v)", delRes, err)
	}
}

func assertPomodoroRPCAllActions(t *testing.T, client *ipc.Client) {
	t.Helper()
	var st calendar.PomodoroState
	if err := client.Call(context.Background(), protocol.MethodPomodoroPreset, map[string]any{"focus_min": 45, "break_min": 15}, &st); err != nil || st.FocusMin != 45 {
		t.Fatalf("v1/pomodoro.preset = (%+v, %v)", st, err)
	}
	if err := client.Call(context.Background(), protocol.MethodPomodoroSkip, nil, &st); err != nil || st.Phase != "break" {
		t.Fatalf("v1/pomodoro.skip = (%+v, %v)", st, err)
	}
	if err := client.Call(context.Background(), protocol.MethodPomodoroStatus, nil, &st); err != nil || st.Phase != "break" {
		t.Fatalf("v1/pomodoro.status = (%+v, %v)", st, err)
	}
}

func TestDaemonConcurrentThemeSwitchAndSetVaultWatcherReset(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	seedObsidianVaultPair(t, tmp)

	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()

	// Concurrent v1/theme.switch calls serialize via themeMu without races under -race.
	var wg sync.WaitGroup
	errCh := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := ipc.Dial(context.Background(), sockPath)
			if err != nil {
				errCh <- err
				return
			}
			defer func() { _ = c.Close() }()
			if err := c.Call(context.Background(), protocol.MethodThemeSwitch, map[string]any{
				"target": "next", "no_notify": true,
			}, nil); err != nil {
				errCh <- err
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent v1/theme.switch failed: %v", err)
	}

	// Switching the active vault via v1/calendar.set_vault restarts the watcher cleanly.
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = client.Close() }()
	var v calendar.Vault
	if err := client.Call(context.Background(), protocol.MethodCalendarSetVault, map[string]any{"name": "vault-two"}, &v); err != nil || v.Name != "vault-two" {
		t.Fatalf("v1/calendar.set_vault = (%+v, %v)", v, err)
	}
}

func seedObsidianVaultPair(t *testing.T, home string) {
	t.Helper()
	v1 := filepath.Join(home, "vault-one")
	v2 := filepath.Join(home, "vault-two")
	for _, vp := range []string{v1, v2} {
		if err := os.MkdirAll(filepath.Join(vp, ".obsidian"), 0o750); err != nil {
			t.Fatalf("mkdir %s: %v", vp, err)
		}
	}
	obsDir := filepath.Join(home, "config", "obsidian")
	if err := os.MkdirAll(obsDir, 0o750); err != nil {
		t.Fatalf("mkdir obsDir: %v", err)
	}
	raw, _ := json.Marshal(map[string]any{
		"vaults": map[string]any{
			"1": map[string]any{"path": v1, "open": true},
			"2": map[string]any{"path": v2, "open": false},
		},
	})
	if err := os.WriteFile(filepath.Join(obsDir, "obsidian.json"), raw, 0o600); err != nil {
		t.Fatalf("write obsidian.json: %v", err)
	}
}

func assertRPCErrorCode(t *testing.T, err error, wantCode int) {
	t.Helper()
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != wantCode {
		t.Errorf("err = %v, want RPCError code %d", err, wantCode)
	}
}

func waitForWatchedFileEvent(t *testing.T, sub *ipc.Subscription, wantPath string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			t.Fatalf("wait calendar file_changed for %s: %v", wantPath, err)
		}
		if ev.Topic != protocol.TopicCalendar || ev.Type != "file_changed" {
			continue
		}
		var payload struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(ev.Data, &payload); err != nil {
			t.Fatalf("decode file_changed payload: %v", err)
		}
		if strings.HasPrefix(filepath.Base(payload.Path), ".") {
			t.Fatalf("watcher leaked hidden/temp file event: %q", payload.Path)
		}
		if payload.Path == wantPath {
			return
		}
	}
}
