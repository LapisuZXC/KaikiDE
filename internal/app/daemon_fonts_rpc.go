package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type themeFontsSetParams struct {
	ThemeID string `json:"theme_id,omitempty"`
	UI      string `json:"ui,omitempty"`
	Mono    string `json:"mono,omitempty"`
	CJK     string `json:"cjk,omitempty"`
	Size    *int   `json:"size,omitempty"`
	// Reset names the fields to return to the theme's own value.
	Reset      []string `json:"reset,omitempty"`
	ResetTheme bool     `json:"reset_theme,omitempty"`
}

type themeFontsImportParams struct {
	Paths []string `json:"paths"`
}

type themeFontsDeleteParams struct {
	Name string `json:"name"`
}

func (d *daemonRuntime) rpcThemeFontsList(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
	res, err := d.themeSvc.ListFonts(ctx)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return res, nil
}

func (d *daemonRuntime) rpcThemeFontsSet(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeFontsSetParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	patch := theme.FontConfig{
		UI:   strings.TrimSpace(p.UI),
		Mono: strings.TrimSpace(p.Mono),
		CJK:  strings.TrimSpace(p.CJK),
		Size: p.Size,
	}
	res, err := d.themeSvc.ApplyFonts(ctx, strings.TrimSpace(p.ThemeID), patch, theme.FontsReset{Theme: p.ResetTheme, Fields: p.Reset})
	// As for the look (rpcThemeUISet): when a target failed, fonts.json already
	// holds the change, so the panels must still hear of it.
	if err == nil || errors.Is(err, theme.ErrTargetFailed) {
		d.publishFontsUpdated()
	}
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return res, nil
}

func (d *daemonRuntime) rpcThemeFontsImport(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeFontsImportParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if len(p.Paths) == 0 {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "paths must be non-empty"}
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	res, err := d.themeSvc.ImportFonts(ctx, p.Paths)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.publishEvent(protocol.TopicAssets, "fonts_imported", res)
	return res, nil
}

func (d *daemonRuntime) rpcThemeFontsDelete(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeFontsDeleteParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	affected, err := d.themeSvc.DeleteFont(ctx, p.Name)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	out := map[string]any{"deleted": p.Name, "theme_updated": affected}
	d.publishEvent(protocol.TopicAssets, "fonts_deleted", out)
	if affected {
		d.publishFontsUpdated()
	}
	return out, nil
}

func (d *daemonRuntime) rpcThemeFontApps(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
	return d.themeSvc.FontApps(ctx), nil
}

func (d *daemonRuntime) rpcThemeFontAppsSet(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p theme.FontAppsPatch
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	p.Add, p.Remove = strings.TrimSpace(p.Add), strings.TrimSpace(p.Remove)
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	st, err := d.themeSvc.SetFontApps(ctx, p)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return st, nil
}

// publishFontsUpdated tells the shell to reread the active theme.
func (d *daemonRuntime) publishFontsUpdated() {
	id, err := d.themeSvc.CurrentID()
	if err != nil {
		return
	}
	if resolved, err := d.themeSvc.Load(id); err == nil {
		d.publishEvent(protocol.TopicTheme, "fonts_updated", themeWaybarPayload(resolved))
	}
}
