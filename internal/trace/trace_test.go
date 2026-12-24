package trace_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

func TestSpansNestAndReportFailure(t *testing.T) {
	t.Parallel()
	var got []trace.Span
	ctx := trace.WithRecorder(context.Background(), func(s trace.Span) { got = append(got, s) })

	rootCtx, root := trace.Start(ctx, "rpc", "v1/x")
	_, child := trace.Start(rootCtx, "exec", "git")
	child.End(errors.New("exit 1"))
	root.Rename("unknown")
	root.End(nil)
	_, other := trace.Start(ctx, "job", "tick")
	other.End(nil)

	if len(got) != 3 {
		t.Fatalf("recorded %d spans, want 3", len(got))
	}
	c, r, o := got[0], got[1], got[2]
	if c.Name != "git" || !c.Failed || c.Parent != r.ID || c.Trace != r.Trace {
		t.Errorf("child = %+v, want a failed git inside %+v", c, r)
	}
	if r.Name != "unknown" || r.Failed || r.Parent != [8]byte{} {
		t.Errorf("root = %+v", r)
	}
	if o.Trace == r.Trace {
		t.Error("two operations that are not nested share a trace")
	}
}

func TestWithoutARecorderNothingHappens(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	got, op := trace.Start(ctx, "exec", "git")
	op.Rename("x")
	op.End(nil)
	if got != ctx || op != nil {
		t.Errorf("Start = %v, %v; want the same context and no operation", got, op)
	}
}
