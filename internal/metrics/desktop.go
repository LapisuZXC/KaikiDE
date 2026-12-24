package metrics

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// ticksPerSecond is USER_HZ, which is 100 on every Linux Go runs on.
	ticksPerSecond = 100
	// A walk over /proc costs far more than reading a few known processes.
	rescanEvery = 30 * time.Second
)

// Desktop samples the processes the desktop is made of, one series per
// program: its processes are added up. self is the process to call kaikid,
// since others of that name may be under test.
type Desktop struct {
	proc string
	self int
	now  func() time.Time

	mu      sync.Mutex
	scanned time.Time
	pids    map[int]string
}

// NewDesktop reads processes from proc, which is /proc outside tests.
func NewDesktop(proc string, self int, now func() time.Time) *Desktop {
	return &Desktop{proc: proc, self: self, now: now}
}

type usage struct{ cpu, rss, threads, read, written float64 }

// Samples reads the processes now.
func (d *Desktop) Samples() []Sample {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pids == nil || d.now().Sub(d.scanned) >= rescanEvery {
		d.scan()
	}
	sums := map[string]usage{}
	for pid, name := range d.pids {
		u, ok := d.read(pid)
		if !ok {
			continue
		}
		s := sums[name]
		sums[name] = usage{s.cpu + u.cpu, s.rss + u.rss, s.threads + u.threads, s.read + u.read, s.written + u.written}
	}
	var out []Sample
	for _, m := range []struct {
		name, help, kind string
		of               func(usage) float64
	}{
		{"kaiki_process_cpu_seconds_total", "CPU time.", "counter", func(u usage) float64 { return u.cpu }},
		{"kaiki_process_resident_bytes", "Resident memory, shared pages included.", "gauge", func(u usage) float64 { return u.rss }},
		{"kaiki_process_threads", "Threads.", "gauge", func(u usage) float64 { return u.threads }},
		{"kaiki_process_read_bytes_total", "Bytes read from disk.", "counter", func(u usage) float64 { return u.read }},
		{"kaiki_process_written_bytes_total", "Bytes written to disk.", "counter", func(u usage) float64 { return u.written }},
	} {
		for _, name := range slices.Sorted(maps.Keys(sums)) {
			out = append(out, Sample{Name: m.name, Help: m.help, Type: m.kind, Label: "program", Is: name, Value: m.of(sums[name])})
		}
	}
	return out
}

func (d *Desktop) scan() {
	d.scanned = d.now()
	d.pids = map[int]string{d.self: "kaikid"}
	entries, err := os.ReadDir(d.proc)
	if err != nil {
		return
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == d.self {
			continue
		}
		if name := program(d.file(pid, "comm"), d.file(pid, "cmdline")); name != "" {
			d.pids[pid] = name
		}
	}
}

func program(comm, cmdline string) string {
	switch comm = strings.TrimSpace(comm); comm {
	case "Hyprland":
		return "hyprland"
	case "waybar", "awww-daemon", "fcitx5": // fcitx5 works whenever the language button asks it
		return comm
	case "kaiki":
		// The bar's buttons run all the time; other commands come and go.
		if strings.Contains(cmdline, "\x00waybar\x00") {
			return "waybar-buttons"
		}
	case "qs", "quickshell":
		// Other Quickshell configurations are not ours.
		if strings.Contains(cmdline, "\x00kaiki\x00") {
			return "shell"
		}
	}
	return ""
}

func (d *Desktop) read(pid int) (usage, bool) {
	// The second field is the program's name in parentheses and may hold
	// spaces, so fields count from after it: the state is field 0.
	_, rest, ok := strings.Cut(d.file(pid, "stat"), ") ")
	f := strings.Fields(rest)
	if !ok || len(f) < 22 {
		return usage{}, false
	}
	u := usage{
		cpu:     (number(f[11]) + number(f[12])) / ticksPerSecond,
		threads: number(f[17]),
		rss:     number(f[21]) * float64(os.Getpagesize()),
	}
	for line := range strings.Lines(d.file(pid, "io")) {
		key, val, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch key {
		case "read_bytes":
			u.read = number(val)
		case "write_bytes":
			u.written = number(val)
		}
	}
	return u, true
}

func (d *Desktop) file(pid int, name string) string {
	b, _ := os.ReadFile(filepath.Join(d.proc, strconv.Itoa(pid), name)) //nolint:gosec // a kernel file of a numbered process
	return string(b)
}

func number(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}
