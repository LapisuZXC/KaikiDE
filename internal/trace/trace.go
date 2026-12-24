// Package trace times the operations inside kaikid and how they nest. Without
// a recorder in the context, which only a monitored kaikid has (ADR-0012), an
// operation costs one context lookup.
package trace

import (
	"context"
	"encoding/binary"
	"math/rand/v2"
	"time"
)

// Span is one finished operation. Kind and Name come from short fixed lists:
// they become metric labels.
type Span struct {
	Trace      [16]byte
	ID, Parent [8]byte // Parent is zero in the first span of a trace.
	Kind, Name string
	Start      time.Time
	Took       time.Duration
	Failed     bool
}

// Recorder receives every finished span; several goroutines call it.
type Recorder func(Span)

type (
	recorderKey struct{}
	spanKey     struct{}
)

// WithRecorder returns a context whose operations go to rec.
func WithRecorder(ctx context.Context, rec Recorder) context.Context {
	return context.WithValue(ctx, recorderKey{}, rec)
}

// Op is a running operation. A nil Op, which Start returns without a recorder,
// ignores its calls.
type Op struct {
	rec  Recorder
	span Span
}

// Start begins an operation inside the one ctx carries, or a new trace.
func Start(ctx context.Context, kind, name string) (context.Context, *Op) {
	rec, _ := ctx.Value(recorderKey{}).(Recorder)
	if rec == nil {
		return ctx, nil
	}
	op := &Op{rec: rec, span: Span{ID: newID(), Kind: kind, Name: name, Start: time.Now()}}
	if parent, ok := ctx.Value(spanKey{}).(*Op); ok {
		op.span.Trace, op.span.Parent = parent.span.Trace, parent.span.ID
	} else {
		a, b := newID(), newID()
		copy(op.span.Trace[:8], a[:])
		copy(op.span.Trace[8:], b[:])
	}
	return context.WithValue(ctx, spanKey{}, op), op
}

// Rename changes the name, for one that is only known at the end.
func (o *Op) Rename(name string) {
	if o != nil {
		o.span.Name = name
	}
}

// End finishes the operation. The error's text is not kept: it can hold paths.
func (o *Op) End(err error) {
	if o == nil {
		return
	}
	o.span.Took = time.Since(o.span.Start)
	o.span.Failed = err != nil
	o.rec(o.span)
}

func newID() (id [8]byte) {
	binary.BigEndian.PutUint64(id[:], rand.Uint64()|1) //nolint:gosec // an identifier, not a secret; |1 keeps it from being zero, which means "none"
	return id
}
