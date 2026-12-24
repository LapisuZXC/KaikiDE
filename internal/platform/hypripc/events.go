package hypripc

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"
)

const (
	eventSocketName = ".socket2.sock"
	layoutEvent     = "activelayout"
	configEvent     = "configreloaded"
)

// WatchLayouts calls changed when a keyboard switches its layout or the config,
// which lists the layouts, is reloaded. It returns nil when ctx ends and
// ErrUnavailable when Hyprland's event socket cannot be read (any more).
func (c *Client) WatchLayouts(ctx context.Context, changed func()) error {
	dialCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(dialCtx, "unix", filepath.Join(filepath.Dir(c.socketPath), eventSocketName))
	if err != nil {
		return fmt.Errorf("%w: dial the event socket: %w", ErrUnavailable, err)
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })()

	// A switch between dialing and the first read must not be missed.
	changed()
	lines := bufio.NewReader(conn)
	for {
		line, err := lines.ReadString('\n')
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: read the event socket: %w", ErrUnavailable, err)
		}
		if name, _, _ := strings.Cut(line, ">>"); name == layoutEvent || name == configEvent {
			changed()
		}
	}
}
