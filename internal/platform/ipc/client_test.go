package ipc_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func TestClientCallSuccessErrorsAndMidFlightCancel(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	inBlock := make(chan struct{})
	release := make(chan struct{})
	startTestServer(t, sock, func(s *ipc.Server) {
		s.Handle("v1/ping", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			return protocol.PingResult{Version: "test", ProtocolVersion: "1.0", UptimeSec: 9}, nil
		})
		s.Handle("v1/block", func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			close(inBlock)
			select {
			case <-release:
			case <-ctx.Done():
			}
			return map[string]bool{"ok": true}, nil
		})
	})
	defer close(release)

	c, err := ipc.Dial(context.Background(), sock)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer func() { _ = c.Close() }()

	var ping protocol.PingResult
	if err := c.Call(context.Background(), "v1/ping", nil, &ping); err != nil {
		t.Fatalf("Call ping: %v", err)
	}
	if ping.Version != "test" || ping.ProtocolVersion != "1.0" || ping.UptimeSec != 9 {
		t.Errorf("ping = %+v", ping)
	}
	assertRPCErrorCode(t, c.Call(context.Background(), "v1/unknown", nil, nil), -32601)

	// Canceling context mid-flight immediately aborts Call.
	callCtx, cancelCall := context.WithCancel(context.Background())
	callErrCh := make(chan error, 1)
	go func() {
		callErrCh <- c.Call(callCtx, "v1/block", nil, nil)
	}()
	<-inBlock
	cancelCall()
	if err := <-callErrCh; !errors.Is(err, context.Canceled) {
		t.Errorf("mid-flight canceled Call err = %v, want context.Canceled", err)
	}
}

func TestPubSubDeliveryAndCancel(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	srv := startTestServer(t, sock, nil)

	if err := srv.Publish("pomodoro", "", nil); !errors.Is(err, ipc.ErrProtocol) {
		t.Errorf("Publish empty eventType err = %v, want ErrProtocol", err)
	}

	fastClient, err := ipc.Dial(context.Background(), sock)
	if err != nil {
		t.Fatalf("Dial fast client: %v", err)
	}
	defer func() { _ = fastClient.Close() }()

	sub, err := fastClient.Subscribe(context.Background(), []protocol.Topic{"pomodoro"})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	if len(sub.Topics()) != 1 || sub.Topics()[0] != "pomodoro" {
		t.Fatalf("Topics = %v, want [pomodoro]", sub.Topics())
	}

	for range 3 {
		if err := srv.Publish("pomodoro", "tick", protocol.WaybarPayload{Text: "24:59"}); err != nil {
			t.Fatalf("Publish: %v", err)
		}
	}
	assertReceiveTicks(t, sub, 3)

	// A canceled context immediately stops Next even when events remain buffered.
	_ = srv.Publish("pomodoro", "buffered", nil)
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sub.Next(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Errorf("Next(canceled) err = %v, want context.Canceled", err)
	}
}

func assertReceiveTicks(t *testing.T, sub *ipc.Subscription, n int) {
	t.Helper()
	for i := range n {
		ev, err := sub.Next(context.Background())
		if err != nil || ev.Topic != "pomodoro" || ev.Type != "tick" {
			t.Fatalf("event[%d] = (%+v, %v)", i, ev, err)
		}
	}
}

func TestSlowSubscriberDropsWithoutBlocking(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	srv := startTestServer(t, sock, nil)

	slowConn := openSlowSubscriber(t, sock, "pomodoro")
	defer func() { _ = slowConn.Close() }()

	bigPayload := map[string]string{"pad": strings.Repeat("x", 16384)}
	start := time.Now()
	for range 80 {
		if err := srv.Publish("pomodoro", "burst", bigPayload); err != nil {
			t.Fatalf("Publish burst: %v", err)
		}
	}
	if time.Since(start) > time.Second {
		t.Errorf("Publish blocked on slow subscriber: took %v", time.Since(start))
	}
	if srv.DroppedEvents() == 0 {
		t.Errorf("expected DroppedEvents() > 0 for stalled subscriber, got 0")
	}
}

// A subscriber that lost events is told so once it caught up: the topics that
// lost any, after everything that was still queued.
func TestLaggingSubscriberIsToldToReadAgain(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	srv := startTestServer(t, sock, nil)

	slowConn := openSlowSubscriber(t, sock, "pomodoro", "notify")
	defer func() { _ = slowConn.Close() }()

	if err := srv.Publish("pomodoro", "burst", nil); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	bigPayload := map[string]string{"pad": strings.Repeat("x", 16384)}
	for range 80 {
		if err := srv.Publish("notify", "burst", bigPayload); err != nil {
			t.Fatalf("Publish burst: %v", err)
		}
	}
	dropped := int(srv.DroppedEvents())
	if dropped == 0 {
		t.Fatal("no event was dropped: the test shows nothing")
	}

	reader := bufio.NewReader(slowConn)
	for i := range 1 + 80 - dropped {
		if ev := readRawEvent(t, slowConn, reader); ev.Type != "burst" {
			t.Fatalf("event[%d] = %s/%s, want a burst", i, ev.Topic, ev.Type)
		}
	}
	if ev := readRawEvent(t, slowConn, reader); ev.Topic != "notify" || ev.Type != "resync" || len(ev.Data) != 0 {
		t.Fatalf("after the queue: %s/%s with data %q, want notify/resync without data", ev.Topic, ev.Type, ev.Data)
	}

	// Told once: what follows is ordinary events.
	if err := srv.Publish("notify", "state", nil); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if ev := readRawEvent(t, slowConn, reader); ev.Topic != "notify" || ev.Type != "state" {
		t.Fatalf("after the resync: %s/%s, want notify/state", ev.Topic, ev.Type)
	}
}

func readRawEvent(t *testing.T, conn net.Conn, reader *bufio.Reader) protocol.Event {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	line, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatalf("read event: %v", err)
	}
	var note struct {
		Params protocol.Event `json:"params"`
	}
	if err := json.Unmarshal(line, &note); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	return note.Params
}

func TestConcurrentRPCCallsAndUnsubscribe(t *testing.T) {
	t.Parallel()

	sock := filepath.Join(t.TempDir(), "kaiki.sock")
	startTestServer(t, sock, func(s *ipc.Server) {
		s.Handle("v1/ping", func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			return protocol.PingResult{Version: "ok", ProtocolVersion: "1.0"}, nil
		})
	})

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := ipc.Dial(context.Background(), sock)
			if err != nil {
				t.Errorf("Dial: %v", err)
				return
			}
			defer func() { _ = c.Close() }()
			var sub protocol.SubscribeResult
			if err := c.Call(context.Background(), "v1/subscribe", protocol.SubscribeParams{
				Topics: []protocol.Topic{"theme", "anim"},
			}, &sub); err != nil || len(sub.Topics) != 2 {
				t.Errorf("subscribe = (%+v, %v)", sub, err)
			}
			if err := c.Call(context.Background(), "v1/unsubscribe", protocol.SubscribeParams{
				Topics: []protocol.Topic{"anim"},
			}, &sub); err != nil || len(sub.Topics) != 1 || sub.Topics[0] != "theme" {
				t.Errorf("unsubscribe = (%+v, %v)", sub, err)
			}
		}()
	}
	wg.Wait()
}

func openSlowSubscriber(t *testing.T, sock string, topics ...string) net.Conn {
	t.Helper()
	var d net.Dialer
	conn, err := d.DialContext(context.Background(), "unix", sock)
	if err != nil {
		t.Fatalf("dial slow conn: %v", err)
	}
	subLine := `{"jsonrpc":"2.0","id":1,"method":"v1/subscribe","params":{"topics":["` + strings.Join(topics, `","`) + `"]}}` + "\n"
	if _, err := conn.Write([]byte(subLine)); err != nil {
		t.Fatalf("write slow subscribe: %v", err)
	}
	if _, err := bufio.NewReader(conn).ReadBytes('\n'); err != nil {
		t.Fatalf("read slow subscribe ack: %v", err)
	}
	return conn
}

func assertRPCErrorCode(t *testing.T, err error, wantCode int) {
	t.Helper()
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != wantCode {
		t.Errorf("err = %v, want *protocol.RPCError code %d", err, wantCode)
	}
}
