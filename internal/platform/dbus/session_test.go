package dbus_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// busConn is one connection to a bus that can go away.
type busConn struct {
	lost   bool
	calls  int
	closed int
}

func (c *busConn) CallWithContext(context.Context, string, string, string, ...any) ([]any, error) {
	if c.lost {
		return nil, fmt.Errorf("%w: EOF", dbus.ErrDisconnected)
	}
	c.calls++
	return []any{uint32(7)}, nil
}

func (c *busConn) Close() error { c.closed++; return nil }

func TestReconnectingClientFollowsTheBus(t *testing.T) {
	t.Parallel()
	var conns []*busConn
	up := false
	client := dbus.NewReconnectingClient(func() (dbus.Conn, error) {
		if !up {
			return nil, dbus.ErrUnavailable
		}
		conns = append(conns, &busConn{})
		return conns[len(conns)-1], nil
	})
	send := func() error {
		_, err := client.Notify(context.Background(), dbus.Notification{Summary: "Standup"})
		return err
	}

	if err := send(); !errors.Is(err, dbus.ErrUnavailable) {
		t.Fatalf("without a bus: %v, want ErrUnavailable", err)
	}
	up = true
	for range 2 {
		if err := send(); err != nil {
			t.Fatalf("once the bus is there: %v", err)
		}
	}
	if len(conns) != 1 || conns[0].calls != 2 {
		t.Fatalf("%d connections, want one for both calls", len(conns))
	}

	conns[0].lost = true
	if err := send(); err != nil {
		t.Fatalf("after the bus restarted: %v", err)
	}
	if len(conns) != 2 || conns[1].calls != 1 || conns[0].closed != 1 {
		t.Errorf("connections = %+v, want the lost one closed and a new one used", conns)
	}

	if err := client.Close(); err != nil || conns[1].closed != 1 {
		t.Errorf("Close = %v, closed %d times", err, conns[1].closed)
	}
	if err := send(); !errors.Is(err, dbus.ErrUnavailable) || len(conns) != 2 {
		t.Errorf("after Close: %v with %d connections, want no new one", err, len(conns))
	}
}
