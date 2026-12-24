//go:build monitor

package app_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
	"github.com/LapisuZXC/KaikiDE/tools/monitor/dashboard"
)

func TestMonitorBuildServesEveryMetricTheDashboardReads(t *testing.T) {
	setupTestDaemonSocket(t)
	sock := filepath.Join(t.TempDir(), "metrics.sock")
	t.Setenv("KAIKI_TRACE_ENDPOINT", "http://127.0.0.1:1") // refused: only its counter matters here
	t.Setenv("KAIKI_METRICS_SOCKET", sock)
	ctx, cancel := context.WithCancel(context.Background())
	var stdout bytes.Buffer
	stderr := &lockedLog{}
	done := make(chan int, 1)
	go func() { done <- app.RunDaemon(ctx, nil, &stdout, stderr, app.Hardware{Now: time.Now}) }()
	t.Cleanup(func() {
		cancel()
		if code := <-done; code != 0 {
			t.Errorf("kaikid exited with %d: %s", code, stderr.String())
		}
	})

	body := scrapeMetrics(t, sock)
	board, err := dashboard.Build()
	if err != nil {
		t.Fatal(err)
	}
	names := regexp.MustCompile(`kaikid?_[a-z_]+`).FindAllString(string(board), -1)
	if len(names) == 0 {
		t.Fatal("the dashboard reads no metrics")
	}
	for _, name := range names {
		if strings.HasPrefix(name, "kaikid_unit_") {
			continue // only where the cgroup has a memory controller
		}
		for _, part := range []string{"_bucket", "_sum", "_count"} {
			name = strings.TrimSuffix(name, part)
		}
		if !strings.Contains(body, "# TYPE "+name+" ") {
			t.Errorf("the dashboard reads %s, which kaikid does not serve", name)
		}
	}
}

func scrapeMetrics(t *testing.T, sock string) string {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", sock)
	}}}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://kaikid/metrics", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			continue // not listening yet
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	t.Fatal("kaikid serves no metrics")
	return ""
}

func TestMonitorKeepsTheUsersProgramsUnnamed(t *testing.T) {
	t.Setenv("KAIKI_METRICS_SOCKET", filepath.Join(t.TempDir(), "metrics.sock"))
	if got := app.MetricsAfter(trace.Span{Kind: "exec", Name: "my-private-tool"}); strings.Contains(got, "private") || !strings.Contains(got, `name="other"`) {
		t.Errorf("metrics = %s", got)
	}
	if got := app.MetricsAfter(trace.Span{Kind: "exec", Name: "git"}); !strings.Contains(got, `name="git"`) {
		t.Errorf("metrics = %s", got)
	}
}
