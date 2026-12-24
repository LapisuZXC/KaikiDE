package metrics_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/metrics"
)

func text(t *testing.T, r *metrics.Registry) string {
	t.Helper()
	var b strings.Builder
	if err := r.WriteText(&b); err != nil {
		t.Fatalf("WriteText: %v", err)
	}
	return b.String()
}

func TestRegistryWritesPrometheusText(t *testing.T) {
	t.Parallel()
	r := metrics.New()
	c := r.Counter("calls_total", "Calls.", "method", "code")
	c.Add(1, "b", "0")
	c.Add(2, "a", "0")
	c.Add(1, "b", "0")
	h := r.Histogram("took_seconds", "Time.", []float64{0.01, 0.1}, "method")
	h.Observe(10*time.Millisecond, "a")
	h.Observe(50*time.Millisecond, "a")
	h.Observe(2*time.Second, "a")
	r.Sampler(func() []metrics.Sample {
		return []metrics.Sample{{Name: "up", Help: "Up.", Type: "gauge", Value: 1}}
	})

	want := `# HELP calls_total Calls.
# TYPE calls_total counter
calls_total{method="a",code="0"} 2
calls_total{method="b",code="0"} 2
# HELP took_seconds Time.
# TYPE took_seconds histogram
took_seconds_bucket{method="a",le="0.01"} 1
took_seconds_bucket{method="a",le="0.1"} 2
took_seconds_bucket{method="a",le="+Inf"} 3
took_seconds_sum{method="a"} 2.06
took_seconds_count{method="a"} 3
# HELP up Up.
# TYPE up gauge
up 1
`
	if got := text(t, r); got != want {
		t.Errorf("text =\n%s\nwant\n%s", got, want)
	}
}

func TestPrometheusReadsZeroBeforeTheFirstEvent(t *testing.T) {
	t.Parallel()
	r := metrics.New()
	r.Counter("c_total", "C.").Add(3)
	for _, want := range []string{"c_total 0\n", "c_total 3\n"} {
		var b strings.Builder
		if err := r.WriteForPrometheus(&b); err != nil || !strings.HasSuffix(b.String(), want) {
			t.Errorf("wrote %q, %v; want it to end in %q", b.String(), err, want)
		}
		if got := text(t, r); !strings.HasSuffix(got, "c_total 3\n") {
			t.Errorf("the plain text = %q, want 3 at once", got)
		}
	}
}

func TestLabelValuesAreEscaped(t *testing.T) {
	t.Parallel()
	r := metrics.New()
	r.Counter("c_total", "C.", "v").Add(1, "a\"b\\c\nd")
	if got, want := text(t, r), `c_total{v="a\"b\\c\nd"} 1`; !strings.Contains(got, want) {
		t.Errorf("text = %q, want it to contain %q", got, want)
	}
}

// What a scrape allocates shows up in the numbers it reports.
func TestAScrapeAllocatesLittle(t *testing.T) {
	r := metrics.New()
	h := r.Histogram("took_seconds", "Time.", []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "name")
	for i := range 100 {
		h.Observe(time.Second, strings.Repeat("x", i+1))
	}
	res := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = r.WriteText(io.Discard)
		}
	})
	if got := res.AllocedBytesPerOp(); got > 1<<20 {
		t.Errorf("a scrape of 1300 lines allocates %d bytes, want at most 1 MiB", got)
	}
}

func TestProcessAndUnitReportThisProcess(t *testing.T) {
	t.Parallel()
	got := map[string]float64{}
	for _, s := range append(metrics.Process(time.Unix(42, 0)), metrics.Unit()...) {
		got[s.Name] = s.Value
	}
	if got["kaikid_start_time_seconds"] != 42 {
		t.Errorf("start time = %v, want 42", got["kaikid_start_time_seconds"])
	}
	for _, name := range []string{"kaikid_goroutines", "kaikid_go_heap_bytes", "kaikid_cpu_seconds_total"} {
		if got[name] <= 0 {
			t.Errorf("%s = %v, want more than 0", name, got[name])
		}
	}
}

func TestServeAnswersUntilCanceled(t *testing.T) {
	t.Parallel()
	sock := filepath.Join(t.TempDir(), "metrics.sock")
	r := metrics.New()
	r.Counter("c_total", "C.").Add(3)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	ln, err := new(net.ListenConfig).Listen(ctx, "unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	go func() { done <- r.Serve(ctx, ln) }()

	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", sock)
	}}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://kaikid/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	body := string(b)
	if !strings.Contains(body, "c_total 3\n") {
		t.Fatalf("body = %q, want c_total 3", body)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve = %v, want nil after cancel", err)
	}
}
