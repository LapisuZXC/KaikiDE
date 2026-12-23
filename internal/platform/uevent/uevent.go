// Package uevent reads the kernel's device events from the kobject uevent
// netlink socket, which needs no privilege and no udev, and tells which of
// them are a USB device being plugged in or pulled.
package uevent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"syscall"
)

// Event is the part of a kernel uevent that names what happened to which
// device.
type Event struct {
	// Action is add, remove, change, bind, unbind, move, online or offline.
	Action string
	// DevPath is the device's path under /sys.
	DevPath   string
	Subsystem string
	// DevType is empty for subsystems that do not set one.
	DevType string
}

// Parse reads a kernel uevent datagram: "<action>@<devpath>", then
// NUL-terminated KEY=value pairs. udev's own broadcasts (a "libudev" magic
// and a binary header) and anything else are rejected.
func Parse(msg []byte) (Event, bool) {
	header, rest, ok := bytes.Cut(msg, []byte{0})
	if !ok || !bytes.Contains(header, []byte{'@'}) {
		return Event{}, false
	}
	var ev Event
	for field := range bytes.SplitSeq(rest, []byte{0}) {
		key, value, _ := bytes.Cut(field, []byte{'='})
		switch string(key) {
		case "ACTION":
			ev.Action = string(value)
		case "DEVPATH":
			ev.DevPath = string(value)
		case "SUBSYSTEM":
			ev.Subsystem = string(value)
		case "DEVTYPE":
			ev.DevType = string(value)
		}
	}
	if ev.Action == "" || ev.DevPath == "" {
		return Event{}, false
	}
	return ev, true
}

// Conn is the uevent socket, so the listener can be tested without netlink.
type Conn interface {
	// Receive blocks for the next datagram. The bytes are valid until the
	// next call. fromKernel is false for a datagram another process sent.
	Receive() (msg []byte, fromKernel bool, err error)
	// Close makes a blocked Receive return.
	Close() error
}

// Listen hands every kernel event to handle until ctx ends (nil) or a read
// fails for another reason than a full buffer. It closes conn either way.
func Listen(ctx context.Context, conn Conn, handle func(Event)) error {
	// Closing is what wakes a blocked Receive when ctx ends.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer func() {
		stop()
		_ = conn.Close()
	}()
	for {
		msg, fromKernel, err := conn.Receive()
		switch {
		case ctx.Err() != nil:
			return nil
		// The kernel dropped events because the buffer was full (a dock
		// with many devices). Those are lost; the socket still works.
		case errors.Is(err, syscall.ENOBUFS):
			continue
		case err != nil:
			return fmt.Errorf("uevent: receive: %w", err)
		// Any local process may send to the socket's port; only the
		// kernel is believed, so a device cannot be faked.
		case !fromKernel:
			continue
		}
		if ev, ok := Parse(msg); ok {
			handle(ev)
		}
	}
}
