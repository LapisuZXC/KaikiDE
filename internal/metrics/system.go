package metrics

import (
	"os"
	"path/filepath"
	"runtime/metrics"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Process reads the Go runtime and the CPU time of this process.
func Process(started time.Time) []Sample {
	out := []Sample{{Name: "kaikid_start_time_seconds", Help: "Unix time of the start.", Type: "gauge", Value: float64(started.Unix())}}
	for _, m := range []struct{ from, name, help, kind string }{
		{"/sched/goroutines:goroutines", "kaikid_goroutines", "Live goroutines.", "gauge"},
		{"/memory/classes/total:bytes", "kaikid_go_memory_bytes", "Memory the Go runtime has mapped.", "gauge"},
		{"/memory/classes/heap/objects:bytes", "kaikid_go_heap_bytes", "Live and unswept heap objects.", "gauge"},
		{"/memory/classes/heap/stacks:bytes", "kaikid_go_stack_bytes", "Goroutine stacks.", "gauge"},
		{"/gc/heap/goal:bytes", "kaikid_go_gc_goal_bytes", "Heap size that starts the next GC.", "gauge"},
		{"/gc/heap/allocs:bytes", "kaikid_go_allocated_bytes_total", "Bytes allocated on the heap.", "counter"},
	} {
		s := []metrics.Sample{{Name: m.from}}
		metrics.Read(s)
		if s[0].Value.Kind() == metrics.KindUint64 {
			out = append(out, Sample{Name: m.name, Help: m.help, Type: m.kind, Value: float64(s[0].Value.Uint64())})
		}
	}
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) == nil {
		cpu := time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
		out = append(out,
			Sample{Name: "kaikid_cpu_seconds_total", Help: "CPU time of the process.", Type: "counter", Value: cpu.Seconds()},
			Sample{Name: "kaikid_context_switches_total", Help: "Voluntary context switches, a proxy for wakeups.", Type: "counter", Value: float64(ru.Nvcsw)})
	}
	return out
}

// Unit reads the cgroup of this process, so it covers the children kaikid keeps
// in its unit as well.
func Unit() []Sample {
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return nil
	}
	_, path, ok := strings.Cut(strings.TrimSpace(string(raw)), "0::")
	if !ok {
		return nil
	}
	dir := filepath.Join("/sys/fs/cgroup", path)
	var out []Sample
	for _, f := range []struct{ file, name, help string }{
		{"memory.current", "kaikid_unit_memory_bytes", "Memory of the unit, page cache included."},
		{"memory.peak", "kaikid_unit_memory_peak_bytes", "Highest memory of the unit."},
	} {
		b, err := os.ReadFile(filepath.Join(dir, f.file)) //nolint:gosec // a kernel file of this process's own cgroup
		if err != nil {
			continue
		}
		if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil {
			out = append(out, Sample{Name: f.name, Help: f.help, Type: "gauge", Value: v})
		}
	}
	return out
}
