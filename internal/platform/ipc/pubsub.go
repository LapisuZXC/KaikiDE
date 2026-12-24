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
	line, err := encodeEvent(topic, eventType, raw)
	if err != nil {
		return err
	}

	lost := 0
	s.subMu.RLock()
	for sess := range s.sessions {
		if !sess.topics[topic] {
			continue
		}
		if !sess.offer(topic, line) {
			s.droppedEvts.Add(1)
			lost++
		}
	}
	s.subMu.RUnlock()
	if s.observer.Published != nil {
		s.observer.Published(topic, lost)
	}
	return nil
}

func encodeEvent(topic protocol.Topic, eventType string, data json.RawMessage) ([]byte, error) {
	note, err := protocol.NewEventNotification(protocol.Event{
		Topic:     topic,
		Type:      eventType,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Data:      data,
	})
	if err != nil {
		return nil, err
	}
	return protocol.EncodeLine(note)
}

// offer queues an event, or drops it when the queue is full and remembers
// the topic. The lock covers both, so the writer cannot empty the queue and
// look for lost topics in between.
func (sess *connSession) offer(topic protocol.Topic, line []byte) bool {
	sess.lagMu.Lock()
	defer sess.lagMu.Unlock()
	select {
	case sess.events <- line:
		return true
	default:
		if !slices.Contains(sess.lagged, topic) {
			sess.lagged = append(sess.lagged, topic)
		}
		return false
	}
}

// takeLagged returns the topics that lost events once the queue is empty:
// asking the subscriber to read again while it is still behind would only
// add to its work.
func (sess *connSession) takeLagged() []protocol.Topic {
	sess.lagMu.Lock()
	defer sess.lagMu.Unlock()
	if len(sess.events) > 0 {
		return nil
	}
	topics := sess.lagged
	sess.lagged = nil
	return topics
}

// writeEvents sends the queued events until the queue closes, and after a
// drop one resync event per topic that lost any.
func (sess *connSession) writeEvents() error {
	for line := range sess.events {
		if err := sess.writeLine(line); err != nil {
			return err
		}
		for _, topic := range sess.takeLagged() {
			resync, err := encodeEvent(topic, protocol.EventTypeResync, nil)
			if err != nil {
				return err
			}
			if err := sess.writeLine(resync); err != nil {
				return err
			}
		}
	}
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

// HasSubscriber reports whether anyone listens to topic now.
func (s *Server) HasSubscriber(topic protocol.Topic) bool {
	s.subMu.RLock()
	defer s.subMu.RUnlock()
	for sess := range s.sessions {
		if sess.topics[topic] {
			return true
		}
	}
	return false
}
