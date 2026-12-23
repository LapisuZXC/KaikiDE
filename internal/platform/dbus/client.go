// Package dbus isolates godbus/dbus/v5: the session bus for notifications, SwayNC DND and the fcitx5 controller, and the system bus for UPower and logind.
package dbus

import (
	"context"
	"errors"
	"fmt"
	"strings"

	godbus "github.com/godbus/dbus/v5"
)

const (
	notifyDest   = "org.freedesktop.Notifications"
	notifyPath   = "/org/freedesktop/Notifications"
	notifyMethod = "org.freedesktop.Notifications.Notify"

	swayncDest   = "org.erikreider.swaync.cc"
	swayncPath   = "/org/erikreider/swaync/cc"
	swayncGetDND = "org.erikreider.swaync.cc.GetDnd"
	swayncSetDND = "org.erikreider.swaync.cc.SetDnd"
)

// Sentinel errors for the D-Bus adapter.
var (
	ErrUnavailable = errors.New("session dbus unavailable")
	ErrProtocol    = errors.New("unexpected dbus response")
)

// Urgency sets the freedesktop.org notification urgency level (0=low, 1=normal, 2=critical).
type Urgency byte

// Standard freedesktop.org urgency levels.
const (
	UrgencyLow      Urgency = 0
	UrgencyNormal   Urgency = 1
	UrgencyCritical Urgency = 2
)

// ParseUrgency converts a string urgency label into a freedesktop.org Urgency.
func ParseUrgency(raw string) Urgency {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "low":
		return UrgencyLow
	case "critical":
		return UrgencyCritical
	default:
		return UrgencyNormal
	}
}

// Notification describes a desktop alert for `org.freedesktop.Notifications.Notify`.
// When ExpireTimeoutMS == 0, -1 is sent to use the notification server's default timeout.
type Notification struct {
	AppName         string
	Summary         string
	Body            string
	Urgency         Urgency
	Icon            string
	ReplacesID      uint32
	ExpireTimeoutMS int32
	// SuppressSound asks the notification daemon for no sound: the caller
	// plays its own.
	SuppressSound bool
}

// Conn is a narrow session D-Bus transport seam for testing without a live dbus-daemon.
type Conn interface {
	CallWithContext(ctx context.Context, dest, path, method string, args ...any) ([]any, error)
	Close() error
}

// Client sends notifications and manages SwayNC DND over session D-Bus.
type Client struct {
	conn Conn
}

// ConnectSession connects to the current user's session D-Bus.
func ConnectSession() (*Client, error) {
	c, err := godbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return NewClient(godbusConn{conn: c}), nil
}

// NewClient wraps a Conn transport adapter (used in production and unit tests).
func NewClient(conn Conn) *Client {
	return &Client{conn: conn}
}

// Close closes the underlying D-Bus connection.
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

// Notify sends a notification via `org.freedesktop.Notifications.Notify` without fork/exec.
func (c *Client) Notify(ctx context.Context, n Notification) (uint32, error) {
	if c == nil || c.conn == nil {
		return 0, ErrUnavailable
	}
	appName := n.AppName
	if appName == "" {
		appName = "kaiki"
	}
	timeout := n.ExpireTimeoutMS
	if timeout == 0 {
		timeout = -1
	}
	urg := n.Urgency
	if urg > UrgencyCritical {
		urg = UrgencyNormal
	}
	hints := map[string]godbus.Variant{
		"urgency": godbus.MakeVariant(byte(urg)),
	}
	if n.SuppressSound {
		hints["suppress-sound"] = godbus.MakeVariant(true)
	}

	body, err := c.conn.CallWithContext(
		ctx, notifyDest, notifyPath, notifyMethod,
		appName, n.ReplacesID, n.Icon, n.Summary, n.Body, []string{}, hints, timeout,
	)
	if err != nil {
		return 0, fmt.Errorf("dbus notify: %w", err)
	}
	if len(body) == 0 {
		return 0, fmt.Errorf("%w: empty notify reply", ErrProtocol)
	}
	id, ok := body[0].(uint32)
	if !ok {
		return 0, fmt.Errorf("%w: notify reply type %T, want uint32", ErrProtocol, body[0])
	}
	return id, nil
}

// GetDND returns the current SwayNC Do Not Disturb state.
func (c *Client) GetDND(ctx context.Context) (bool, error) {
	if c == nil || c.conn == nil {
		return false, ErrUnavailable
	}
	body, err := c.conn.CallWithContext(ctx, swayncDest, swayncPath, swayncGetDND)
	if err != nil {
		return false, fmt.Errorf("swaync get dnd: %w", err)
	}
	if len(body) == 0 {
		return false, fmt.Errorf("%w: empty GetDnd reply", ErrProtocol)
	}
	dnd, ok := body[0].(bool)
	if !ok {
		return false, fmt.Errorf("%w: GetDnd reply type %T, want bool", ErrProtocol, body[0])
	}
	return dnd, nil
}

// SetDND enables or disables SwayNC Do Not Disturb.
func (c *Client) SetDND(ctx context.Context, enabled bool) error {
	if c == nil || c.conn == nil {
		return ErrUnavailable
	}
	if _, err := c.conn.CallWithContext(ctx, swayncDest, swayncPath, swayncSetDND, enabled); err != nil {
		return fmt.Errorf("swaync set dnd: %w", err)
	}
	return nil
}

type godbusConn struct {
	conn *godbus.Conn
}

func (g godbusConn) CallWithContext(ctx context.Context, dest, path, method string, args ...any) ([]any, error) {
	obj := g.conn.Object(dest, godbus.ObjectPath(path))
	call := obj.CallWithContext(ctx, method, 0, args...)
	if call.Err != nil {
		return nil, call.Err
	}
	return call.Body, nil
}

func (g godbusConn) Close() error {
	return g.conn.Close()
}
