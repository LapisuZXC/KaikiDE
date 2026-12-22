package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/LapisuZXC/KaikiDE/internal/apps"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type appsWindowParams struct {
	Address string `json:"address"`
}

func (d *daemonRuntime) registerAppsHandlers() {
	d.srv.Handle(protocol.MethodAppsWindows, d.handleAppsWindows)
	d.srv.Handle(protocol.MethodAppsFocus, d.handleAppsWindow((*apps.Service).Focus))
	d.srv.Handle(protocol.MethodAppsClose, d.handleAppsWindow((*apps.Service).Close))
	d.srv.Handle(protocol.MethodAppsSwitch, d.handleAppsWorkspace)
}

func (d *daemonRuntime) handleAppsWindows(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
	if d.appsSvc == nil {
		return nil, errNoHyprland()
	}
	snap, err := d.appsSvc.Windows(ctx)
	if err != nil {
		return nil, mapAppsError(err)
	}
	return snap, nil
}

// handleAppsWindow runs an action on one listed window.
func (d *daemonRuntime) handleAppsWindow(act func(*apps.Service, context.Context, string) error) func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
	return func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		if d.appsSvc == nil {
			return nil, errNoHyprland()
		}
		var p appsWindowParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if err := act(d.appsSvc, ctx, p.Address); err != nil {
			return nil, mapAppsError(err)
		}
		return notifyAck(), nil
	}
}

type appsWorkspaceParams struct {
	ID int `json:"id"`
}

func (d *daemonRuntime) handleAppsWorkspace(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	if d.appsSvc == nil {
		return nil, errNoHyprland()
	}
	var p appsWorkspaceParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if err := d.appsSvc.Workspace(ctx, p.ID); err != nil {
		return nil, mapAppsError(err)
	}
	return notifyAck(), nil
}

func errNoHyprland() *protocol.RPCError {
	return &protocol.RPCError{Code: protocol.CodeUnavailable, Message: "Hyprland is not reachable"}
}

func mapAppsError(err error) *protocol.RPCError {
	if errors.Is(err, apps.ErrNoWindow) || errors.Is(err, apps.ErrNoWorkspace) {
		return &protocol.RPCError{Code: protocol.CodeNotFound, Message: err.Error()}
	}
	return mapDomainRPCError(err)
}
