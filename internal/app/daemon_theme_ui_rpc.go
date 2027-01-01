package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type themeUIStatusParams struct {
	ThemeID string `json:"theme_id,omitempty"`
}

// themeUISetParams is a patch of one theme's look: only the fields a client
// names change. `reset` returns single fields to the theme's own value,
// `reset_theme` the whole entry.
type themeUISetParams struct {
	ThemeID string `json:"theme_id,omitempty"`
	theme.UIOverride
	Reset      []string `json:"reset,omitempty"`
	ResetTheme bool     `json:"reset_theme,omitempty"`
}

func (p themeUISetParams) reset() theme.UIReset {
	return theme.UIReset{Theme: p.ResetTheme, Fields: p.Reset}
}

// themeUIReply is the look of a theme and what keeps a part of it from showing.
type themeUIReply struct {
	theme.UIStatus
	// RofiIn names the user's files whose own command opens rofi whatever is chosen.
	RofiIn []string `json:"rofi_in,omitempty"`
}

func themeUIReplyOf(st theme.UIStatus) themeUIReply {
	r := themeUIReply{UIStatus: st}
	if st.Values.Launcher == theme.LauncherEyes {
		r.RofiIn = filesOpeningRofi()
	}
	return r
}

func (d *daemonRuntime) rpcThemeUIStatus(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeUIStatusParams
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	st, err := d.themeSvc.UIStatus(p.ThemeID)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return themeUIReplyOf(st), nil
}

func (d *daemonRuntime) rpcThemeUISet(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeUISetParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	// themeMu, as a theme switch takes it: a patch for "the active theme" must
	// not land between the switch's write of the new id and its targets.
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	st, err := d.themeSvc.ApplyUI(ctx, p.ThemeID, p.UIOverride, p.reset())
	// The shell rereads the theme on any event of this topic; that is how the
	// panels pick up the new radius and border. The event follows the file:
	// when a target failed, ui.json already holds the change.
	if err == nil || errors.Is(err, theme.ErrTargetFailed) {
		if id, idErr := d.themeSvc.CurrentID(); idErr == nil {
			if resolved, loadErr := d.themeSvc.Load(id); loadErr == nil {
				d.publishEvent(protocol.TopicTheme, "ui_updated", themeWaybarPayload(resolved))
			}
		}
	}
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	if p.Launcher == theme.LauncherEyes {
		d.blurLauncher(ctx)
	}
	return themeUIReplyOf(st), nil
}

// themeCursorsReply lists the installed cursor themes with the PNGs that show
// them. The paths are files under kaikid's cache; a client only reads them.
type themeCursorsReply struct {
	Cursors []theme.CursorPreview `json:"cursors"`
}

// rpcThemeCursors is separate from the status because it renders: the status
// is read after every change, the previews when a picker is about to show.
func (d *daemonRuntime) rpcThemeCursors(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	if rpcErr := decodeOptionalParams(raw, &struct{}{}); rpcErr != nil {
		return nil, rpcErr
	}
	return themeCursorsReply{Cursors: d.themeSvc.CursorPreviews()}, nil
}
