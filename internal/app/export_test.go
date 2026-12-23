package app

import (
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// IncomingFromRequest exposes the D-Bus request mapping to the tests: the
// session bus it normally arrives on is not available to them.
func IncomingFromRequest(req dbus.NotifyRequest) notify.Incoming {
	return incomingFromRequest(req)
}
