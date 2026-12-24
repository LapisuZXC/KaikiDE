package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

var errNoQuickshell = errors.New("quickshell (qs) is not installed")

// shellCallParams names a function of one of the shell's IpcHandlers.
type shellCallParams struct {
	Target   string   `json:"target"`
	Function string   `json:"function"`
	Args     []string `json:"args,omitempty"`
}

type shellCallResult struct {
	Delivered bool `json:"delivered"`
}

// callShell calls a function of an IpcHandler target in the kaiki shell. It asks
// kaikid to pass the call on over the socket the shell holds open, because
// starting qs takes some 30 ms of every key press; qs is for when that socket
// has no shell on it.
func callShell(ctx context.Context, target, function string, args ...string) error {
	var res shellCallResult
	params := shellCallParams{Target: target, Function: function, Args: args}
	if reached, err := tryDaemonCall(ctx, protocol.MethodShellCall, params, &res); reached && err == nil && res.Delivered {
		return nil
	}
	bin, err := findQuickshellBin()
	if err != nil {
		return errNoQuickshell
	}
	argv := append([]string{"ipc", "-c", "kaiki", "call", target, function}, args...)
	if _, errOut, err := (execRunner{}).Run(ctx, bin, argv...); err != nil {
		return fmt.Errorf("qs ipc call failed: %w (%s)", err, strings.TrimSpace(errOut))
	}
	return nil
}

func (d *daemonRuntime) rpcShellCall(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p shellCallParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if p.Target == "" || p.Function == "" {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "target and function are required"}
	}
	if !d.srv.HasSubscriber(protocol.TopicShell) {
		return shellCallResult{}, nil
	}
	d.publishEvent(protocol.TopicShell, "call", p)
	return shellCallResult{Delivered: true}, nil
}
