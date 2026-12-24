package ipc_test

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type observedKey struct{}

func TestObserverHearsRequestsAndEvents(t *testing.T) {
	t.Parallel()
	sock, err := ipc.SocketPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	heard := make(chan string, 8)
	srv := startTestServer(t, sock, func(s *ipc.Server) {
		s.Handle("v1/ok", func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
			if ctx.Value(observedKey{}) == nil {
				t.Error("the handler does not get the observer's context")
			}
			return 1, nil
		})
		s.Handle("v1/fail", func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
			return nil, &protocol.RPCError{Code: -32001, Message: "no"}
		})
		s.Observe(ipc.Observer{
			Request: func(ctx context.Context, _ string) (context.Context, func(string, int)) {
				return context.WithValue(ctx, observedKey{}, true), func(method string, code int) {
					heard <- method + " " + strconv.Itoa(code)
				}
			},
			Published: func(topic protocol.Topic, lost int) { heard <- string(topic) + " lost " + strconv.Itoa(lost) },
		})
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := ipc.Dial(ctx, sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	// A made-up name must not become a series of its own.
	for _, method := range []string{"v1/ok", "v1/fail", "v1/made-up"} {
		_ = client.Call(ctx, method, nil, nil)
	}
	if err := srv.Publish(protocol.TopicTheme, "changed", nil); err != nil {
		t.Fatal(err)
	}

	var got []string
	for range 4 {
		got = append(got, <-heard)
	}
	want := []string{"v1/ok 0", "v1/fail -32001", "unknown -32601", "theme lost 0"}
	if !slices.Equal(got, want) {
		t.Errorf("heard %q, want %q", got, want)
	}
}
