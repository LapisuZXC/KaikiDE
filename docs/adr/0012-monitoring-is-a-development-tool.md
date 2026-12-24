# ADR-0012: Monitoring Is a Development Tool

- **Status:** Accepted
- **Date:** 2026-12-24
- **Decided by:** the maintainer
- **Related:** [ADR-0002](0002-ipc-ndjson-jsonrpc.md), [ADR-0008](0008-de-inspired-by-hyde.md)

## Context

ADR-0008 promises that memory and CPU stay under measured ceilings, but nothing measured them: `kaikid` did not count its work, and "which RPC is slow" had no answer short of adding prints. Grafana shows such data well, but it needs Prometheus for the metrics and Tempo for the traces next to it, and the three take about 450 MB of memory, some thirty times what `kaikid` itself takes. That is no price for a user to pay for a desktop.

## Decision

1. **Monitoring is for development.** It is started by hand, from a checkout, and stopped afterwards.
2. **The code sits behind the build tag `monitor`.** The normal `kaikid` keeps an observer hook in the IPC server, which nothing sets, and the calls that mark steps (`internal/trace`), which do nothing without a recorder. The metrics, the exporters and the HTTP server are only in the tagged build.
3. **One command is the switch:** `make monitor`, which runs `tools/monitor`. It turns `kaikid`'s monitored build, Prometheus, Tempo and Grafana on and off together.
4. **Metrics leave `kaikid` on a private Unix socket,** which Prometheus can read since 3.15. A loopback port would be open to every local program and, through DNS rebinding, to web pages. Prometheus itself does listen on 127.0.0.1, so while the monitoring is on the numbers are open that way; they hold nothing private.
   Traces have no such way out, since Tempo takes them over HTTP only: they go to its port on 127.0.0.1. So a span carries names from fixed lists and whether it failed, never a path, a title or an error's text.
5. **The formats are written by hand,** in `internal/metrics` and `internal/trace/otlp`. The Prometheus client library brings ten modules and the OpenTelemetry SDK sixteen, about 5 MB, for a few hundred lines.
6. **Metrics of operations come from the spans,** so a chart and a trace never disagree.

## Consequences

- A user who wants the numbers needs a checkout and Go.
- The tagged files are not part of a plain `go test ./...`; `make check` runs `make monitor-test` for them.
- The pinned Prometheus, Grafana and plugin versions have to be raised by hand.
- Only `kaikid` is measured. The shell and what Hyprland starts would need sources of their own.
