# Monitoring kaikid while developing it

`tools/monitor` shows what `kaikid` does and what it costs. It is a tool for working on KaikiDE, not a feature: no package, unit or setting of it reaches a user, and the `kaikid` users run does not contain it ([ADR-0012](adr/0012-monitoring-is-a-development-tool.md)).

| Command | What it does |
|---|---|
| `make monitor` | Turns monitoring of the running desktop's `kaikid` on, with Prometheus, Tempo and Grafana, and prints the addresses. Run again, it turns everything off |
| `make monitor SANDBOX=1` | The same with a `kaikid` of its own, away from the desktop |
| `make measure` | Measures the monitored `kaikid` for 40 seconds and prints a report. With nothing monitored it starts a sandboxed one, puts a test load on it and stops it |
| `make measure LIVE=1` | Measures the desktop's `kaikid` without the other programs |

Behind them is one program: `go run ./tools/monitor`, run from the checkout, is `make monitor`. It also has `up`, `down` and `status`, and `measure` takes `--seconds`, `--idle` (no test load) and `--json`, which is the form to keep for a comparison before and after a change.

## How it works

- **The build.** The tool builds `kaikid` with `-tags monitor`. That build serves metrics on the Unix socket that `KAIKI_METRICS_SOCKET` names. With `KAIKI_TRACE_ENDPOINT` it also sends its spans to that address as OTLP over HTTP; `make monitor` sets it, `measure` alone does not.
- **Operations.** `internal/trace` times a step and remembers which step it is part of. Every RPC and background job starts a trace; commands, Hyprland requests, theme targets and calendar notes are steps inside.
- **The sandbox.** The `kaikid` it starts has its own home, runtime directory and session bus. Its `PATH` holds only stand-ins for the apps a theme switch calls, so theme times cover KaikiDE's own work and not the apps' reaction.
- **The desktop's one.** Once everything else runs, the tool puts a drop-in for `kaikid.service` into the runtime directory and restarts the unit, so `kaikid` is away for a moment when monitoring starts and when it stops. Turning it off or a reboot brings the installed one back. The checkout must have every commit of the running `kaikid`; otherwise the tool refuses, since the desktop would lose features meanwhile. No test load is put on it: the report shows what the desktop asked for in that time.
- **`measure`** reads the metrics socket before and after, and needs none of the other programs.
- **Prometheus, Tempo and Grafana** are signed Arch packages of pinned versions, unpacked into `~/.cache/kaiki-monitor` (about 1.4 GB) and not installed; Grafana's plugins come from grafana.com. They listen on `127.0.0.1` only (`KAIKI_MONITOR_PROMETHEUS`, `KAIKI_MONITOR_TEMPO` and `KAIKI_MONITOR_GRAFANA` move them to another address and port) and run as transient user units with a memory limit each; in practice they take about 450 MB together. When any part fails to start, everything is turned off again. Deleting the cache directory removes all of it.

## Reading the numbers

- A client's requests are answered one after another, so a slow RPC delays everything else that client asked for.
- Sending traces costs `kaikid` some CPU time and adds a little to requests with many steps. Compare runs of `measure` made with the monitoring off.
- A new trace can be searched for after about half a minute.
- p95 is interpolated inside histogram buckets: compare it between runs, do not quote it to the millisecond.
- Wakeups are voluntary context switches. On an idle `kaikid` they matter for the battery more than its CPU time.
- `waybar-buttons` is every `kaiki waybar …` the bar runs, added up.
- Collecting the numbers wakes `kaikid` too: an idle one shows more wakeups on the dashboard than it has without monitoring.
- Unit memory includes the page cache. The Go heap is on the dashboard.
- The "Programs of the desktop" charts show the running desktop's Hyprland, shell, bar and wallpaper daemon next to `kaikid`, also when `kaikid` is the sandboxed one. `kaiki` commands behind keybinds are in no chart.

## Adding a step or a metric

A step is two lines, `ctx, op := trace.Start(ctx, kind, name)` and `op.End(err)`; it shows up in the traces and the "Inside kaikid" charts by itself. Any module may use the package. Register another metric in `internal/app/daemon_metrics.go`, and add a panel to `tools/monitor/dashboard/sections.go`; `make monitor-test` fails when the dashboard reads a metric `kaikid` does not serve. Names and label values must come from a short fixed list. Window titles, paths, notification texts and app names never go into a label: they are private, and each new value is a new series.
