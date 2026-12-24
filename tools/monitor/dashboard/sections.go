package dashboard

import "fmt"

// TracesPath is where Grafana lists the traces.
const TracesPath = "/a/grafana-exploretraces-app/explore?var-ds=" + Tempo + "&from=now-30m&to=now&actionView=traceList"

const (
	rpcTime  = "kaikid_rpc_duration_seconds"
	rpcCount = "kaikid_rpc_requests_total"
	opTime   = "kaikid_operation_duration_seconds"
	opErrors = "kaikid_operation_errors_total"
	chosen   = `method=~"$method"`
	// steps are the operations without a chart of their own, so a new kind shows up by itself.
	steps = `kind!~"job|exec|hyprland|theme-target"`
)

func rate(metric, by, where string) string {
	return fmt.Sprintf("sum by(%s)(rate(%s{%s}[$__rate_interval]))", by, metric, where)
}

func mean(metric, by, where string) string {
	return rate(metric+"_sum", by, where) + " / " + rate(metric+"_count", by, where)
}

func p95(metric, by, where string) string {
	return fmt.Sprintf("histogram_quantile(0.95, sum by(%s, le)(rate(%s_bucket{%s}[$__rate_interval])))", by, metric, where)
}

func last5m(selector string) string {
	return "sum(increase(" + selector + "[5m])) or vector(0)"
}

func one(expr, legend string) []query { return []query{{expr, legend}} }

func sections() []section {
	return []section{
		overview(), requests(), commands(), insideKaikid(), jobs(), clients(), programs(), kaikidDisk(), goRuntime(), traces(),
	}
}

func overview() section {
	return section{title: "Overview", height: 4, kind: "stat", panels: []panel{
		{title: "Uptime", about: "Since kaikid started. A small number nobody asked for means it restarted.", unit: "s", width: 4,
			queries: one("time() - kaikid_start_time_seconds", "")},
		{title: "RPC/s", about: "Requests from the shell, the bar and the kaiki command.", unit: "reqps", width: 4,
			queries: one("sum(rate("+rpcCount+"[1m]))", "")},
		{title: "RPC errors, 5 min", about: "Requests answered with an error.", unit: "short", width: 4, badFrom: 1,
			queries: one(last5m(rpcCount+`{code!="0"}`), "")},
		{title: "Failed steps, 5 min", about: "Commands, Hyprland requests, theme targets and jobs that failed.", unit: "short", width: 4, badFrom: 1,
			queries: one(last5m(opErrors), "")},
		{title: "Lost events, 5 min", about: "Events a client was too slow to take. It is told to read the state again.", unit: "short", width: 4, badFrom: 1,
			queries: one(last5m("kaikid_events_dropped_total"), "")},
		{title: "Lost steps, 5 min", about: "Steps that did not reach Tempo: the traces have gaps.", unit: "short", width: 4, badFrom: 1,
			queries: one(last5m("kaikid_spans_lost_total"), "")},
	}}
}

func requests() section {
	return section{title: "Requests", height: 8, kind: "timeseries", panels: []panel{
		{title: "Requests by method", about: "Who asks kaikid for what, and how often. A steady line is polling.", unit: "reqps", width: 12, table: true,
			queries: one(rate(rpcCount, "method", chosen), "{{method}}")},
		{title: "Request time, p95", about: "95 of 100 requests are faster. A client's requests wait for each other, so one slow method delays all that client asks next.",
			unit: "s", width: 12, table: true, queries: one(p95(rpcTime, "method", chosen), "{{method}}")},
		{title: "Share of time by method", about: "Calls times duration: the method on top is the one worth making faster.", unit: "percentunit", width: 12,
			queries: one(rate(rpcTime+"_sum", "method", chosen), "{{method}}")},
		{title: "Errors by method", about: `Answers with an error code. "unknown" is a method kaikid does not have.`, unit: "reqps", width: 12,
			queries: one(rate(rpcCount, "method, code", `code!="0",`+chosen), "{{method}} {{code}}")},
	}}
}

func commands() section {
	return section{title: "Commands and Hyprland", height: 8, kind: "timeseries", panels: []panel{
		{title: "Commands started", about: "Programs kaikid runs. Each one costs a process.", unit: "ops", width: 8,
			queries: one(rate(opTime+"_count", "name", `kind="exec"`), "{{name}}")},
		{title: "Command time, p95", about: "How long the programs take.", unit: "s", width: 8,
			queries: one(p95(opTime, "name", `kind="exec"`), "{{name}}")},
		{title: "Hyprland requests, p95", about: "Time to an answer from the compositor's socket.", unit: "s", width: 8,
			queries: one(p95(opTime, "name", `kind="hyprland"`), "{{name}}")},
	}}
}

func insideKaikid() section {
	return section{title: "Inside kaikid", height: 8, kind: "timeseries", panels: []panel{
		{title: "Theme switch by target, mean", about: "Targets run at the same time, so the slowest one sets the time of a switch.", unit: "s", width: 12, table: true,
			queries: one(mean(opTime, "name", `kind="theme-target"`), "{{name}}")},
		{title: "Other steps, mean", about: "Steps of requests and jobs: reading the theme, the calendar, the system.", unit: "s", width: 12, table: true,
			queries: one(mean(opTime, "kind, name", steps), "{{kind}} {{name}}")},
	}}
}

func jobs() section {
	return section{title: "Background jobs", height: 8, kind: "timeseries", panels: []panel{
		{title: "Job runs", about: "Work nobody asked for: timers, the system check, reloaded settings.", unit: "ops", width: 8,
			queries: one(rate(opTime+"_count", "name", `kind="job"`), "{{name}}")},
		{title: "Job time, mean", about: "How long one run takes.", unit: "s", width: 8, table: true,
			queries: one(mean(opTime, "name", `kind="job"`), "{{name}}")},
		{title: "Failed steps", about: "By kind and name. kaikid's log has the reasons.", unit: "ops", width: 8,
			queries: one(rate(opErrors, "kind, name", ""), "{{kind}} {{name}}")},
	}}
}

func clients() section {
	return section{title: "Clients and events", height: 8, kind: "timeseries", panels: []panel{
		{title: "Open connections", about: "The shell keeps two. A line that only climbs is a leak.", unit: "short", width: 8,
			queries: one("kaikid_ipc_connections", "connections")},
		{title: "Events by topic", about: "What kaikid tells its clients.", unit: "ops", width: 8,
			queries: one(rate("kaikid_events_published_total", "topic", ""), "{{topic}}")},
		{title: "Lost events by topic", about: "Dropped because a client did not read in time.", unit: "ops", width: 8,
			queries: one(rate("kaikid_events_dropped_total", "topic", ""), "{{topic}}")},
	}}
}

func programs() section {
	return section{title: "Programs of the desktop", height: 8, kind: "timeseries", panels: []panel{
		{title: "CPU by program", about: "Share of one core. Every program but kaikid is the running desktop's, also when kaikid is a sandboxed one.", unit: "percentunit", width: 8,
			queries: one(rate("kaiki_process_cpu_seconds_total", "program", ""), "{{program}}")},
		{title: "Memory by program", about: "Resident memory. Pages shared between programs count in each.", unit: "bytes", width: 8,
			queries: one("kaiki_process_resident_bytes", "{{program}}")},
		{title: "Threads by program", about: "A line that only climbs is a leak.", unit: "short", width: 8,
			queries: one("kaiki_process_threads", "{{program}}")},
	}}
}

func kaikidDisk() section {
	return section{title: "Disk, wakeups and the unit", height: 8, kind: "timeseries", panels: []panel{
		{title: "Disk by program", about: "Reads above zero, writes below.", unit: "Bps", width: 8, negative: ".* write", queries: []query{
			{rate("kaiki_process_read_bytes_total", "program", ""), "{{program}} read"},
			{rate("kaiki_process_written_bytes_total", "program", ""), "{{program}} write"},
		}},
		{title: "kaikid wakeups", about: "Voluntary context switches. On an idle desktop they cost battery before CPU time does.", unit: "ops", width: 8,
			queries: one("rate(kaikid_context_switches_total[$__rate_interval])", "wakeups")},
		{title: "Memory of kaikid's unit", about: "What systemd counts: page cache and children included.", unit: "bytes", width: 8, dashed: "peak", queries: []query{
			{"kaikid_unit_memory_bytes", "now"}, {"kaikid_unit_memory_peak_bytes", "peak"},
		}},
	}}
}

func goRuntime() section {
	return section{title: "Go runtime of kaikid", height: 8, kind: "timeseries", panels: []panel{
		{title: "Go memory", about: "The heap grows to the GC goal and falls back. A floor that rises is a leak.", unit: "bytes", width: 8, dashed: "GC goal", queries: []query{
			{"kaikid_go_memory_bytes", "total"}, {"kaikid_go_heap_bytes", "heap"}, {"kaikid_go_stack_bytes", "stacks"}, {"kaikid_go_gc_goal_bytes", "GC goal"},
		}},
		{title: "Goroutines", about: "A line that only climbs is a leak.", unit: "short", width: 8, queries: one("kaikid_goroutines", "goroutines")},
		{title: "Allocations", about: "Heap bytes allocated per second; they are what the GC has to clean up.", unit: "Bps", width: 8,
			queries: one("rate(kaikid_go_allocated_bytes_total[$__rate_interval])", "allocated")},
	}}
}

func traces() section {
	return section{title: "Traces", height: 9, kind: "table", panels: []panel{
		{title: "Slow requests and jobs", about: "Open one to see the steps inside. A trace shows up here about half a minute late.", width: 12,
			traceql: "{ nestedSetParent < 0 && duration > 5ms }"},
		{title: "Traces with a failure", about: "Any step failed, not only the request itself.", width: 12, traceql: "{ status = error }"},
	}}
}
