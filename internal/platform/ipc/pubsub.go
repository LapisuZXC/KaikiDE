package ipc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// DroppedEvents returns the number of events dropped due to slow-subscriber buffer overflow.
func (s *Server) DroppedEvents() int64 {
	return s.droppedEvts.Load()
}

// Publish broadcasts an event to all subscribers without blocking on slow connections.
func (s *Server) Publish(topic protocol.Topic, eventType string, data any) error {
	if !protocol.ValidTopic(topic) {
		return fmt.Errorf("%w: unknown topic %q", ErrProtocol, topic)
	}
	if strings.TrimSpace(eventType) == "" {
		return fmt.Errorf("%w: event type is required", ErrProtocol)
	}
	var raw json.RawMessage
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return fmt.Errorf("marshal event data: %w", err)
		}
		raw = b
	}
	note, err := protocol.NewEventNotification(protocol.Event{
		Topic:     topic,
		Type:      eventType,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Data:      raw,
	})
	if err != nil {
		return err
	}
	line, err := protocol.EncodeLine(note)
	if err != nil {
		return err
	}

	s.subMu.RLock()
	for sess := range s.sessions {
		if !sess.topics[topic] {
			continue
		}
		select {
		case sess.events <- line:
		default:
			s.droppedEvts.Add(1)
		}
	}
	s.subMu.RUnlock()
	return nil
}

func (s *Server) handleSubscribe(sess *connSession, req protocol.Request, add bool) protocol.Response {
	trimmed := bytes.TrimSpace(req.Params)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "subscribe params must be a JSON object", nil)
	}
	var params protocol.SubscribeParams
	if err := json.Unmarshal(trimmed, &params); err != nil {
		return protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, "invalid subscribe params: "+err.Error(), nil)
	}
	for _, t := range params.Topics {
		if !protocol.ValidTopic(t) {
			return protocol.NewErrorResponse(req.ID, protocol.CodeInvalidParams, fmt.Sprintf("unknown topic %q", t), nil)
		}
	}

	s.subMu.Lock()
	for _, t := range params.Topics {
		if add {
			sess.topics[t] = true
		} else {
			delete(sess.topics, t)
		}
	}
	active := make([]protocol.Topic, 0, len(sess.topics))
	for t := range sess.topics {
		active = append(active, t)
	}
	s.subMu.Unlock()
	slices.Sort(active)

	out, err := protocol.NewResultResponse(req.ID, protocol.SubscribeResult{Topics: active})
	if err != nil {
		return protocol.NewErrorResponse(req.ID, protocol.CodeInternalError, err.Error(), nil)
	}
	return out
}
