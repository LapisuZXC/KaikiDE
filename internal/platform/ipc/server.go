// Package ipc implements Unix domain socket transport (NDJSON JSON-RPC 2.0 + pub-sub) for kaiki.sock.
package ipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

const (
	subscriberQueueSize = 32
	writeTimeout        = 2 * time.Second
)

// HandlerFunc handles one server-side JSON-RPC method.
type HandlerFunc func(ctx context.Context, params json.RawMessage) (any, *protocol.RPCError)

// Observer hears about the server's work; a nil func is not called.
type Observer struct {
	// Request hears a request begin and returns the context to serve it with
	// and what to call at its end.
	Request   func(ctx context.Context, method string) (context.Context, func(method string, code int))
	Published func(topic protocol.Topic, lost int)
}

// Observe sets the observer; call it before Serve.
func (s *Server) Observe(o Observer) { s.observer = o }

// Connections returns the number of open client connections.
func (s *Server) Connections() int {
	s.subMu.RLock()
	defer s.subMu.RUnlock()
	return len(s.sessions)
}

// Server handles NDJSON JSON-RPC 2.0 requests and non-blocking pub-sub streams over a Unix socket.
type Server struct {
	sockPath string

	handlersMu sync.RWMutex
	handlers   map[string]HandlerFunc

	subMu       sync.RWMutex
	sessions    map[*connSession]struct{}
	ln          net.Listener
	cancelServe context.CancelFunc
	started     bool
	closing     bool
	droppedEvts atomic.Int64
	observer    Observer

	ready     chan struct{}
	readyOnce sync.Once
	serveDone chan struct{}
	wg        sync.WaitGroup
}

type connSession struct {
	conn    net.Conn
	writeMu sync.Mutex
	events  chan []byte
	topics  map[protocol.Topic]bool

	// lagMu guards lagged, the topics whose events were dropped since the
	// subscriber was last told to read them again.
	lagMu  sync.Mutex
	lagged []protocol.Topic
}

// NewServer creates a new IPC server bound to the given Unix socket path.
func NewServer(sockPath string) *Server {
	return &Server{
		sockPath:  sockPath,
		handlers:  make(map[string]HandlerFunc),
		sessions:  make(map[*connSession]struct{}),
		ready:     make(chan struct{}),
		serveDone: make(chan struct{}),
	}
}

// Ready returns a channel closed as soon as the Unix socket is listening.
func (s *Server) Ready() <-chan struct{} {
	return s.ready
}

// Handle registers a JSON-RPC method handler (for example `v1/ping`).
func (s *Server) Handle(method string, fn HandlerFunc) {
	s.handlersMu.Lock()
	s.handlers[method] = fn
	s.handlersMu.Unlock()
}

// Serve binds the Unix socket (cleaning stale sockets, 0600 perms) and serves clients until ctx cancel or Shutdown.
func (s *Server) Serve(ctx context.Context) error {
	ln, err := Listen(ctx, s.sockPath)
	if err != nil {
		return err
	}
	serveCtx, ok := s.registerListener(ctx, ln)
	if !ok {
		_ = ln.Close()
		_ = os.Remove(s.sockPath)
		return nil
	}

	stopWatch := context.AfterFunc(ctx, func() { s.beginClose() })
	defer func() {
		stopWatch()
		s.beginClose()
		s.wg.Wait()
		_ = os.Remove(s.sockPath)
		close(s.serveDone)
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if serveCtx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return fmt.Errorf("accept %s: %w", s.sockPath, err)
		}
		s.startSession(serveCtx, conn)
	}
}

// Shutdown stops the server, cancels active handlers, closes connections, and removes the socket.
func (s *Server) Shutdown(ctx context.Context) error {
	started := s.beginClose()
	if !started {
		return nil
	}
	select {
	case <-s.serveDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) registerListener(ctx context.Context, ln net.Listener) (context.Context, bool) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	if s.closing {
		return nil, false
	}
	serveCtx, cancel := context.WithCancel(ctx)
	s.ln = ln
	s.cancelServe = cancel
	s.started = true
	s.readyOnce.Do(func() { close(s.ready) })
	return serveCtx, true
}

func (s *Server) beginClose() bool {
	s.subMu.Lock()
	s.closing = true
	started := s.started
	ln := s.ln
	s.ln = nil
	cancel := s.cancelServe
	for sess := range s.sessions {
		_ = sess.conn.Close()
	}
	s.subMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
	return started
}

func (s *Server) startSession(ctx context.Context, conn net.Conn) {
	sess := &connSession{
		conn:   conn,
		events: make(chan []byte, subscriberQueueSize),
		topics: make(map[protocol.Topic]bool),
	}
	s.subMu.Lock()
	if s.closing {
		s.subMu.Unlock()
		_ = conn.Close()
		return
	}
	s.sessions[sess] = struct{}{}
	// Increment WaitGroup under subMu so wg.Add never races with wg.Wait after setting closing.
	s.wg.Add(1)
	s.subMu.Unlock()

	go func() {
		defer s.wg.Done()
		s.serveConn(ctx, sess)
	}()
}

func (s *Server) serveConn(ctx context.Context, sess *connSession) {
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		if err := sess.writeEvents(); err != nil {
			_ = sess.conn.Close()
		}
	}()

	defer func() {
		s.subMu.Lock()
		delete(s.sessions, sess)
		s.subMu.Unlock()
		// Close conn first so a stalled writer unblocks immediately instead of waiting for writeTimeout.
		_ = sess.conn.Close()
		close(sess.events)
		<-writerDone
	}()

	reader := bufio.NewReaderSize(sess.conn, 4096)
	for {
		line, err := readBoundedLine(reader, MaxLineBytes)
		if err != nil {
			if errors.Is(err, ErrLineTooLong) {
				_ = sess.writeResponse(protocol.NewErrorResponse(nil, protocol.CodeInvalidRequest, "request line exceeds 1 MiB limit", nil))
			}
			return
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		// A response that did not go out whole leaves half a line behind, so
		// nothing may follow it: the client reconnects to a clean stream.
		if err := s.handleLine(ctx, sess, line); err != nil {
			return
		}
	}
}

// handleLine answers one request line; its error is a failed write.
func (s *Server) handleLine(ctx context.Context, sess *connSession, line []byte) error {
	req, rpcErr := protocol.DecodeRequest(line)
	if rpcErr != nil {
		return sess.writeResponse(protocol.NewErrorResponse(req.ID, rpcErr.Code, rpcErr.Message, nil))
	}
	ctx, done := s.observeRequest(ctx, req.Method)
	resp := s.dispatchRequest(ctx, sess, req)
	done(resp)
	if len(req.ID) == 0 {
		return nil
	}
	return sess.writeResponse(resp)
}

func (s *Server) observeRequest(ctx context.Context, method string) (context.Context, func(protocol.Response)) {
	if s.observer.Request == nil {
		return ctx, func(protocol.Response) {}
	}
	ctx, done := s.observer.Request(ctx, method)
	return ctx, func(resp protocol.Response) {
		code := 0
		if resp.Error != nil {
			code = resp.Error.Code
		}
		// The name comes from the client: an unknown one would make a new series.
		if code == protocol.CodeMethodNotFound {
			method = "unknown"
		}
		done(method, code)
	}
}

func (s *Server) dispatchRequest(ctx context.Context, sess *connSession, req protocol.Request) protocol.Response {
	switch req.Method {
	case protocol.MethodSubscribe:
		return s.handleSubscribe(sess, req, true)
	case protocol.MethodUnsubscribe:
		return s.handleSubscribe(sess, req, false)
	}

	s.handlersMu.RLock()
	fn, ok := s.handlers[req.Method]
	s.handlersMu.RUnlock()
	if !ok {
		return protocol.NewErrorResponse(req.ID, protocol.CodeMethodNotFound, "unknown method: "+req.Method, nil)
	}
	res, rpcErr := fn(ctx, req.Params)
	if rpcErr != nil {
		return protocol.NewErrorResponse(req.ID, rpcErr.Code, rpcErr.Message, rpcErr.Data)
	}
	out, err := protocol.NewResultResponse(req.ID, res)
	if err != nil {
		return protocol.NewErrorResponse(req.ID, protocol.CodeInternalError, err.Error(), nil)
	}
	return out
}

func (sess *connSession) writeResponse(resp protocol.Response) error {
	line, err := protocol.EncodeLine(resp)
	if err != nil {
		return err
	}
	return sess.writeLine(line)
}

func (sess *connSession) writeLine(line []byte) error {
	sess.writeMu.Lock()
	defer sess.writeMu.Unlock()
	_ = sess.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	_, err := sess.conn.Write(line)
	return err
}
