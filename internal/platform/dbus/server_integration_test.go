//go:build integration

package dbus_test

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	godbus "github.com/godbus/dbus/v5"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// privateBus starts a session dbus-daemon of the test's own, so the real
// desktop's notification daemon is never touched.
func privateBus(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon not installed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "dbus-daemon", "--session", "--nofork", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
	})
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("read bus address: %v", err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(addr))
}

type busHandler struct {
	mu     sync.Mutex
	next   uint32
	got    []dbus.NotifyRequest
	closed []uint32
}

func (h *busHandler) Notify(req dbus.NotifyRequest) uint32 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.next++
	h.got = append(h.got, req)
	return h.next
}

func (h *busHandler) CloseNotification(id uint32) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = append(h.closed, id)
	return true
}

func TestIntegrationNotifyServerOnAPrivateBus(t *testing.T) {
	privateBus(t)
	h := &busHandler{}
	srv, err := dbus.ConnectNotifyServer(h, t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srv.Close() }()
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	second, err := dbus.ConnectNotifyServer(h, t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Start(); !errors.Is(err, dbus.ErrNameTaken) {
		t.Errorf("second server Start = %v, want ErrNameTaken", err)
	}
	_ = second.Close()

	client, err := godbus.SessionBusPrivate()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if err := client.Auth(nil); err != nil {
		t.Fatal(err)
	}
	if err := client.Hello(); err != nil {
		t.Fatal(err)
	}
	if err := client.AddMatchSignal(godbus.WithMatchInterface("org.freedesktop.Notifications")); err != nil {
		t.Fatal(err)
	}
	signals := make(chan *godbus.Signal, 8)
	client.Signal(signals)

	obj := client.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	var id uint32
	hints := map[string]godbus.Variant{"urgency": godbus.MakeVariant(byte(2)), "desktop-entry": godbus.MakeVariant("firefox")}
	err = obj.Call("org.freedesktop.Notifications.Notify", 0, "Firefox", uint32(0), "firefox", "Done", "report.pdf",
		[]string{"default", "Open"}, hints, int32(-1)).Store(&id)
	if err != nil || id != 1 {
		t.Fatalf("Notify = %d, %v", id, err)
	}
	h.mu.Lock()
	req := h.got[0]
	h.mu.Unlock()
	if req.Summary != "Done" || req.Urgency != 2 || req.DesktopEntry != "firefox" || len(req.Actions) != 1 {
		t.Errorf("request = %+v", req)
	}

	var caps []string
	if err := obj.Call("org.freedesktop.Notifications.GetCapabilities", 0).Store(&caps); err != nil || len(caps) == 0 {
		t.Errorf("GetCapabilities = %v, %v", caps, err)
	}
	var name, vendor, version, spec string
	if err := obj.Call("org.freedesktop.Notifications.GetServerInformation", 0).Store(&name, &vendor, &version, &spec); err != nil || name != "KaikiDE" || spec != "1.2" {
		t.Errorf("GetServerInformation = %s %s %s %s, %v", name, vendor, version, spec, err)
	}
	if call := obj.Call("org.freedesktop.Notifications.CloseNotification", 0, id); call.Err != nil {
		t.Fatal(call.Err)
	}
	h.mu.Lock()
	closed := append([]uint32(nil), h.closed...)
	h.mu.Unlock()
	if len(closed) != 1 || closed[0] != id {
		t.Errorf("closed = %v, want [%d]", closed, id)
	}

	srv.Closed(id, 3)
	srv.ActionInvoked(id, "default")
	srv.Replied(id, "hi")
	want := []string{"NotificationClosed", "ActionInvoked", "NotificationReplied"}
	for _, w := range want {
		select {
		case sig := <-signals:
			if !strings.HasSuffix(sig.Name, "."+w) || sig.Body[0].(uint32) != id {
				t.Errorf("signal = %s %v, want %s for %d", sig.Name, sig.Body, w, id)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no %s signal", w)
		}
	}
}
