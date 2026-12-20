package app

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type langSetParams struct {
	ID string `json:"id"`
}

func (d *daemonRuntime) registerLangHandlers() {
	d.srv.Handle(protocol.MethodLangList, func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		st, err := d.langSvc.State(ctx)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return st, nil
	})
	d.srv.Handle(protocol.MethodLangSet, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p langSetParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if strings.TrimSpace(p.ID) == "" {
			return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "id is required"}
		}
		st, err := d.langSvc.Set(ctx, p.ID)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return st, nil
	})
}
