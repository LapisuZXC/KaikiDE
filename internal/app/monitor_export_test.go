//go:build monitor

package app

import (
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

// MetricsAfter returns the metrics once span was recorded; the metrics socket
// must be set in the environment.
func MetricsAfter(span trace.Span) string {
	m := newDaemonMetrics(&daemonRuntime{srv: ipc.NewServer("")})
	m.record(span)
	var b strings.Builder
	_ = m.reg.WriteText(&b)
	return b.String()
}
