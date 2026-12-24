//go:build monitor

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/metrics"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
	"github.com/LapisuZXC/KaikiDE/internal/trace/otlp"
)

const (
	// metricsSocketEnv names the Unix socket to serve metrics on; without it
	// a monitor build behaves like any other.
	metricsSocketEnv = "KAIKI_METRICS_SOCKET"
	// traceEndpointEnv is an OTLP/HTTP endpoint; without it no spans are sent.
	traceEndpointEnv = "KAIKI_TRACE_ENDPOINT"
)

var errRPC = errors.New("the RPC answered with an error")

// daemonMetrics is what kaikid measures about itself (ADR-0012).
type daemonMetrics struct {
	reg    *metrics.Registry
	sock   string
	rpc    *metrics.Family
	ops    *metrics.Family
	opErrs *metrics.Family
	spans  *otlp.Exporter // nil without a trace store
}

// newDaemonMetrics hooks the metrics into d; call it before the socket opens.
func newDaemonMetrics(d *daemonRuntime) *daemonMetrics {
	sock := os.Getenv(metricsSocketEnv)
	if sock == "" {
		return nil
	}
	reg := metrics.New()
	buckets := []float64{.00001, .000025, .00005, .0001, .00025, .0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 5}
	m := &daemonMetrics{
		reg: reg, sock: sock,
		rpc: reg.Histogram("kaikid_rpc_duration_seconds", "Time to answer one RPC.", buckets, "method"),
		ops: reg.Histogram("kaikid_operation_duration_seconds",
			"Time of one operation inside kaikid: a background job, a command, a Hyprland request, a theme target.", buckets, "kind", "name"),
		opErrs: reg.Counter("kaikid_operation_errors_total", "Operations that failed.", "kind", "name"),
	}
	if endpoint := os.Getenv(traceEndpointEnv); endpoint != "" {
		m.spans = otlp.New(endpoint, "kaikid", Version)
	}
	m.observeServer(d.srv)
	reg.Sampler(func() []metrics.Sample { return metrics.Process(d.startedAt) })
	reg.Sampler(metrics.Unit)
	reg.Sampler(metrics.NewDesktop("/proc", os.Getpid(), time.Now).Samples)
	reg.Sampler(func() []metrics.Sample {
		out := []metrics.Sample{{
			Name: "kaikid_ipc_connections", Help: "Open client connections.", Type: "gauge", Value: float64(d.srv.Connections()),
		}}
		if m.spans != nil {
			out = append(out, metrics.Sample{
				Name: "kaikid_spans_lost_total", Help: "Spans that did not reach the trace store.", Type: "counter", Value: float64(m.spans.Lost()),
			})
		}
		return out
	})
	return m
}

func (m *daemonMetrics) observeServer(srv *ipc.Server) {
	calls := m.reg.Counter("kaikid_rpc_requests_total", "RPCs answered; code 0 is success.", "method", "code")
	events := m.reg.Counter("kaikid_events_published_total", "Events published.", "topic")
	dropped := m.reg.Counter("kaikid_events_dropped_total", "Events a slow subscriber lost.", "topic")
	srv.Observe(ipc.Observer{
		Request: func(ctx context.Context, method string) (context.Context, func(string, int)) {
			ctx, op := trace.Start(m.trace(ctx), "rpc", method)
			return ctx, func(method string, code int) {
				calls.Add(1, method, strconv.Itoa(code))
				op.Rename(method)
				if code != 0 {
					op.End(errRPC)
					return
				}
				op.End(nil)
			}
		},
		Published: func(topic protocol.Topic, lost int) {
			events.Add(1, string(topic))
			dropped.Add(float64(lost), string(topic))
		},
	})
}

// trace returns a context whose operations are measured.
func (m *daemonMetrics) trace(ctx context.Context) context.Context {
	if m == nil {
		return ctx
	}
	return trace.WithRecorder(ctx, m.record)
}

// knownPrograms are the ones kaikid itself starts. Others come from the user's
// settings, whose names must not reach a label or a trace.
//
//nolint:gochecknoglobals // a constant set
var knownPrograms = map[string]bool{
	"awww": true, "bash": true, "cliphist": true, "dbus-send": true, "fc-cache": true, "fc-list": true, "fc-match": true, "fc-query": true,
	"git": true, "grim": true, "gsettings": true, "hyprctl": true, "Hyprland": true, "journalctl": true, "kitty": true, "nmcli": true,
	"notify-send": true, "pacman": true, "pidof": true, "pkill": true, "pywalfox": true, "qdbus6": true, "rofi": true,
	"swaync-client": true, "systemctl": true, "systemd-run": true, "Telegram": true, "tmux": true, "wl-copy": true, "xdg-mime": true, "xdg-open": true,
}

func (m *daemonMetrics) record(s trace.Span) {
	if s.Kind == "exec" && !knownPrograms[s.Name] {
		s.Name = "other"
	}
	if s.Kind == "rpc" {
		m.rpc.Observe(s.Took, s.Name)
	} else {
		m.ops.Observe(s.Took, s.Kind, s.Name)
		if s.Failed {
			m.opErrs.Add(1, s.Kind, s.Name)
		}
	}
	if m.spans != nil {
		m.spans.Record(s)
	}
}

func (d *daemonRuntime) runMetrics(ctx context.Context) {
	if d.metrics == nil {
		return
	}
	ln, err := ipc.Listen(ctx, d.metrics.sock)
	if err == nil {
		err = d.metrics.reg.Serve(ctx, ln)
	}
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: %v\n", err)
	}
}

func (d *daemonRuntime) runTraceExport(ctx context.Context) {
	if d.metrics != nil && d.metrics.spans != nil {
		d.metrics.spans.Run(ctx)
	}
}

// flushTraces sends the spans that ended while kaikid was stopping; call it
// once nothing can start another.
func (d *daemonRuntime) flushTraces() {
	if d.metrics != nil && d.metrics.spans != nil {
		d.metrics.spans.Flush(context.Background())
	}
}
