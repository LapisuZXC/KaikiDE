package ipc_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func startTestServer(t *testing.T, sockPath string, setup func(*ipc.Server)) *ipc.Server {
	t.Helper()
	srv := ipc.NewServer(sockPath)
	if setup != nil {
		setup(srv)
	}
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ctx)
	}()
	select {
	case <-srv.Ready():
	case err := <-errCh:
		cancel()
		t.Fatalf("Serve exited before ready: %v", err)
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatalf("timed out waiting for server ready")
	}
	t.Cleanup(func() {
		cancel()
		if err := <-errCh; err != nil {
			t.Errorf("Serve cleanup err: %v", err)
		}
	})
	return srv
}

func TestServerRPCErrorsWireDataAndNotificationNoReply(t *testing.T) {
	t.Parallel()

	sock, err := ipc.SocketPath(t.TempDir())
	if err != nil {
		t.Fatalf("SocketPath: %v", err)
	}
	notified := make(chan struct{}, 1)
	startTestServer(t, sock, func(s *ipc.Server) {
		s.Handle("v1/ping", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			return protocol.PingResult{Version: "test", ProtocolVersion: "1.0", UptimeSec: 5}, nil
		})
		s.Handle("v1/fail", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			return nil, &protocol.RPCError{Code: -32001, Message: "missing item"}
		})
		s.Handle("v1/notify", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			notified <- struct{}{}
			return nil, nil
		})
	})

	info, err := os.Stat(sock)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %o (err=%v), want 0600", info.Mode().Perm(), err)
	}

	// Inspect raw v1/fail response: empty Data must not emit "data" on the wire.
	var d net.Dialer
	rawConn, err := d.DialContext(context.Background(), "unix", sock)
	if err != nil {
		t.Fatalf("dial raw: %v", err)
	}
	defer func() { _ = rawConn.Close() }()

	_, _ = rawConn.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"v1/fail"}` + "\n"))
	reader := bufio.NewReader(rawConn)
	failLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read fail response: %v", err)
	}
	if !strings.Contains(failLine, `"code":-32001`) || strings.Contains(failLine, `"data"`) {
		t.Errorf("raw fail response = %q, want code -32001 without data field", failLine)
	}

	// Notification without id runs without reply; subsequent id=2 request receives reply id=2.
	_, _ = rawConn.Write([]byte(`{"jsonrpc":"2.0","method":"v1/notify"}` + "\n"))
	_, _ = rawConn.Write([]byte(`{"jsonrpc":"2.0","id":2,"method":"v1/ping"}` + "\n"))
	<-notified
	pingLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(pingLine, `"id":2`) {
		t.Errorf("line after notification = (%q, %v), want id:2 response (no reply for notification)", pingLine, err)
	}
}

func TestStaleSocketDoubleStartSymlinkAndCanceledProbe(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	sock := filepath.Join(dir, "kaiki.sock")

	// Stale dead socket (ECONNREFUSED) is safely unlinked and reopened.
	var lc net.ListenConfig
	staleLn, err := lc.Listen(context.Background(), "unix", sock)
	if err != nil {
		t.Fatalf("create stale socket: %v", err)
	}
	if ul, ok := staleLn.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	_ = staleLn.Close()

	startTestServer(t, sock, nil)

	// Second server on a live socket receives ErrAlreadyRunning.
	if err := ipc.NewServer(sock).Serve(context.Background()); !errors.Is(err, ipc.ErrAlreadyRunning) {
		t.Errorf("duplicate Serve err = %v, want ErrAlreadyRunning", err)
	}

	// A canceled context on second server startup must never unlink a live socket.
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ipc.NewServer(sock).Serve(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled Serve err = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(sock); err != nil {
		t.Errorf("canceled probe deleted live socket: %v", err)
	}

	// Regular files and symlinks at the socket path are never removed.
	assertRejectsNonSocket(t, filepath.Join(dir, "not-a-socket"), false)
	assertRejectsNonSocket(t, filepath.Join(dir, "link-to-sock"), true)
}

func assertRejectsNonSocket(t *testing.T, path string, symlink bool) {
	t.Helper()
	if symlink {
		if err := os.Symlink("/tmp/nowhere", path); err != nil {
			t.Fatalf("create symlink: %v", err)
		}
	} else if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write regular file: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := ipc.NewServer(path).Serve(ctx); !errors.Is(err, ipc.ErrInvalidSocket) {
		t.Errorf("Serve(%s) err = %v, want ErrInvalidSocket", path, err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Errorf("non-socket %s was unexpectedly removed", path)
	}
}

func TestServerShutdownCancelsInFlightHandlerAndRemovesSocket(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	inHandler := make(chan struct{})
	handlerCanceled := make(chan struct{})

	srv := ipc.NewServer(sock)
	srv.Handle("v1/slow", func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		close(inHandler)
		<-ctx.Done()
		close(handlerCanceled)
		return nil, &protocol.RPCError{Code: -32003, Message: "shutting down"}
	})

	serveErrCh := make(chan error, 1)
	go func() { serveErrCh <- srv.Serve(context.Background()) }()
	<-srv.Ready()

	c, err := ipc.Dial(context.Background(), sock)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer func() { _ = c.Close() }()

	go func() {
		_ = c.Call(context.Background(), "v1/slow", nil, nil)
	}()
	<-inHandler

	shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	<-handlerCanceled
	if err := <-serveErrCh; err != nil {
		t.Errorf("Serve return err: %v", err)
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Errorf("socket still exists after Shutdown returned")
	}
}

func TestOversizedLineRejectedSafely(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	startTestServer(t, sock, func(s *ipc.Server) {
		s.Handle("v1/ping", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			return map[string]bool{"ok": true}, nil
		})
	})

	var d net.Dialer
	rawConn, err := d.DialContext(context.Background(), "unix", sock)
	if err != nil {
		t.Fatalf("dial raw: %v", err)
	}
	defer func() { _ = rawConn.Close() }()

	oversized := `{"jsonrpc":"2.0","id":1,"method":"v1/ping","params":"` + strings.Repeat("a", ipc.MaxLineBytes+64) + `"}` + "\n"
	_, _ = rawConn.Write([]byte(oversized))
	_ = rawConn.SetReadDeadline(time.Now().Add(time.Second))
	line, err := bufio.NewReader(rawConn).ReadString('\n')
	if err != nil || !strings.Contains(line, "-32600") || !strings.Contains(line, "1 MiB limit") {
		t.Errorf("oversized response = (%q, %v), want -32600 1 MiB limit", line, err)
	}

	c, err := ipc.Dial(context.Background(), sock)
	if err != nil {
		t.Fatalf("Dial after oversized: %v", err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Call(context.Background(), "v1/ping", nil, nil); err != nil {
		t.Errorf("server unhealthy after oversized line: %v", err)
	}
}

// A response cut short by a reader that stalled leaves half a line on the
// wire: anything written after it would be glued to that half, so the
// connection ends there.
func TestServerClosesConnectionAfterTornResponse(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	next := make(chan struct{}, 1)
	startTestServer(t, sock, func(s *ipc.Server) {
		s.Handle("v1/big", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			return strings.Repeat("a", 8<<20), nil // far over any socket buffer
		})
		s.Handle("v1/next", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			next <- struct{}{}
			return "late", nil
		})
	})
	var d net.Dialer
	conn, err := d.DialContext(context.Background(), "unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"v1/big"}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"v1/next"}` + "\n")); err != nil {
		t.Fatal(err)
	}

	// Blank lines are ignored, so writing them shows when the server is gone.
	probe := time.NewTicker(20 * time.Millisecond)
	defer probe.Stop()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case <-next:
			t.Fatal("the server went on answering after a torn response")
		case <-deadline:
			t.Fatal("the connection is still open after a torn response")
		case <-probe.C:
			if _, err := conn.Write([]byte("\n")); err != nil {
				return
			}
		}
	}
}
