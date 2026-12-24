package report

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Report is what kaikid did between two scrapes.
type Report struct {
	Mode       string         `json:"mode"`
	Seconds    float64        `json:"seconds"`
	CPUPercent float64        `json:"cpu_percent_of_core"`
	Wakeups    float64        `json:"wakeups_per_second"`
	MemoryMB   float64        `json:"memory_mb"`
	PeakMB     float64        `json:"memory_peak_mb"`
	Goroutines int            `json:"goroutines"`
	Events     int            `json:"events_published"`
	EventsLost int            `json:"events_lost"`
	RPCErrors  map[string]int `json:"rpc_errors"`
	RPC        []Row          `json:"rpc"`
	Operations []Row          `json:"operations"`
}

// Row is one method or operation.
type Row struct {
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	MeanMS float64 `json:"mean_ms"`
	P95MS  float64 `json:"p95_ms"`
	Total  float64 `json:"total_ms"`
}

// Between compares two scrapes taken took apart.
func Between(before, after Snapshot, took time.Duration, mode string) Report {
	diff := make(Snapshot, len(after))
	for k, v := range after {
		diff[k] = v - before[k]
	}
	r := Report{
		Mode: mode, Seconds: took.Seconds(),
		CPUPercent: 100 * diff.sum("kaikid_cpu_seconds_total") / took.Seconds(),
		Wakeups:    diff.sum("kaikid_context_switches_total") / took.Seconds(),
		MemoryMB:   after.sum("kaikid_unit_memory_bytes") / 1e6,
		PeakMB:     after.sum("kaikid_unit_memory_peak_bytes") / 1e6,
		Goroutines: int(after.sum("kaikid_goroutines")),
		Events:     int(diff.sum("kaikid_events_published_total")),
		EventsLost: int(diff.sum("kaikid_events_dropped_total")),
		RPCErrors:  map[string]int{},
		RPC:        diff.rows("kaikid_rpc_duration_seconds", "method"),
		Operations: diff.rows("kaikid_operation_duration_seconds", "kind", "name"),
	}
	for k, v := range diff {
		if k.name == "kaikid_rpc_requests_total" && k.label("code") != "0" && v > 0 {
			r.RPCErrors[k.label("method")] += int(v)
		}
	}
	return r
}

func (s Snapshot) sum(name string) float64 {
	total := 0.0
	for k, v := range s {
		if k.name == name {
			total += v
		}
	}
	return total
}

type histogram struct {
	count, seconds float64
	buckets        map[float64]float64
}

// rows reads one histogram, most time first.
func (s Snapshot) rows(name string, labels ...string) []Row {
	found := map[string]*histogram{}
	for k, v := range s {
		part, ok := strings.CutPrefix(k.name, name)
		if !ok {
			continue
		}
		names := make([]string, len(labels))
		for i, l := range labels {
			names[i] = k.label(l)
		}
		key := strings.Join(names, " ")
		h := found[key]
		if h == nil {
			h = &histogram{buckets: map[float64]float64{}}
			found[key] = h
		}
		switch part {
		case "_count":
			h.count += v
		case "_sum":
			h.seconds += v
		case "_bucket":
			le, _ := strconv.ParseFloat(k.label("le"), 64) // "+Inf" parses too
			h.buckets[le] += v
		}
	}
	out := []Row{}
	for key, h := range found {
		if h.count > 0 {
			out = append(out, Row{
				Name: key, Count: int(h.count), MeanMS: 1000 * h.seconds / h.count,
				P95MS: 1000 * h.quantile(0.95), Total: 1000 * h.seconds,
			})
		}
	}
	slices.SortFunc(out, func(a, b Row) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Name, b.Name))
	})
	return out
}

// quantile interpolates inside a bucket, as PromQL does.
func (h *histogram) quantile(q float64) float64 {
	below, low := 0.0, 0.0
	for _, le := range slices.Sorted(maps.Keys(h.buckets)) {
		count := h.buckets[le]
		if count >= q*h.count && count > below {
			if math.IsInf(le, 1) {
				return low // past the last bound: all that is known is "at least this"
			}
			return low + (le-low)*(q*h.count-below)/(count-below)
		}
		below, low = count, le
	}
	return low
}

// Write prints the report for people.
func (r Report) Write(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "kaikid (%s), %.0f s\n", r.Mode, r.Seconds)
	fmt.Fprintf(&b, "  CPU %.2f%% of a core, %.0f wakeups/s, %d goroutines\n", r.CPUPercent, r.Wakeups, r.Goroutines)
	fmt.Fprintf(&b, "  memory %.1f MB (peak %.1f MB)\n", r.MemoryMB, r.PeakMB)
	fmt.Fprintf(&b, "  events %d, lost %d\n", r.Events, r.EventsLost)
	errs := []string{}
	for _, name := range slices.Sorted(maps.Keys(r.RPCErrors)) {
		errs = append(errs, fmt.Sprintf("%s %d", name, r.RPCErrors[name]))
	}
	fmt.Fprintf(&b, "  RPC errors: %s\n", cmp.Or(strings.Join(errs, ", "), "none"))
	table(&b, "RPC, by total time", r.RPC)
	table(&b, "Inside kaikid, by total time", r.Operations)
	_, err := io.WriteString(w, b.String())
	return err
}

func table(b *strings.Builder, title string, rows []Row) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(b, "\n%-34s%7s%10s%10s%10s\n", title, "calls", "mean ms", "p95 ms", "total ms")
	for _, r := range rows {
		fmt.Fprintf(b, "  %-32s%7d%10.3f%10.3f%10.1f\n", r.Name, r.Count, r.MeanMS, r.P95MS, r.Total)
	}
}
