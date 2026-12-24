// Package metrics keeps counters and histograms and writes them in the
// Prometheus text format. It is a development tool (ADR-0012): only a kaikid
// built with the monitor tag links it.
package metrics

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Registry holds every metric of one process.
type Registry struct {
	mu       sync.Mutex
	families []*Family
	samplers []func() []Sample
}

// Sample is one value read at scrape time. Samples of one name follow each
// other and differ in the value of Label.
type Sample struct {
	Name, Help, Type string
	Label, Is        string // optional: one label and its value
	Value            float64
}

// Family is one metric name with its label values.
type Family struct {
	reg              *Registry
	name, help, kind string
	labels           []string
	buckets          []float64
	series           map[string]*series
}

type series struct {
	values []string
	total  float64
	count  uint64
	counts []uint64
	seen   bool // Prometheus has read it once
}

// New returns an empty registry.
func New() *Registry { return &Registry{} }

// Counter registers a counter.
func (r *Registry) Counter(name, help string, labels ...string) *Family {
	return r.add(&Family{name: name, help: help, kind: "counter", labels: labels})
}

// Histogram registers a histogram of seconds with the given upper bounds.
func (r *Registry) Histogram(name, help string, buckets []float64, labels ...string) *Family {
	return r.add(&Family{name: name, help: help, kind: "histogram", labels: labels, buckets: buckets})
}

// Sampler registers a function that reads values at scrape time.
func (r *Registry) Sampler(fn func() []Sample) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.samplers = append(r.samplers, fn)
}

func (r *Registry) add(f *Family) *Family {
	r.mu.Lock()
	defer r.mu.Unlock()
	f.reg = r
	f.series = make(map[string]*series)
	r.families = append(r.families, f)
	return f
}

func (f *Family) at(values []string) *series {
	if len(values) != len(f.labels) {
		panic(fmt.Sprintf("metrics: %s takes %d labels, got %d", f.name, len(f.labels), len(values)))
	}
	key := strings.Join(values, "\xff")
	s, ok := f.series[key]
	if !ok {
		s = &series{values: slices.Clone(values), counts: make([]uint64, len(f.buckets))}
		f.series[key] = s
	}
	return s
}

// Add increases a counter.
func (f *Family) Add(n float64, values ...string) {
	f.reg.mu.Lock()
	defer f.reg.mu.Unlock()
	f.at(values).total += n
}

// Observe records one duration in a histogram.
func (f *Family) Observe(d time.Duration, values ...string) {
	f.reg.mu.Lock()
	defer f.reg.mu.Unlock()
	s := f.at(values)
	sec := d.Seconds()
	s.total += sec
	s.count++
	for i, le := range f.buckets {
		if sec <= le {
			s.counts[i]++
		}
	}
}

// WriteText writes every metric in the Prometheus text format.
func (r *Registry) WriteText(w io.Writer) error { return r.write(w, false) }

// WriteForPrometheus is WriteText with zeros the first time a series is
// written. A series begins with its first event, and Prometheus only counts
// from the first value it reads, so that event would be on no chart.
func (r *Registry) WriteForPrometheus(w io.Writer) error { return r.write(w, true) }

func (r *Registry) write(w io.Writer, zeroFirst bool) error {
	out := bufio.NewWriter(w)
	r.mu.Lock()
	samplers := slices.Clone(r.samplers)
	for _, f := range r.families {
		f.write(out, zeroFirst)
	}
	r.mu.Unlock()
	// Samplers read files, so they run without the lock the hot paths take.
	for _, fn := range samplers {
		last := ""
		for _, s := range fn() {
			if s.Name != last {
				head(out, s.Name, s.Help, s.Type)
				last = s.Name
			}
			label := ""
			if s.Label != "" {
				label = "{" + pair(s.Label, s.Is) + "}"
			}
			_, _ = fmt.Fprintf(out, "%s%s %s\n", s.Name, label, num(s.Value))
		}
	}
	return out.Flush()
}

func (f *Family) write(w io.Writer, zeroFirst bool) {
	head(w, f.name, f.help, f.kind)
	keys := make([]string, 0, len(f.series))
	for k := range f.series {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		s := f.series[k]
		if zeroFirst && !s.seen {
			s.seen = true
			s = &series{values: s.values, counts: make([]uint64, len(s.counts))}
		}
		if f.kind == "counter" {
			_, _ = fmt.Fprintf(w, "%s%s %s\n", f.name, f.labelText(s, ""), num(s.total))
			continue
		}
		for i, le := range f.buckets {
			_, _ = fmt.Fprintf(w, "%s_bucket%s %d\n", f.name, f.labelText(s, num(le)), s.counts[i])
		}
		_, _ = fmt.Fprintf(w, "%s_bucket%s %d\n", f.name, f.labelText(s, "+Inf"), s.count)
		_, _ = fmt.Fprintf(w, "%s_sum%s %s\n", f.name, f.labelText(s, ""), num(s.total))
		_, _ = fmt.Fprintf(w, "%s_count%s %d\n", f.name, f.labelText(s, ""), s.count)
	}
}

func (f *Family) labelText(s *series, le string) string {
	var parts []string
	for i, name := range f.labels {
		parts = append(parts, pair(name, s.values[i]))
	}
	if le != "" {
		parts = append(parts, `le="`+le+`"`)
	}
	if len(parts) == 0 {
		return ""
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func pair(name, value string) string {
	// Building a replacer costs kilobytes, and a scrape writes thousands of
	// labels: do it for the rare value that needs one.
	if strings.ContainsAny(value, "\\\"\n") {
		value = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(value)
	}
	return name + `="` + value + `"`
}

func head(w io.Writer, name, help, kind string) {
	_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
