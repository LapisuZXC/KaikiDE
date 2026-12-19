package ipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// Client implements an NDJSON JSON-RPC 2.0 client over kaiki.sock.
// After canceling a context mid-Call, close and reconnect the Client
// to avoid NDJSON stream desynchronization.
type Client struct {
	conn   net.Conn
	reader *bufio.Reader
	mu     sync.Mutex
	nextID atomic.Int64
}

// Subscription represents an active `v1/event` server subscription.
// While Subscription reads events, use a separate Client for concurrent RPC calls.
type Subscription struct {
	client *Client
	topics []protocol.Topic
}

// Dial connects to the kaiki.sock Unix domain socket while respecting ctx.
func Dial(ctx context.Context, sockPath string) (*Client, error) {
	if sockPath == "" {
		return nil, fmt.Errorf("%w: empty socket path", ErrInvalidSocket)
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", sockPath, err)
	}
	return &Client{
		conn:   conn,
		reader: bufio.NewReaderSize(conn, 4096),
	}, nil
}

// Close closes the client connection.
func (c *Client) Close() error {
	return c.conn.Close()
}

// Call sends a single JSON-RPC 2.0 request and decodes result into dst (if dst != nil).
func (c *Client) Call(ctx context.Context, method string, params, dst any) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	id := c.nextID.Add(1)
	req, err := protocol.NewRequest(id, method, params)
	if err != nil {
		return err
	}
	line, err := protocol.EncodeLine(req)
	if err != nil {
		return err
	}

	stopCancel := applyContextDeadline(ctx, c.conn)
	defer stopCancel()

	if _, err := c.conn.Write(line); err != nil {
		return mapCtxErr(ctx, fmt.Errorf("write %s: %w", method, err))
	}
	return c.readMatchingResponse(ctx, req.ID, dst)
}

// Subscribe registers a `v1/subscribe` stream on the server and returns a Subscription.
func (c *Client) Subscribe(ctx context.Context, topics []protocol.Topic) (*Subscription, error) {
	var subRes protocol.SubscribeResult
	if err := c.Call(ctx, protocol.MethodSubscribe, protocol.SubscribeParams{Topics: topics}, &subRes); err != nil {
		return nil, err
	}
	return &Subscription{client: c, topics: subRes.Topics}, nil
}

// Topics returns the server-confirmed list of subscribed topics.
func (s *Subscription) Topics() []protocol.Topic {
	return s.topics
}

// Next reads the next `v1/event` notification, aborting promptly when ctx is canceled.
func (s *Subscription) Next(ctx context.Context) (protocol.Event, error) {
	s.client.mu.Lock()
	defer s.client.mu.Unlock()

	stopCancel := applyContextDeadline(ctx, s.client.conn)
	defer stopCancel()

	for {
		if err := ctx.Err(); err != nil {
			return protocol.Event{}, err
		}
		ev, ok, err := s.client.readNextEvent(ctx)
		if err != nil {
			return protocol.Event{}, err
		}
		if ok {
			return ev, nil
		}
	}
}

func (c *Client) readNextEvent(ctx context.Context) (protocol.Event, bool, error) {
	line, err := readBoundedLine(c.reader, MaxLineBytes)
	if err != nil {
		if ctx.Err() != nil {
			return protocol.Event{}, false, ctx.Err()
		}
		if errors.Is(err, io.EOF) {
			return protocol.Event{}, false, io.EOF
		}
		return protocol.Event{}, false, fmt.Errorf("read event: %w", err)
	}
	return decodeEventNotification(line)
}

func (c *Client) readMatchingResponse(ctx context.Context, wantID json.RawMessage, dst any) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := readBoundedLine(c.reader, MaxLineBytes)
		if err != nil {
			return mapCtxErr(ctx, fmt.Errorf("read response: %w", err))
		}
		done, err := parseResponseFrame(line, wantID, dst)
		if done || err != nil {
			return err
		}
	}
}

func parseResponseFrame(line []byte, wantID json.RawMessage, dst any) (bool, error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return false, nil
	}
	var msg struct {
		JSONRPC string             `json:"jsonrpc"`
		ID      json.RawMessage    `json:"id"`
		Method  string             `json:"method"`
		Result  json.RawMessage    `json:"result"`
		Error   *protocol.RPCError `json:"error"`
	}
	if err := json.Unmarshal(trimmed, &msg); err != nil {
		return true, fmt.Errorf("%w: decode response: %w", ErrProtocol, err)
	}
	if msg.JSONRPC != protocol.JSONRPCVersion {
		return true, fmt.Errorf("%w: unexpected jsonrpc version %q", ErrProtocol, msg.JSONRPC)
	}
	// Skip server push notifications (without id) if the connection already holds a subscription.
	if len(msg.ID) == 0 && msg.Method != "" {
		return false, nil
	}
	return matchResponseIDAndDecode(msg.ID, wantID, msg.Result, msg.Error, dst)
}

func matchResponseIDAndDecode(rawID, wantID, result json.RawMessage, rpcErr *protocol.RPCError, dst any) (bool, error) {
	idBytes := bytes.TrimSpace(rawID)
	wantBytes := bytes.TrimSpace(wantID)
	if !bytes.Equal(idBytes, wantBytes) && !bytes.Equal(idBytes, []byte("null")) {
		return true, fmt.Errorf("%w: response id %s does not match request id %s", ErrProtocol, string(rawID), string(wantID))
	}
	if rpcErr != nil {
		return true, rpcErr
	}
	if !bytes.Equal(idBytes, wantBytes) {
		return true, fmt.Errorf("%w: unexpected null id in success response", ErrProtocol)
	}
	if len(result) == 0 {
		return true, fmt.Errorf("%w: response missing both result and error", ErrProtocol)
	}
	return true, decodeResult(result, dst)
}

func decodeResult(raw json.RawMessage, dst any) error {
	if dst == nil {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%w: decode result: %w", ErrProtocol, err)
	}
	return nil
}

func decodeEventNotification(line []byte) (protocol.Event, bool, error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return protocol.Event{}, false, nil
	}
	var note protocol.Notification
	if err := json.Unmarshal(trimmed, &note); err != nil {
		return protocol.Event{}, false, fmt.Errorf("%w: decode notification: %w", ErrProtocol, err)
	}
	if note.Method != protocol.MethodEvent {
		return protocol.Event{}, false, nil
	}
	var ev protocol.Event
	if err := json.Unmarshal(note.Params, &ev); err != nil {
		return protocol.Event{}, false, fmt.Errorf("%w: decode event params: %w", ErrProtocol, err)
	}
	return ev, true, nil
}

func applyContextDeadline(ctx context.Context, conn net.Conn) func() {
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Time{})
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(done)
		_ = conn.SetDeadline(time.Now())
	})
	return func() {
		if !stop() {
			<-done
		}
		_ = conn.SetDeadline(time.Time{})
	}
}

func mapCtxErr(ctx context.Context, fallback error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fallback
}
