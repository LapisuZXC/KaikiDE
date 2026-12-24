package otlp_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/trace"
	"github.com/LapisuZXC/KaikiDE/internal/trace/otlp"
)

func TestExporterSendsOTLPJSON(t *testing.T) {
	t.Parallel()
	bodies := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies <- r.URL.Path + " " + r.Header.Get("Content-Type") + " " + string(b)
	}))
	defer srv.Close()

	e := otlp.New(srv.URL, "kaikid", "1.0")
	e.Record(trace.Span{
		Trace: [16]byte{1}, ID: [8]byte{2}, Parent: [8]byte{3}, Kind: "exec", Name: "git",
		Start: time.Unix(1, 5), Took: time.Second, Failed: true,
	})
	e.Flush(t.Context())

	want := `/v1/traces application/json {"resourceSpans":[{"resource":{"attributes":[` +
		`{"key":"service.name","value":{"stringValue":"kaikid"}},{"key":"service.version","value":{"stringValue":"1.0"}}]},` +
		`"scopeSpans":[{"spans":[{"traceId":"01000000000000000000000000000000","spanId":"0200000000000000",` +
		`"parentSpanId":"0300000000000000","name":"exec git","kind":3,"startTimeUnixNano":"1000000005",` +
		`"endTimeUnixNano":"2000000005","attributes":[{"key":"kaiki.kind","value":{"stringValue":"exec"}}],"status":{"code":2}}]}]}]}`
	if got := <-bodies; got != want {
		t.Errorf("sent\n%s\nwant\n%s", got, want)
	}
	if e.Lost() != 0 {
		t.Errorf("lost %d spans, want 0", e.Lost())
	}
}

func TestExporterCountsWhatAMissingStoreLoses(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	e := otlp.New(srv.URL, "kaikid", "1.0")
	e.Record(trace.Span{Name: "a"})
	e.Record(trace.Span{Name: "b"})
	e.Flush(t.Context())
	if e.Lost() != 2 {
		t.Errorf("lost %d spans, want 2", e.Lost())
	}
}

func TestRunSendsWhatIsRecordedLater(t *testing.T) {
	t.Parallel()
	sent := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent <- struct{}{} }))
	defer srv.Close()
	e := otlp.New(srv.URL, "kaikid", "1.0")
	go e.Run(t.Context())
	e.Record(trace.Span{Name: "a"})
	<-sent
	if e.Lost() != 0 {
		t.Errorf("lost %d spans, want none", e.Lost())
	}
}
