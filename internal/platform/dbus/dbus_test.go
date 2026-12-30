package dbus_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	godbus "github.com/godbus/dbus/v5"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

var errBusDown = errors.New("bus disconnected")

type recordedCall struct {
	dest   string
	path   string
	method string
	args   []any
}

type fakeConn struct {
	calls  []recordedCall
	reply  []any
	err    error
	closed bool
}

func (f *fakeConn) CallWithContext(_ context.Context, dest, path, method string, args ...any) ([]any, error) {
	f.calls = append(f.calls, recordedCall{dest: dest, path: path, method: method, args: args})
	if f.err != nil {
		return nil, f.err
	}
	return f.reply, nil
}

func (f *fakeConn) Close() error {
	f.closed = true
	return nil
}

func TestNotifyEncodesFullFreedesktopSpecPayload(t *testing.T) {
	t.Parallel()

	fc := &fakeConn{reply: []any{uint32(42)}}
	client := dbus.NewClient(fc)

	id, err := client.Notify(context.Background(), dbus.Notification{
		Summary:    "Focus complete",
		Body:       "Time for a 5 min break",
		Icon:       "alarm-symbolic",
		ReplacesID: 7,
		Urgency:    dbus.ParseUrgency("critical"),
	})
	if err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if id != 42 || len(fc.calls) != 1 {
		t.Fatalf("Notify id=%d calls=%d, want 42 and 1", id, len(fc.calls))
	}
	assertNotifyCall(t, fc.calls[0], byte(2))
	if err := client.Close(); err != nil || !fc.closed {
		t.Errorf("Close = (%v, closed=%t)", err, fc.closed)
	}
}

func TestNotifyUrgencyMappingAndClamping(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		urg  dbus.Urgency
		want byte
	}{
		{"low", dbus.ParseUrgency("low"), 0},
		{"normal default", dbus.ParseUrgency("other"), 1},
		{"critical", dbus.ParseUrgency("critical"), 2},
		{"out of range clamped to normal", dbus.Urgency(99), 1},
	} {
		fc := &fakeConn{reply: []any{uint32(1)}}
		if _, err := dbus.NewClient(fc).Notify(context.Background(), dbus.Notification{
			Summary: "s",
			Urgency: tc.urg,
		}); err != nil {
			t.Fatalf("%s Notify: %v", tc.name, err)
		}
		hints, ok := fc.calls[0].args[6].(map[string]godbus.Variant)
		if !ok || hints["urgency"].Value() != tc.want {
			t.Errorf("%s hints = %#v, want urgency byte(%d)", tc.name, fc.calls[0].args[6], tc.want)
		}
	}
}

// A caller that plays its own sound asks the daemon for none; otherwise the
// hint is not sent at all.
func TestNotifySuppressSoundHint(t *testing.T) {
	t.Parallel()
	for _, suppress := range []bool{true, false} {
		fc := &fakeConn{reply: []any{uint32(1)}}
		if _, err := dbus.NewClient(fc).Notify(context.Background(), dbus.Notification{Summary: "s", SuppressSound: suppress}); err != nil {
			t.Fatal(err)
		}
		hints, _ := fc.calls[0].args[6].(map[string]godbus.Variant)
		v, sent := hints["suppress-sound"]
		if sent != suppress || (sent && v.Value() != true) {
			t.Errorf("SuppressSound %t: hints = %#v", suppress, hints)
		}
	}
}

func assertNotifyCall(t *testing.T, c recordedCall, wantUrgency byte) {
	t.Helper()
	if c.dest != "org.freedesktop.Notifications" || c.path != "/org/freedesktop/Notifications" || c.method != "org.freedesktop.Notifications.Notify" {
		t.Errorf("unexpected target: %+v", c)
	}
	if len(c.args) != 8 {
		t.Fatalf("args len = %d, want 8", len(c.args))
	}
	assertNotifyScalars(t, c.args)
	assertNotifyHintsAndActions(t, c.args, wantUrgency)
}

func assertNotifyScalars(t *testing.T, args []any) {
	t.Helper()
	want := []struct {
		idx int
		val any
	}{
		{0, "kaiki"},
		{1, uint32(7)},
		{2, "alarm-symbolic"},
		{3, "Focus complete"},
		{4, "Time for a 5 min break"},
		{7, int32(-1)},
	}
	for _, w := range want {
		if args[w.idx] != w.val {
			t.Errorf("args[%d] = %#v, want %#v", w.idx, args[w.idx], w.val)
		}
	}
}

func assertNotifyHintsAndActions(t *testing.T, args []any, wantUrgency byte) {
	t.Helper()
	actions, okAct := args[5].([]string)
	hints, okHints := args[6].(map[string]godbus.Variant)
	if !okAct || len(actions) != 0 {
		t.Errorf("actions = %#v, want empty []string", args[5])
	}
	if !okHints || hints["urgency"].Value() != wantUrgency {
		t.Errorf("hints = %#v, want urgency byte(%d)", args[6], wantUrgency)
	}
}

func TestNotifyErrorHandling(t *testing.T) {
	t.Parallel()
	badType := dbus.NewClient(&fakeConn{reply: []any{"not-uint32"}})
	if _, err := badType.Notify(context.Background(), dbus.Notification{Summary: "x"}); !errors.Is(err, dbus.ErrProtocol) {
		t.Errorf("bad reply type err = %v, want ErrProtocol", err)
	}
	broken := dbus.NewClient(&fakeConn{err: errBusDown})
	if _, err := broken.Notify(context.Background(), dbus.Notification{Summary: "x"}); !errors.Is(err, errBusDown) {
		t.Errorf("broken bus err = %v, want errBusDown", err)
	}
	var nilClient *dbus.Client
	if _, err := nilClient.Notify(context.Background(), dbus.Notification{}); !errors.Is(err, dbus.ErrUnavailable) {
		t.Errorf("nil client err = %v, want ErrUnavailable", err)
	}
}

type ownerConn struct {
	owned bool
	calls []string
}

func (c *ownerConn) CallWithContext(_ context.Context, _, _, method string, _ ...any) ([]any, error) {
	c.calls = append(c.calls, method)
	if strings.HasSuffix(method, "NameHasOwner") {
		return []any{c.owned}, nil
	}
	return []any{"mako", "emersion", "1.10", "1.2"}, nil
}

func (*ownerConn) Close() error { return nil }

// A call to a name nobody holds would start a program the bus can activate.
func TestNotificationServerNamesTheOwnerAndStartsNobody(t *testing.T) {
	t.Parallel()
	conn := &ownerConn{owned: true}
	if name, err := dbus.NewClient(conn).NotificationServer(context.Background()); err != nil || name != "mako" {
		t.Errorf("owned: %q, %v", name, err)
	}
	conn = &ownerConn{}
	if name, err := dbus.NewClient(conn).NotificationServer(context.Background()); err != nil || name != "" || len(conn.calls) != 1 {
		t.Errorf("free: %q, %v, calls %v", name, err, conn.calls)
	}
}
