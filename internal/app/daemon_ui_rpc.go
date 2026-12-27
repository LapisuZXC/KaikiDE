package app

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/assets"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type themeWallpaperParams struct {
	Direction string `json:"direction,omitempty"`
	NoNotify  bool   `json:"no_notify,omitempty"`
}

type themeSetWallpaperParams struct {
	Path     string `json:"path"`
	NoNotify bool   `json:"no_notify,omitempty"`
}

type assetsListParams struct {
	ThemeID string `json:"theme_id,omitempty"`
}

type assetsListResult struct {
	ThemeID string `json:"theme_id"`
	// Current is the path of the wallpaper the theme uses; empty when it was
	// never applied. It may name a file outside Items.
	Current string                  `json:"current,omitempty"`
	Items   []assets.WallpaperEntry `json:"items"`
}

type assetsImportParams struct {
	ThemeID   string   `json:"theme_id,omitempty"`
	Paths     []string `json:"paths"`
	MinWidth  int      `json:"min_width,omitempty"`
	MinHeight int      `json:"min_height,omitempty"`
}

type assetsImportFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

type assetsImportResult struct {
	ThemeID  string                  `json:"theme_id"`
	Imported []assets.WallpaperEntry `json:"imported"`
	Failed   []assetsImportFailure   `json:"failed,omitempty"`
}

type animSetResult struct {
	Config anim.Config      `json:"config"`
	Apply  anim.ApplyReport `json:"apply"`
	// ThemeID is the theme the change was saved for.
	ThemeID string `json:"theme_id,omitempty"`
}

type clipLineParams struct {
	RawLine string `json:"raw_line"`
}

type keybindsListParams struct {
	Category string `json:"category,omitempty"`
	Query    string `json:"query,omitempty"`
}

func (d *daemonRuntime) registerAssetsHandlers() {
	d.srv.Handle(protocol.MethodAssetsList, d.rpcAssetsList)
	d.srv.Handle(protocol.MethodAssetsImport, d.rpcAssetsImport)
}

func (d *daemonRuntime) rpcClipThumb(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p clipLineParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	uri, err := d.menuSvc.ClipThumb(ctx, p.RawLine)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return map[string]string{"data_uri": uri}, nil
}

func (d *daemonRuntime) registerClipHandlers() {
	d.srv.Handle(protocol.MethodClipList, func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		items, err := d.menuSvc.ClipList(ctx)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return items, nil
	})
	d.srv.Handle(protocol.MethodClipThumb, d.rpcClipThumb)
	d.srv.Handle(protocol.MethodClipCopy, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p clipLineParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if err := d.menuSvc.ClipCopy(ctx, p.RawLine); err != nil {
			return nil, mapDomainRPCError(err)
		}
		return map[string]bool{"copied": true}, nil
	})
	d.srv.Handle(protocol.MethodClipDelete, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p clipLineParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if err := d.menuSvc.ClipDelete(ctx, p.RawLine); err != nil {
			return nil, mapDomainRPCError(err)
		}
		return map[string]bool{"deleted": true}, nil
	})
	d.srv.Handle(protocol.MethodClipWipe, func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		if err := d.menuSvc.ClipWipe(ctx); err != nil {
			return nil, mapDomainRPCError(err)
		}
		return map[string]bool{"wiped": true}, nil
	})
}

func (d *daemonRuntime) registerKeybindsHandlers() {
	d.srv.Handle(protocol.MethodKeybindsList, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p keybindsListParams
		if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		items, err := d.menuSvc.Keybinds(ctx, p.Category, p.Query)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return items, nil
	})
}

func (d *daemonRuntime) rpcThemeWallpaper(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeWallpaperParams
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	res, err := d.themeSvc.CycleWallpaper(ctx, p.Direction, p.NoNotify)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.wantWallpaperCopies()
	d.publishEvent(protocol.TopicTheme, "wallpaper", res)
	return res, nil
}

func (d *daemonRuntime) rpcThemeSetWallpaper(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeSetWallpaperParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	res, err := d.themeSvc.SetWallpaper(ctx, p.Path, p.NoNotify)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.wantWallpaperCopies()
	d.publishEvent(protocol.TopicTheme, "wallpaper", res)
	return res, nil
}

func (d *daemonRuntime) rpcAssetsList(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p assetsListParams
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	themeID, rpcErr := d.resolveAssetsThemeID(p.ThemeID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	items, err := d.assetsSvc.ListWallpapers(themeID)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return assetsListResult{
		ThemeID: themeID,
		Current: d.themeSvc.LoadState().Wallpapers[themeID],
		Items:   items,
	}, nil
}

func (d *daemonRuntime) rpcAssetsImport(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p assetsImportParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if len(p.Paths) == 0 {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "paths must be non-empty"}
	}
	themeID, rpcErr := d.resolveAssetsThemeID(p.ThemeID)
	if rpcErr != nil {
		return nil, rpcErr
	}

	d.assetsMu.Lock()
	defer d.assetsMu.Unlock()

	opts := assets.ImportOptions{MinWidth: p.MinWidth, MinHeight: p.MinHeight}
	res := assetsImportResult{ThemeID: themeID, Imported: []assets.WallpaperEntry{}}
	var firstErr error
	defer d.wantWallpaperCopies()
	for _, src := range p.Paths {
		entry, err := d.assetsSvc.ImportWallpaper(themeID, src, opts)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			res.Failed = append(res.Failed, assetsImportFailure{Path: src, Error: err.Error()})
			continue
		}
		res.Imported = append(res.Imported, entry)
	}
	if len(res.Imported) == 0 && firstErr != nil {
		return nil, mapDomainRPCError(firstErr)
	}
	d.publishEvent(protocol.TopicAssets, "imported", res)
	return res, nil
}

// animSetParams is a patch: only the fields a client names change, and the
// merge happens here under animMu. A client that sent the whole config back
// would undo whatever changed since it last read it. The embedded preset has
// no "themes" field on purpose: the per-theme map is the daemon's to keep.
type animSetParams struct {
	anim.ThemePreset
	// ThemeID is the theme the client shows; empty means the active one.
	ThemeID string `json:"theme_id,omitempty"`
	// Reset names the fields to return to the theme's own value.
	Reset      []string `json:"reset,omitempty"`
	ResetTheme bool     `json:"reset_theme,omitempty"`
	// NoApply saves anim.json without regenerating animations.lua or reloading Hyprland.
	NoApply bool `json:"no_apply,omitempty"`
}

func (d *daemonRuntime) rpcAnimSet(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p animSetParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	// themeMu first, as a theme switch takes it: the switch writes the new
	// theme id before it syncs anim.json, and a patch that ran in between
	// would save the old theme's look as the new theme's preset.
	d.themeMu.Lock()
	defer d.themeMu.Unlock()
	d.animMu.Lock()
	defer d.animMu.Unlock()

	target, err := d.settingsTheme(p.ThemeID)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	cfg, err := d.updateAnimConfig(target, p)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	res := animSetResult{Config: cfg, ThemeID: target.id}
	// The look in force did not change when the theme is not the active one.
	if !p.NoApply && !target.inactive {
		res.Apply, err = d.animSvc.Apply(ctx, anim.ApplyOptions{})
	}
	// Published whatever happened to the apply step, and for no_apply too:
	// anim.json has changed, and the event is how the hub learns of it.
	d.publishEvent(protocol.TopicAnim, "updated", res)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return res, nil
}

func (d *daemonRuntime) updateAnimConfig(target settingsTarget, p animSetParams) (anim.Config, error) {
	own := animPresetFromTheme(target.theme.Anim)
	switch {
	case p.ResetTheme && target.inactive:
		if err := d.animSvc.RemoveThemeOverride(target.id); err != nil {
			return anim.Config{}, err
		}
		return d.animSvc.LoadConfig()
	case p.ResetTheme:
		return d.animSvc.ResetThemeOverride(target.id, own)
	}
	return d.animSvc.EditTheme(anim.Edit{
		ThemeID: target.id, ThemeDefault: own, Inactive: target.inactive,
		Patch: p.ThemePreset, Reset: p.Reset,
	})
}

// settingsTarget is the theme a per-theme settings write is saved for.
type settingsTarget struct {
	id       string
	inactive bool
	// theme is empty when there is no active theme or its file is broken: a
	// setting can still be saved, and a reset falls back to the defaults.
	theme theme.ResolvedTheme
}

// settingsTheme resolves the theme a client named, or the active one. The
// caller holds themeMu, so the active theme cannot change until it is done.
func (d *daemonRuntime) settingsTheme(explicit string) (settingsTarget, error) {
	active, _ := d.themeSvc.CurrentID()
	t := settingsTarget{id: cmp.Or(strings.TrimSpace(explicit), active)}
	t.inactive = t.id != active
	if t.id == "" {
		return t, nil
	}
	resolved, err := d.themeSvc.Load(t.id)
	if err != nil && t.inactive {
		return settingsTarget{}, err
	}
	if err == nil {
		t.theme = resolved
	}
	return t, nil
}

func (d *daemonRuntime) resolveAssetsThemeID(explicit string) (string, *protocol.RPCError) {
	if id := strings.TrimSpace(explicit); id != "" {
		return id, nil
	}
	id, err := d.themeSvc.CurrentID()
	if err != nil {
		return "", mapDomainRPCError(err)
	}
	return id, nil
}
