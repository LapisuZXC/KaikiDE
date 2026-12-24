// Package otlp sends spans to a trace store as OpenTelemetry JSON over HTTP.
package otlp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

const (
	queueSize   = 4096
	batchSize   = 512
	flushEvery  = time.Second
	sendTimeout = 2 * time.Second
)

// Exporter queues spans and sends them in batches.
type Exporter struct {
	url     string
	service string
	version string
	client  *http.Client
	queue   chan trace.Span
	// waiting has a token while Run has spans to send.
	waiting chan struct{}
	lost    atomic.Int64
}

// New returns an exporter for an OTLP/HTTP endpoint such as http://127.0.0.1:4318.
func New(endpoint, service, version string) *Exporter {
	return &Exporter{
		url: endpoint + "/v1/traces", service: service, version: version,
		client: &http.Client{Timeout: sendTimeout}, queue: make(chan trace.Span, queueSize),
		waiting: make(chan struct{}, 1),
	}
}

// Record queues a span. It never waits: a full queue loses the span.
func (e *Exporter) Record(s trace.Span) {
	select {
	case e.queue <- s:
		select {
		case e.waiting <- struct{}{}:
		default:
		}
	default:
		e.lost.Add(1)
	}
}

// Lost returns how many spans did not reach the store.
func (e *Exporter) Lost() int64 { return e.lost.Load() }

// Run sends spans until ctx ends. Flush sends what comes after. It sleeps while
// there are none, so tracing does not wake an idle kaikid it is there to measure.
func (e *Exporter) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-e.waiting:
		}
		select { // let a batch gather
		case <-ctx.Done():
			return
		case <-time.After(flushEvery):
		}
		e.Flush(ctx)
	}
}

// Flush sends the queued spans.
func (e *Exporter) Flush(ctx context.Context) {
	for len(e.queue) > 0 {
		batch := make([]trace.Span, 0, min(len(e.queue), batchSize))
		for len(batch) < cap(batch) {
			batch = append(batch, <-e.queue)
		}
		if err := e.send(ctx, batch); err != nil {
			// The store is optional and may start later: drop, do not pile up.
			e.lost.Add(int64(len(batch)))
			return
		}
	}
}

func (e *Exporter) send(ctx context.Context, batch []trace.Span) error {
	body, err := json.Marshal(e.encode(batch))
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s", errRefused, resp.Status)
	}
	return nil
}
