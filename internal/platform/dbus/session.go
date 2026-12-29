package dbus

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrDisconnected is a call on a connection whose bus has gone.
var ErrDisconnected = errors.New("session dbus connection lost")

// SessionClient returns a client of the session bus for a program that outlives
// it: kaikid may start before the bus, and the bus may restart. It connects at
// the first call and again after the connection was lost; until then a call
// fails with ErrUnavailable.
func SessionClient() *Client {
	return NewReconnectingClient(func() (Conn, error) {
		c, err := ConnectSession()
		if err != nil {
			return nil, err
		}
		return c.conn, nil
	})
}

// NewReconnectingClient is SessionClient over any transport. A transport says
// that its connection is lost with ErrDisconnected.
func NewReconnectingClient(connect func() (Conn, error)) *Client {
	return NewClient(&reconnectingConn{connect: connect})
}

type reconnectingConn struct {
	connect func() (Conn, error)

	mu     sync.Mutex
	conn   Conn // nil until the first call and after a loss
	closed bool
}

func (r *reconnectingConn) CallWithContext(ctx context.Context, dest, path, method string, args ...any) ([]any, error) {
	conn, err := r.current()
	if err != nil {
		return nil, err
	}
	body, err := conn.CallWithContext(ctx, dest, path, method, args...)
	if !errors.Is(err, ErrDisconnected) {
		return body, err
	}
	r.drop(conn)
	if conn, err = r.current(); err != nil {
		return nil, err
	}
	return conn.CallWithContext(ctx, dest, path, method, args...)
}

func (r *reconnectingConn) current() (Conn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, fmt.Errorf("%w: closed", ErrUnavailable)
	}
	if r.conn == nil {
		conn, err := r.connect()
		if err != nil {
			return nil, err
		}
		r.conn = conn
	}
	return r.conn, nil
}

// drop forgets a lost connection, unless another call has replaced it already.
func (r *reconnectingConn) drop(lost Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == lost {
		_ = lost.Close()
		r.conn = nil
	}
}

func (r *reconnectingConn) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.conn == nil {
		return nil
	}
	conn := r.conn
	r.conn = nil
	return conn.Close()
}
