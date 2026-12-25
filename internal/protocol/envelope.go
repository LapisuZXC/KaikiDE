// Package protocol defines the versioned NDJSON contract (JSON-RPC 2.0 + subscriptions) for kaiki.sock (ADR-0002).
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Protocol version and JSON-RPC envelope version constants.
const (
	JSONRPCVersion  = "2.0"
	ProtocolVersion = "1.0"
)

// Standard JSON-RPC 2.0 error codes and KaikiDE domain error codes.
const (
	CodeParseError       = -32700
	CodeInvalidRequest   = -32600
	CodeMethodNotFound   = -32601
	CodeInvalidParams    = -32602
	CodeInternalError    = -32603
	CodeNotFound         = -32001
	CodeValidationFailed = -32002
	CodeUnavailable      = -32003
	// CodePlanChanged refuses a run because its plan is not the one shown.
	CodePlanChanged = -32004
)

// ErrInvalidLine reports invalid NDJSON framing during encoding.
var ErrInvalidLine = errors.New("invalid ndjson line")

// RPCError represents a standard JSON-RPC 2.0 error object and implements error.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error returns a human-readable description of the RPC error.
func (e *RPCError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("rpc error %d: %s", e.Code, e.Message)
}

// Request describes an incoming JSON-RPC 2.0 request (missing id is a notification).
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response describes a JSON-RPC 2.0 response holding either result or error.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// Notification describes a server push notification (strictly without id).
type Notification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// NewRequest builds a JSON-RPC 2.0 request with a numeric id and marshaled params.
func NewRequest(id int64, method string, params any) (Request, error) {
	idRaw, err := json.Marshal(id)
	if err != nil {
		return Request{}, fmt.Errorf("marshal request id: %w", err)
	}
	var paramsRaw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return Request{}, fmt.Errorf("marshal request params: %w", err)
		}
		paramsRaw = b
	}
	return Request{
		JSONRPC: JSONRPCVersion,
		ID:      idRaw,
		Method:  method,
		Params:  paramsRaw,
	}, nil
}

// NewResultResponse builds a success JSON-RPC 2.0 response.
func NewResultResponse(id json.RawMessage, result any) (Response, error) {
	b, err := json.Marshal(result)
	if err != nil {
		return Response{}, fmt.Errorf("marshal response result: %w", err)
	}
	return Response{
		JSONRPC: JSONRPCVersion,
		ID:      normalizeID(id),
		Result:  b,
	}, nil
}

// NewErrorResponse builds a JSON-RPC 2.0 error response without emitting `"data":null` when data is empty.
func NewErrorResponse(id json.RawMessage, code int, message string, data any) Response {
	rawData := encodeErrorData(data)
	return Response{
		JSONRPC: JSONRPCVersion,
		ID:      normalizeID(id),
		Error: &RPCError{
			Code:    code,
			Message: message,
			Data:    rawData,
		},
	}
}

func encodeErrorData(data any) json.RawMessage {
	if data == nil {
		return nil
	}
	if raw, ok := data.(json.RawMessage); ok {
		if len(bytes.TrimSpace(raw)) == 0 {
			return nil
		}
		return raw
	}
	b, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	return b
}

// EncodeEvent serializes an event with its data into the line of a `v1/event`
// JSON-RPC 2.0 notification. The envelope is encoded together with the data:
// wrapping data that is encoded already would read all of it again for every
// layer, and the notification state can be close to a mebibyte.
func EncodeEvent(topic Topic, eventType string, at time.Time, data any) ([]byte, error) {
	type params struct {
		Topic     Topic  `json:"topic"`
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Data      any    `json:"data,omitempty"`
	}
	return EncodeLine(struct {
		JSONRPC string `json:"jsonrpc"`
		Method  string `json:"method"`
		Params  params `json:"params"`
	}{JSONRPCVersion, MethodEvent, params{topic, eventType, at.UTC().Format(time.RFC3339Nano), data}})
}

// DecodeRequest parses and validates one NDJSON JSON-RPC 2.0 request line.
// Preserves a valid Request.ID on structural errors so callers can emit `-32600`.
func DecodeRequest(line []byte) (Request, *RPCError) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return Request{}, &RPCError{Code: CodeParseError, Message: "invalid JSON"}
	}
	if trimmed[0] != '{' {
		return Request{}, &RPCError{Code: CodeInvalidRequest, Message: "request must be a JSON object"}
	}
	var req Request
	if err := json.Unmarshal(trimmed, &req); err != nil {
		return Request{}, &RPCError{Code: CodeInvalidRequest, Message: "invalid request fields: " + err.Error()}
	}
	if err := validateRequestID(req.ID); err != nil {
		return Request{}, err
	}
	if req.JSONRPC != JSONRPCVersion {
		return Request{ID: req.ID}, &RPCError{Code: CodeInvalidRequest, Message: "jsonrpc must be \"2.0\""}
	}
	if req.Method == "" {
		return Request{ID: req.ID}, &RPCError{Code: CodeInvalidRequest, Message: "method is required"}
	}
	return req, nil
}

func validateRequestID(raw json.RawMessage) *RPCError {
	if len(raw) == 0 {
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var str string
	if json.Unmarshal(trimmed, &str) == nil {
		return nil
	}
	var num int64
	if json.Unmarshal(trimmed, &num) == nil {
		return nil
	}
	return &RPCError{Code: CodeInvalidRequest, Message: "id must be an integer, string, or null"}
}

// EncodeLine serializes a value into a compact NDJSON line terminated by '\n'.
func EncodeLine(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode ndjson: %w", err)
	}
	if bytes.ContainsAny(b, "\r\n") {
		return nil, fmt.Errorf("%w: encoded JSON contains raw newline", ErrInvalidLine)
	}
	return append(b, '\n'), nil
}

func normalizeID(id json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(id)) == 0 {
		return json.RawMessage("null")
	}
	return id
}
