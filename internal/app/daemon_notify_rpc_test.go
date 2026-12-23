package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func TestDaemonNotifyRPCAndTopic(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()

	ctx := context.Background()
	listener, err := ipc.Dial(ctx, sockPath)
	if err != nil {
		t.Fatalf("dial daemon: %v", err)
	}
	defer func() { _ = listener.Close() }()
	sub, err := listener.Subscribe(ctx, []protocol.Topic{protocol.TopicNotify})
	if err != nil {
		t.Fatalf("subscribe notify: %v", err)
	}

	client, err := ipc.Dial(ctx, sockPath)
	if err != nil {
		t.Fatalf("dial daemon: %v", err)
	}
	defer func() { _ = client.Close() }()

	var st notify.State
	if err := client.Call(ctx, protocol.MethodNotifyState, nil, &st); err != nil || len(st.History) != 0 || st.DND || st.HubOpen {
		t.Fatalf("v1/notify.state = %+v, %v; want an empty, quiet, closed hub", st, err)
	}

	// A change answers with a short ack; the new state comes as the event.
	var ack map[string]bool
	if err := client.Call(ctx, protocol.MethodNotifyDND, map[string]string{"mode": "toggle"}, &ack); err != nil || !ack["ok"] {
		t.Fatalf("v1/notify.dnd toggle = %v, %v; want {ok: true}", ack, err)
	}
	assertNotifyStateEvent(t, sub, func(s notify.State) bool { return s.DND })

	var bar notify.BarStatus
	if err := client.Call(ctx, protocol.MethodNotifyBar, nil, &bar); err != nil || bar.Alt != "dnd" {
		t.Errorf("v1/notify.bar = %+v, %v; want alt dnd", bar, err)
	}

	if err := client.Call(ctx, protocol.MethodNotifyHub, map[string]string{"mode": "open"}, nil); err != nil {
		t.Errorf("v1/notify.hub open = %v", err)
	}
	assertNotifyStateEvent(t, sub, func(s notify.State) bool { return s.HubOpen })

	for _, c := range []struct {
		method string
		params any
		code   int
	}{
		{protocol.MethodNotifyDND, map[string]string{"mode": "loud"}, protocol.CodeInvalidParams},
		{protocol.MethodNotifyHub, nil, protocol.CodeInvalidParams},
		{protocol.MethodNotifyInvoke, map[string]any{"id": 5, "action": "default"}, protocol.CodeNotFound},
		{protocol.MethodNotifyInvoke, map[string]any{"id": 5}, protocol.CodeInvalidParams},
		{protocol.MethodNotifyReply, map[string]any{"id": 5, "text": "hi"}, protocol.CodeNotFound},
		{protocol.MethodNotifyDismiss, map[string]any{}, protocol.CodeInvalidParams},
		{protocol.MethodNotifyRelease, nil, protocol.CodeInvalidParams},
	} {
		var rpcErr *protocol.RPCError
		if err := client.Call(ctx, c.method, c.params, nil); !errors.As(err, &rpcErr) || rpcErr.Code != c.code {
			t.Errorf("%s %v err = %v, want code %d", c.method, c.params, err, c.code)
		}
	}

	if err := client.Call(ctx, protocol.MethodNotifyDismiss, map[string]any{"ids": []int{1}}, nil); err != nil {
		t.Errorf("v1/notify.dismiss of an unknown id = %v, want a quiet no-op", err)
	}
	if err := client.Call(ctx, protocol.MethodNotifyClear, nil, nil); err != nil {
		t.Errorf("v1/notify.clear = %v", err)
	}
	if err := client.Call(ctx, protocol.MethodNotifyState, nil, &st); err != nil || len(st.History) != 0 || !st.DND || !st.HubOpen {
		t.Errorf("state after the changes = %+v, %v", st, err)
	}
	if err := client.Call(ctx, protocol.MethodNotifyRelease, map[string]any{"id": 9}, nil); err != nil {
		t.Errorf("v1/notify.release of an unknown id = %v, want a quiet no-op", err)
	}
}

// assertNotifyStateEvent takes the next `state` event of the notify topic and
// checks it. The topic carries other events too: kaikid's first system check
// reports whatever the machine running the test has (a failed unit, a .pacnew
// file) as `system`, at a moment of its own, so those are passed over.
func assertNotifyStateEvent(t *testing.T, sub *ipc.Subscription, ok func(notify.State) bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			t.Fatalf("waiting for a notify state event: %v", err)
		}
		if ev.Topic == protocol.TopicNotify && ev.Type != "state" {
			continue
		}
		var st notify.State
		if ev.Topic != protocol.TopicNotify || json.Unmarshal(ev.Data, &st) != nil || !ok(st) {
			t.Errorf("event = %s/%s %s", ev.Topic, ev.Type, ev.Data)
		}
		return
	}
}
