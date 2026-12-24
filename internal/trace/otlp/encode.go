package otlp

import (
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

var errRefused = errors.New("the trace store refused the spans")

// The OTLP/JSON shape: https://opentelemetry.io/docs/specs/otlp/#json-protobuf-encoding
type (
	payload struct {
		ResourceSpans []resourceSpans `json:"resourceSpans"`
	}
	resourceSpans struct {
		Resource   resource     `json:"resource"`
		ScopeSpans []scopeSpans `json:"scopeSpans"`
	}
	resource struct {
		Attributes []attribute `json:"attributes"`
	}
	scopeSpans struct {
		Spans []span `json:"spans"`
	}
	span struct {
		TraceID      string      `json:"traceId"`
		SpanID       string      `json:"spanId"`
		ParentSpanID string      `json:"parentSpanId,omitempty"`
		Name         string      `json:"name"`
		Kind         int         `json:"kind"`
		Start        string      `json:"startTimeUnixNano"`
		End          string      `json:"endTimeUnixNano"`
		Attributes   []attribute `json:"attributes"`
		Status       status      `json:"status"`
	}
	attribute struct {
		Key   string `json:"key"`
		Value value  `json:"value"`
	}
	value struct {
		String string `json:"stringValue"`
	}
	status struct {
		Code int `json:"code,omitempty"`
	}
)

// Values of the OTLP enums SpanKind and StatusCode.
const (
	kindInternal = 1
	kindServer   = 2
	kindClient   = 3
	statusError  = 2
)

func (e *Exporter) encode(batch []trace.Span) payload {
	spans := make([]span, 0, len(batch))
	for _, s := range batch {
		out := span{
			TraceID: hex.EncodeToString(s.Trace[:]), SpanID: hex.EncodeToString(s.ID[:]),
			Name: spanName(s), Kind: spanKind(s.Kind),
			Start:      strconv.FormatInt(s.Start.UnixNano(), 10),
			End:        strconv.FormatInt(s.Start.Add(s.Took).UnixNano(), 10),
			Attributes: []attribute{text("kaiki.kind", s.Kind)},
		}
		if s.Parent != [8]byte{} {
			out.ParentSpanID = hex.EncodeToString(s.Parent[:])
		}
		if s.Failed {
			out.Status.Code = statusError
		}
		spans = append(spans, out)
	}
	return payload{ResourceSpans: []resourceSpans{{
		Resource:   resource{Attributes: []attribute{text("service.name", e.service), text("service.version", e.version)}},
		ScopeSpans: []scopeSpans{{Spans: spans}},
	}}}
}

func text(key, val string) attribute { return attribute{Key: key, Value: value{String: val}} }

// spanName leaves an RPC its method and says for the rest what they are.
func spanName(s trace.Span) string {
	if s.Kind == "rpc" {
		return s.Name
	}
	return s.Kind + " " + s.Name
}

func spanKind(kind string) int {
	switch kind {
	case "rpc":
		return kindServer
	case "exec", "hyprland":
		return kindClient
	default:
		return kindInternal
	}
}
