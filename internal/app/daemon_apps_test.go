package app_test

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// startAppsFakeHypr answers the queries the apps hub makes and records the
// dispatches it sends.
func startAppsFakeHypr(t *testing.T, runDir string) func() []string {
	t.Helper()
	dir := filepath.Join(runDir, "hypr", "apps-sig")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", filepath.Join(dir, ".socket.sock"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var sent []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				raw, _ := io.ReadAll(c)
				cmd := string(raw)
				switch cmd {
				case "j/clients":
					_, _ = io.WriteString(c, `[{"address":"0xa1","workspace":{"id":2,"name":"2"},"class":"firefox","title":"Wiki"},{"address":"0xb2","workspace":{"id":3,"name":"3"},"class":"org.quickshell","title":"panel"}]`)
				case "j/activeworkspace":
					_, _ = io.WriteString(c, `{"id":2,"name":"2"}`)
				default:
					mu.Lock()
					sent = append(sent, cmd)
					mu.Unlock()
					_, _ = io.WriteString(c, "ok")
				}
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "apps-sig")
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), sent...)
	}
}

func TestDaemonAppsWindowsFocusClose(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	sent := startAppsFakeHypr(t, filepath.Dir(sockPath))
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	ctx := context.Background()

	var snap struct {
		Active     int `json:"active"`
		Count      int `json:"count"`
		Workspaces []struct {
			ID      int `json:"id"`
			Windows []struct {
				Address string `json:"address"`
			} `json:"windows"`
		} `json:"workspaces"`
	}
	if err := c.Call(ctx, protocol.MethodAppsWindows, nil, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Active != 2 || snap.Count != 1 || len(snap.Workspaces) != 10 || len(snap.Workspaces[1].Windows) != 1 {
		t.Fatalf("windows = %+v", snap)
	}
	if err := c.Call(ctx, protocol.MethodAppsFocus, map[string]string{"address": "0xa1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, protocol.MethodAppsClose, map[string]string{"address": "0xa1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, protocol.MethodAppsSwitch, map[string]int{"id": 5}, nil); err != nil {
		t.Fatal(err)
	}
	// The shell's own panel is not an app: the socket cannot close it.
	var rpcErr *protocol.RPCError
	if err := c.Call(ctx, protocol.MethodAppsClose, map[string]string{"address": "0xb2"}, nil); !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeNotFound {
		t.Errorf("close panel = %v, want not found", err)
	}
	got := strings.Join(sent(), "\n")
	for _, want := range []string{`hl.dsp.focus({ window = "address:0xa1" })`, `hl.dsp.window.close({ window = "address:0xa1" })`, "hl.dsp.focus({ workspace = 5 })"} {
		if !strings.Contains(got, want) {
			t.Errorf("dispatches %q lack %q", got, want)
		}
	}
	if strings.Contains(got, "0xb2") {
		t.Errorf("dispatched to the panel: %q", got)
	}
}

// Without Hyprland the apps RPCs say it is unavailable instead of failing
// as an internal error, so the hub can tell the user why windows are missing.
func TestDaemonAppsWithoutHyprland(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	for method, params := range map[string]any{
		protocol.MethodAppsWindows: nil,
		protocol.MethodAppsFocus:   map[string]string{"address": "0xa1"},
		protocol.MethodAppsSwitch:  map[string]int{"id": 1},
	} {
		var rpcErr *protocol.RPCError
		if err := c.Call(context.Background(), method, params, nil); !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeUnavailable {
			t.Errorf("%s = %v, want unavailable", method, err)
		}
	}
}
