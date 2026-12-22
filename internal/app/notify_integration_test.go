//go:build integration

package app_test

import (
	"bufio"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// startPrivateBus runs a session dbus-daemon of the test's own and points
// DBUS_SESSION_BUS_ADDRESS at it, after the isolated environment set it to
// nowhere.
func startPrivateBus(t *testing.T) {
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

// kaikid is the notification daemon: a sender's Notify lands in its state.
func TestIntegrationKaikidOwnsNotifications(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	startPrivateBus(t)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()

	sender, err := dbus.ConnectSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sender.Close() }()

	// kaikid takes the name in the background; a sender may arrive first.
	var id uint32
	deadline := time.Now().Add(5 * time.Second)
	for {
		id, err = sender.Notify(context.Background(), dbus.Notification{AppName: "Firefox", Summary: "Done", Body: "report.pdf", Urgency: dbus.UrgencyCritical})
		if err == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil || id == 0 {
		t.Fatalf("Notify to kaikid = %d, %v", id, err)
	}

	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	var st notify.State
	if err := client.Call(context.Background(), protocol.MethodNotifyState, nil, &st); err != nil {
		t.Fatal(err)
	}
	if len(st.History) != 1 || st.History[0].ID != id || st.History[0].Summary != "Done" || st.History[0].Urgency != notify.UrgencyCritical || !st.CriticalUnread {
		t.Fatalf("state = %+v, want the notification kaikid received", st)
	}
	if err := client.Call(context.Background(), protocol.MethodNotifyDismiss, map[string]any{"ids": []uint32{id}}, nil); err != nil {
		t.Errorf("dismiss = %v", err)
	}
	st = notify.State{}
	if err := client.Call(context.Background(), protocol.MethodNotifyState, nil, &st); err != nil || len(st.History) != 0 {
		t.Errorf("after dismiss = %+v, %v", st, err)
	}
}
