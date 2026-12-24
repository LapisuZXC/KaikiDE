//go:build !monitor

package app

import "context"

// daemonMetrics does nothing here, and keeps the metrics and their HTTP server
// out of the kaikid that users run (ADR-0012).
type daemonMetrics struct{}

func newDaemonMetrics(*daemonRuntime) *daemonMetrics { return nil }

func (*daemonMetrics) trace(ctx context.Context) context.Context { return ctx }

func (*daemonRuntime) runMetrics(context.Context) {}

func (*daemonRuntime) runTraceExport(context.Context) {}

func (*daemonRuntime) flushTraces() {}
