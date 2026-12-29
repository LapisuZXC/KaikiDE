package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type themeExportParams struct {
	ID     string `json:"id,omitempty"`
	Output string `json:"output,omitempty"`
	Raw    bool   `json:"raw,omitempty"`
}

type themeImportParams struct {
	Path   string `json:"path"`
	Force  bool   `json:"force,omitempty"`
	Keep   bool   `json:"keep,omitempty"`
	As     string `json:"as,omitempty"`
	DryRun bool   `json:"dry_run,omitempty"`
}

type themeDeleteParams struct {
	ID             string `json:"id"`
	DryRun         bool   `json:"dry_run,omitempty"`
	NoBackup       bool   `json:"no_backup,omitempty"`
	KeepWallpapers bool   `json:"keep_wallpapers,omitempty"`
}

func (d *daemonRuntime) rpcThemeExport(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeExportParams
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	id := strings.TrimSpace(p.ID)
	activeID, idErr := d.themeSvc.CurrentID()
	if id == "" {
		if idErr != nil {
			return nil, mapDomainRPCError(idErr)
		}
		id = activeID
	}
	outPath := strings.TrimSpace(p.Output)
	if outPath == "" {
		home, _ := os.UserHomeDir()
		if home == "" {
			home = os.TempDir()
		}
		outPath = filepath.Join(home, "Downloads", id+".kaiki-theme.tar.gz")
	}

	opts := buildThemeExportOptions(id, activeID, d.overlayMgr, d.animSvc, p.Raw)
	rep, err := d.themeSvc.Export(ctx, id, outPath, opts)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return rep, nil
}

func (d *daemonRuntime) rpcThemeImport(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeImportParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	rep, err := d.themeSvc.Import(ctx, p.Path, theme.ImportOptions{
		Force:  p.Force,
		Keep:   p.Keep,
		AsID:   strings.TrimSpace(p.As),
		DryRun: p.DryRun,
	})
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	if !rep.DryRun {
		d.publishEvent(protocol.TopicTheme, "imported", rep)
	}
	return rep, nil
}

func (d *daemonRuntime) rpcThemeDelete(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeDeleteParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()

	curID, _ := d.themeSvc.CurrentID()
	wasActive := curID == strings.TrimSpace(p.ID)
	rep, err := d.themeSvc.Delete(strings.TrimSpace(p.ID), theme.DeleteOptions{
		DryRun:         p.DryRun,
		NoBackup:       p.NoBackup,
		KeepWallpapers: p.KeepWallpapers,
	})
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	if !rep.DryRun {
		d.afterThemeDelete(ctx, rep, wasActive)
	}
	return rep, nil
}

func (d *daemonRuntime) afterThemeDelete(ctx context.Context, rep theme.DeleteReport, wasActive bool) {
	if d.animSvc != nil {
		// animMu guards every read-modify-write of anim.json in the daemon.
		d.animMu.Lock()
		forgetThemeAnim(d.animSvc, rep.ThemeID)
		d.animMu.Unlock()
	}
	if d.overlayMgr != nil {
		forgetThemeClock(d.overlayMgr, rep.ThemeID)
	}
	if wasActive {
		if switchRep, animSync, applyErr := d.applyTheme(ctx, "", theme.ApplyOptions{NoNotify: true}); applyErr == nil {
			d.notifyThemeSwitched(ctx, switchRep.ThemeID, animSync)
		}
	}
	d.publishEvent(protocol.TopicTheme, "deleted", rep)
}

func buildThemeExportOptions(id, activeID string, ovMgr *overlay.Manager, animSvc *anim.Service, raw bool) theme.ExportOptions {
	if raw {
		return theme.ExportOptions{Raw: true}
	}
	var opts theme.ExportOptions
	if ovMgr != nil {
		opts.ClockOverride = exportClockOverride(id, activeID, ovMgr)
	}
	if animSvc != nil {
		opts.AnimOverride = exportAnimOverride(id, activeID, animSvc)
	}
	return opts
}

func exportClockOverride(id, activeID string, ovMgr *overlay.Manager) *theme.ClockConfig {
	ovCfg, err := ovMgr.Config()
	if err != nil {
		return nil
	}
	if pre, ok := ovCfg.Themes[id]; ok {
		return &theme.ClockConfig{
			Style:    string(pre.Style),
			Position: string(pre.Position),
			Size:     string(pre.Size),
		}
	}
	if id == activeID {
		return &theme.ClockConfig{
			Style:    string(ovCfg.Clock.Style),
			Position: string(ovCfg.Clock.Position),
			Size:     string(ovCfg.Clock.Size),
		}
	}
	return nil
}

func exportAnimOverride(id, activeID string, animSvc *anim.Service) *theme.AnimConfig {
	cfg, err := animSvc.LoadConfig()
	if err != nil {
		return nil
	}
	if pre, ok := cfg.Themes[id]; ok {
		return &theme.AnimConfig{
			Engine:        string(pre.Engine),
			WindowStyle:   string(pre.WindowStyle),
			Intensity:     string(pre.Intensity),
			Speed:         string(pre.Speed),
			DragEnabled:   pre.DragEnabled,
			BorderShimmer: pre.BorderShimmer,
			BlurEnabled:   pre.BlurEnabled,
		}
	}
	if id == activeID {
		drag := cfg.DragEnabled
		shimmer := cfg.BorderShimmer
		blur := cfg.BlurEnabled
		return &theme.AnimConfig{
			Engine:        string(cfg.Engine),
			WindowStyle:   string(cfg.WindowStyle),
			Intensity:     string(cfg.Intensity),
			Speed:         string(cfg.Speed),
			DragEnabled:   &drag,
			BorderShimmer: &shimmer,
			BlurEnabled:   &blur,
		}
	}
	return nil
}
