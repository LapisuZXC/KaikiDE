package report_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/tools/monitor/report"
)

const before = `# TYPE kaikid_rpc_requests_total counter
kaikid_rpc_requests_total{method="v1/a",code="0"} 10
kaikid_rpc_duration_seconds_bucket{method="v1/a",le="0.01"} 10
kaikid_rpc_duration_seconds_bucket{method="v1/a",le="0.1"} 10
kaikid_rpc_duration_seconds_bucket{method="v1/a",le="+Inf"} 10
kaikid_rpc_duration_seconds_sum{method="v1/a"} 0.05
kaikid_rpc_duration_seconds_count{method="v1/a"} 10
kaikid_cpu_seconds_total 1
`

const after = `kaikid_rpc_requests_total{method="v1/a",code="0"} 20
kaikid_rpc_requests_total{method="v1/b",code="-32001"} 2
kaikid_rpc_duration_seconds_bucket{method="v1/a",le="0.01"} 10
kaikid_rpc_duration_seconds_bucket{method="v1/a",le="0.1"} 20
kaikid_rpc_duration_seconds_bucket{method="v1/a",le="+Inf"} 20
kaikid_rpc_duration_seconds_sum{method="v1/a"} 0.55
kaikid_rpc_duration_seconds_count{method="v1/a"} 20
kaikid_operation_duration_seconds_bucket{kind="exec",name="git",le="0.1"} 0
kaikid_operation_duration_seconds_bucket{kind="exec",name="git",le="+Inf"} 1
kaikid_operation_duration_seconds_sum{kind="exec",name="git"} 3
kaikid_operation_duration_seconds_count{kind="exec",name="git"} 1
kaikid_cpu_seconds_total 1.5
kaikid_unit_memory_bytes 2e+07
`

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestReportCountsOnlyWhatHappenedBetweenTheScrapes(t *testing.T) {
	t.Parallel()
	r := report.Between(report.Parse(before), report.Parse(after), 10*time.Second, "test")
	if !near(r.CPUPercent, 5) || !near(r.MemoryMB, 20) {
		t.Errorf("CPU = %v%%, memory = %v MB; want 5 and 20", r.CPUPercent, r.MemoryMB)
	}
	if len(r.RPCErrors) != 1 || r.RPCErrors["v1/b"] != 2 {
		t.Errorf("errors = %v, want v1/b 2", r.RPCErrors)
	}
	if len(r.RPC) != 1 || r.RPC[0].Name != "v1/a" || r.RPC[0].Count != 10 || !near(r.RPC[0].MeanMS, 50) || !near(r.RPC[0].P95MS, 95.5) {
		t.Errorf("RPC = %+v, want 10 calls of v1/a, mean 50 ms, p95 95.5 ms", r.RPC)
	}
	// Past the last bound the bound itself is all that is known.
	if len(r.Operations) != 1 || r.Operations[0].Name != "exec git" || !near(r.Operations[0].P95MS, 100) {
		t.Errorf("operations = %+v, want exec git with p95 100 ms", r.Operations)
	}
	var b strings.Builder
	if err := r.Write(&b); err != nil || !strings.Contains(b.String(), "RPC errors: v1/b 2") {
		t.Errorf("text = %q, %v", b.String(), err)
	}
}
