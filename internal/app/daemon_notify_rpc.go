package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// notifyPublisher pushes the notification state to the shell over kaiki.sock.
type notifyPublisher struct {
	d *daemonRuntime
}

func (p notifyPublisher) Changed(st notify.State) {
	p.d.publishEvent(protocol.TopicNotify, "state", st.Fit())
	p.d.refreshWaybarNotify(st)
	p.d.requestNotifySave()
	p.d.saveNotifyDND(st.DND)
}

func (p notifyPublisher) Popup(n notify.Notification) {
	p.d.publishEvent(protocol.TopicNotify, "popup", n)
}

type notifyIDsParams struct {
	IDs []uint32 `json:"ids"`
}

type notifyIDParams struct {
	ID *uint32 `json:"id"`
}

type notifyInvokeParams struct {
	ID     *uint32 `json:"id"`
	Action string  `json:"action"`
}

type notifyReplyParams struct {
	ID   *uint32 `json:"id"`
	Text string  `json:"text"`
}

type notifyOpenParams struct {
	// Link is a file:// link from a notification's body_html.
	Link string `json:"link"`
}

type notifyOpenResult struct {
	Path string `json:"path"`
}

type notifyModeParams struct {
	Mode string `json:"mode"`
}

// notifyAck answers a change: the new state reaches every client as the
// "state" event, so the reply need not carry the whole history again.
func notifyAck() any { return map[string]bool{"ok": true} }

func invalidParams(msg string) *protocol.RPCError {
	return &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: msg}
}

func mapNotifyError(err error) *protocol.RPCError {
	switch {
	case errors.Is(err, notify.ErrNotFound):
		return &protocol.RPCError{Code: protocol.CodeNotFound, Message: err.Error()}
	case errorsIsAny(err, notify.ErrNoSuchAction, notify.ErrNoReply, notify.ErrBadMode, notify.ErrBadLink):
		return invalidParams(err.Error())
	default:
		return mapDomainRPCError(err)
	}
}

func (d *daemonRuntime) registerNotifyHandlers() {
	svc := d.notifySvc
	state := func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) { return svc.State().Fit(), nil }
	d.srv.Handle(protocol.MethodNotifyState, state)
	d.srv.Handle(protocol.MethodNotifyBar, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return svc.Bar(), nil
	})
	d.srv.Handle(protocol.MethodNotifyClear, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		svc.DismissAll()
		return notifyAck(), nil
	})
	d.srv.Handle(protocol.MethodNotifyDismiss, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p notifyIDsParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if p.IDs == nil {
			return nil, invalidParams("ids is required")
		}
		svc.Dismiss(p.IDs...)
		return notifyAck(), nil
	})
	d.srv.Handle(protocol.MethodNotifyRelease, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p notifyIDParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if p.ID == nil {
			return nil, invalidParams("id is required")
		}
		svc.Release(*p.ID)
		return notifyAck(), nil
	})
	d.registerNotifyActionHandlers()
	d.registerNotifyModeHandlers()
}

func (d *daemonRuntime) registerNotifyActionHandlers() {
	svc := d.notifySvc
	d.srv.Handle(protocol.MethodNotifyInvoke, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p notifyInvokeParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if p.ID == nil || p.Action == "" {
			return nil, invalidParams("id and action are required")
		}
		if err := svc.Invoke(*p.ID, p.Action); err != nil {
			return nil, mapNotifyError(err)
		}
		return notifyAck(), nil
	})
	d.srv.Handle(protocol.MethodNotifyReply, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p notifyReplyParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if p.ID == nil {
			return nil, invalidParams("id is required")
		}
		if err := svc.Reply(*p.ID, p.Text); err != nil {
			return nil, mapNotifyError(err)
		}
		return notifyAck(), nil
	})
	d.srv.Handle(protocol.MethodNotifyOpen, d.handleNotifyOpen)
}

func (d *daemonRuntime) handleNotifyOpen(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p notifyOpenParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	path, err := notify.LinkedFile(p.Link)
	if err != nil {
		return nil, mapNotifyError(err)
	}
	if err := startDetached(d.stderr, []string{"xdg-open", path}); err != nil {
		return nil, mapNotifyError(err)
	}
	return notifyOpenResult{Path: path}, nil
}

func (d *daemonRuntime) registerNotifyModeHandlers() {
	svc := d.notifySvc
	mode := func(set func(string) error) func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
		return func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
			var p notifyModeParams
			if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
				return nil, rpcErr
			}
			if err := set(p.Mode); err != nil {
				return nil, mapNotifyError(err)
			}
			return notifyAck(), nil
		}
	}
	d.srv.Handle(protocol.MethodNotifyDND, mode(svc.SetDNDMode))
	d.srv.Handle(protocol.MethodNotifyHub, mode(svc.SetHubMode))
}

type notifySoundParams struct {
	Sound string `json:"sound"`
}

// registerNotifyRuleHandlers serves the hub's Rules tab: kaikid writes the
// rule to notifications.json (the watcher would pick it up too, but the
// reply carries the new state at once) and plays sound previews.
func (d *daemonRuntime) registerNotifyRuleHandlers() {
	svc := d.notifySvc
	d.srv.Handle(protocol.MethodNotifyRule, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var ch notifyRuleChange
		if rpcErr := decodeRequiredParams(raw, &ch); rpcErr != nil {
			return nil, rpcErr
		}
		rules, err := editNotifyRule(ch, false)
		if err != nil {
			if errors.Is(err, notify.ErrBadRule) {
				return nil, invalidParams(err.Error())
			}
			return nil, mapDomainRPCError(err)
		}
		svc.SetRules(rules)
		return svc.State().Fit(), nil
	})
	d.srv.Handle(protocol.MethodNotifySound, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p notifySoundParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if err := notify.CheckSound(p.Sound); err != nil || p.Sound == "" {
			return nil, invalidParams("sound must be a sound name or an absolute path")
		}
		svc.PlaySound(p.Sound)
		return notifyAck(), nil
	})
}

type notifySystemParams struct {
	Refresh bool `json:"refresh"`
}

// registerNotifySystemHandlers serves the System tab: the report (looked at
// again on request) and terminals for a notification, a unit or a .pacnew.
func (d *daemonRuntime) registerNotifySystemHandlers() {
	d.srv.Handle(protocol.MethodNotifySystem, d.handleNotifySystem)
	d.srv.Handle(protocol.MethodNotifyTerminal, d.handleNotifyTerminal)
	d.srv.Handle(protocol.MethodNotifyRepair, d.handleNotifyRepair)
}

func (d *daemonRuntime) handleNotifySystem(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p notifySystemParams
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, invalidParams(err.Error())
		}
	}
	if p.Refresh {
		return d.checkSystem(ctx, true), nil
	}
	return d.systemReport(), nil
}

func (d *daemonRuntime) handleNotifyRepair(context.Context, json.RawMessage) (any, *protocol.RPCError) {
	if err := d.requestRepair(); err != nil {
		return nil, invalidParams(err.Error())
	}
	return notifyAck(), nil
}

func (d *daemonRuntime) handleNotifyTerminal(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p notifyTerminalParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	args, err := d.terminalArgs(p)
	switch {
	case errors.Is(err, errNotListed):
		return nil, invalidParams(err.Error())
	case err != nil:
		return nil, mapNotifyError(err)
	}
	if err := openTerminal(d.stderr, args...); err != nil {
		return nil, mapDomainRPCError(err)
	}
	return notifyAck(), nil
}
