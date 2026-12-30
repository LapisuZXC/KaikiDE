//go:build integration

package dbus_test

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// startBusAt runs a session bus of the test's own at a fixed address, so that
// it can come back where a client looks for it.
func startBusAt(t *testing.T, path string) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "dbus-daemon", "--session", "--nofork", "--address=unix:path="+path) //nolint:gosec // G204: a path of the test's own
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	stop = func() { cancel(); _ = cmd.Wait(); _ = os.Remove(path) }
	t.Cleanup(stop)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var d net.Dialer
		if c, err := d.DialContext(ctx, "unix", path); err == nil {
			_ = c.Close()
			return stop
		}
		if time.Now().After(deadline) {
			t.Fatal("dbus-daemon did not start")
		}
	}
}

// Nobody shows notifications on this bus. Its own answer to that proves that
// the call got through.
func TestIntegrationSessionClientFollowsARealBus(t *testing.T) {
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon not installed")
	}
	path := filepath.Join(t.TempDir(), "bus")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+path)
	client := dbus.SessionClient()
	defer func() { _ = client.Close() }()
	reached := func() (bool, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, err := client.Notify(ctx, dbus.Notification{Summary: "Standup"})
		return err != nil && !errors.Is(err, dbus.ErrUnavailable) && !errors.Is(err, dbus.ErrDisconnected) && ctx.Err() == nil, err
	}

	if ok, err := reached(); ok || !errors.Is(err, dbus.ErrUnavailable) {
		t.Fatalf("before the bus starts: %v, want ErrUnavailable", err)
	}
	stop := startBusAt(t, path)
	if ok, err := reached(); !ok {
		t.Fatalf("the bus has started: %v", err)
	}
	stop()
	if ok, err := reached(); ok || !errors.Is(err, dbus.ErrUnavailable) {
		t.Fatalf("the bus is gone: %v, want ErrUnavailable", err)
	}
	stop = startBusAt(t, path)
	if ok, err := reached(); !ok {
		t.Fatalf("the bus is back: %v", err)
	}
	// Gone and back between two calls: the client still holds the old connection.
	stop()
	startBusAt(t, path)
	if ok, err := reached(); !ok {
		t.Fatalf("the bus restarted between two calls: %v", err)
	}
}
