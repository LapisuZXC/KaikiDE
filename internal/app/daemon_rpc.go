package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/sound"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

func (d *daemonRuntime) registerHandlers() {
	d.srv.Handle(protocol.MethodPing, d.rpcPing)
	d.registerThemeHandlers()
	d.registerAssetsHandlers()
	d.registerAnimHandlers()
	d.registerCalendarHandlers()
	d.registerPomodoroHandlers()
	d.registerOverlayHandlers()
	d.registerClipHandlers()
	d.registerKeybindsHandlers()
	d.registerPacksHandlers()
	d.registerLangHandlers()
	d.registerNotifyHandlers()
	d.registerNotifyRuleHandlers()
	d.registerNotifySettingsHandlers()
	d.registerNotifySystemHandlers()
	d.registerSoundHandlers()
	d.registerDesktopHandlers()
	d.registerAppsHandlers()
	d.registerPluginHandlers()
	d.srv.Handle(protocol.MethodShellCall, d.rpcShellCall)
	d.registerConfigHandlers()
	d.registerFeatureHandlers()
}

// rpcPluginsList reads the plugin folders as they are now. The shell and the
// bar use this list and never scan the directory themselves, so nothing is
// loaded from a plugin that did not pass validation.
func rpcPluginsList(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
	listing, err := listPlugins()
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return listing, nil
}

func (d *daemonRuntime) rpcPing(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
	return protocol.PingResult{
		Version:         Version,
		ProtocolVersion: protocol.ProtocolVersion,
		UptimeSec:       int64(time.Since(d.startedAt).Seconds()),
	}, nil
}

func (d *daemonRuntime) registerThemeHandlers() {
	d.srv.Handle(protocol.MethodThemeList, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		items, err := d.themeSvc.List()
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return items, nil
	})
	d.srv.Handle(protocol.MethodThemeCurrent, func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		_, op := trace.Start(ctx, "theme", "read-state")
		id, err := d.themeSvc.CurrentID()
		op.End(err)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		_, op = trace.Start(ctx, "theme", "load")
		t, err := d.themeSvc.Load(id)
		op.End(err)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return t, nil
	})
	d.srv.Handle(protocol.MethodThemeSwitch, d.rpcThemeSwitch)
	d.srv.Handle(protocol.MethodThemeWallpaper, d.rpcThemeWallpaper)
	d.srv.Handle(protocol.MethodThemeSetWallpaper, d.rpcThemeSetWallpaper)
	d.srv.Handle(protocol.MethodThemeFontsList, d.rpcThemeFontsList)
	d.srv.Handle(protocol.MethodThemeFontsSet, d.rpcThemeFontsSet)
	d.srv.Handle(protocol.MethodThemeFontsImport, d.rpcThemeFontsImport)
	d.srv.Handle(protocol.MethodThemeFontsDelete, d.rpcThemeFontsDelete)
	d.srv.Handle(protocol.MethodThemeFontApps, d.rpcThemeFontApps)
	d.srv.Handle(protocol.MethodThemeFontAppsSet, d.rpcThemeFontAppsSet)
	d.srv.Handle(protocol.MethodThemeUIStatus, d.rpcThemeUIStatus)
	d.srv.Handle(protocol.MethodThemeUISet, d.rpcThemeUISet)
	d.srv.Handle(protocol.MethodThemeCursors, d.rpcThemeCursors)
	d.srv.Handle(protocol.MethodThemeExport, d.rpcThemeExport)
	d.srv.Handle(protocol.MethodThemeImport, d.rpcThemeImport)
	d.srv.Handle(protocol.MethodThemeDelete, d.rpcThemeDelete)
}

func (d *daemonRuntime) rpcThemeSwitch(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p themeSwitchParams
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	d.themeMu.Lock()
	defer d.themeMu.Unlock()
	rep, animSync, err := d.applyTheme(ctx, p.Target, theme.ApplyOptions{DryRun: p.DryRun, NoNotify: p.NoNotify})
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	if !p.DryRun {
		d.notifyThemeSwitched(ctx, rep.ThemeID, animSync)
		d.soundSvc.Play(sound.EventThemeSwitch)
	}
	return rep, nil
}

func (d *daemonRuntime) notifyThemeSwitched(ctx context.Context, themeID string, animSync *themeAnimSync) {
	resolved, err := d.themeSvc.Load(themeID)
	if err != nil {
		return
	}
	if d.overlayMgr != nil {
		synced, syncErr := syncThemeClock(d.overlayMgr, resolved)
		if syncErr == nil {
			d.publishEvent(protocol.TopicOverlay, "theme_synced", synced)
		}
		reportThemeSyncError(d.stderr, "kaikid", "clock", syncErr)
	}
	d.finishThemeAnimations(ctx, resolved, animSync)
	d.wantWallpaperCopies()
	d.publishEvent(protocol.TopicTheme, "switched", themeWaybarPayload(resolved))
}

func clockPresetFromTheme(c theme.ClockConfig) overlay.ClockPreset {
	return overlay.ClockPreset{
		Style:    overlay.ClockStyle(c.Style),
		Position: overlay.ClockPosition(c.Position),
		Size:     overlay.ClockSize(c.Size),
	}
}

// applyTheme switches the theme together with its animations; what became of
// those goes to notifyThemeSwitched.
func (d *daemonRuntime) applyTheme(ctx context.Context, target string, opts theme.ApplyOptions) (theme.ApplyReport, *themeAnimSync, error) {
	animSync := d.newThemeAnimSync()
	if animSync != nil {
		opts.SyncHypr = animSync.beforeReload
	}
	rep, err := d.themeSvc.Apply(ctx, target, opts)
	return rep, animSync, err
}

// newThemeAnimSync returns nil when kaikid runs without animations.
func (d *daemonRuntime) newThemeAnimSync() *themeAnimSync {
	if d.animSvc == nil {
		return nil
	}
	return &themeAnimSync{run: func(ctx context.Context, t theme.ResolvedTheme) (anim.ApplyReport, error) {
		d.animMu.Lock()
		defer d.animMu.Unlock()
		return syncThemeAnim(ctx, d.animSvc, t)
	}}
}

// finishThemeAnimations tells the clients only now, after the switch is saved:
// they answer by asking for the current theme's animations.
func (d *daemonRuntime) finishThemeAnimations(ctx context.Context, resolved theme.ResolvedTheme, animSync *themeAnimSync) {
	if animSync == nil {
		return
	}
	rep, err := animSync.finish(ctx, resolved)
	if err == nil {
		d.publishEvent(protocol.TopicAnim, "theme_synced", rep)
	}
	reportThemeSyncError(d.stderr, "kaikid", "animations", err)
}

// reportThemeSyncError says why a theme switch left the clock or the
// animations as they were. The switch itself still succeeds: a typo in
// overlay.json or anim.json must not keep the user from changing theme, but
// it must not pass in silence either.
func reportThemeSyncError(stderr io.Writer, prog, what string, err error) {
	if err != nil && stderr != nil {
		_, _ = fmt.Fprintf(stderr, "%s: theme switch: %s not synced: %v\n", prog, what, err)
	}
}

func animPresetFromTheme(a theme.AnimConfig) anim.ThemePreset {
	return anim.ThemePreset{
		Engine:        anim.Engine(a.Engine),
		WindowStyle:   anim.WindowStyle(a.WindowStyle),
		Intensity:     anim.Intensity(a.Intensity),
		Speed:         anim.Speed(a.Speed),
		DragEnabled:   a.DragEnabled,
		BorderShimmer: a.BorderShimmer,
		BlurEnabled:   a.BlurEnabled,
	}
}

func applyThemeClockDefaults(mgr *overlay.Manager, resolved theme.ResolvedTheme) {
	if mgr == nil {
		return
	}
	mgr.ApplyThemeClockDefaults(
		overlay.ClockStyle(resolved.Clock.Style),
		overlay.ClockPosition(resolved.Clock.Position),
		overlay.ClockSize(resolved.Clock.Size),
	)
}

func (d *daemonRuntime) registerAnimHandlers() {
	d.srv.Handle(protocol.MethodAnimStatus, func(ctx context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		st, err := animStatusWithSources(ctx, d.animSvc, d.themeSvc)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return st, nil
	})
	d.srv.Handle(protocol.MethodAnimApply, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p animApplyParams
		if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		d.animMu.Lock()
		defer d.animMu.Unlock()
		rep, err := d.animSvc.Apply(ctx, anim.ApplyOptions{
			DryRun:       p.DryRun,
			Quiet:        p.Quiet,
			ReloadPlugin: p.ReloadPlugin,
		})
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		if !p.DryRun {
			d.publishEvent(protocol.TopicAnim, "applied", rep)
		}
		return rep, nil
	})
	d.srv.Handle(protocol.MethodAnimSet, d.rpcAnimSet)
}

func (d *daemonRuntime) registerCalendarHandlers() {
	d.handle(protocol.MethodCalendarVaults, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		active, vaults, err := d.calSvc.ActiveVault()
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return calendarVaultsResult{Active: active, Vaults: vaults}, nil
	})
	d.handle(protocol.MethodCalendarSetVault, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p calendarSetVaultParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		v, err := d.calSvc.SetActiveVault(p.Name)
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		signalNonBlocking(d.watchResetCh)
		d.publishEvent(protocol.TopicCalendar, "vault_changed", v)
		return v, nil
	})
	d.handle(protocol.MethodCalendarSettings, d.rpcCalendarSettings)
	d.handle(protocol.MethodCalendarDay, d.rpcCalendarDay)
	d.handle(protocol.MethodCalendarMonth, d.rpcCalendarMonth)
	d.handle(protocol.MethodCalendarAdd, d.rpcCalendarAdd)
	d.handle(protocol.MethodCalendarToggle, d.rpcCalendarToggle)
	d.handle(protocol.MethodCalendarDelete, d.rpcCalendarDelete)
}

func (d *daemonRuntime) rpcCalendarDay(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p calendarDayParams
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	day := p.Day
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	items, err := d.calSvc.LoadDayItems(day)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return calendarDayResult{Day: day, Items: items}, nil
}

func (d *daemonRuntime) rpcCalendarMonth(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p calendarMonthParams
	if rpcErr := decodeOptionalParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if p.Year == 0 && p.Month == 0 {
		now := time.Now()
		p.Year = now.Year()
		p.Month = int(now.Month())
	}
	markers, err := d.calSvc.MonthMarkers(ctx, p.Year, p.Month)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	return calendarMonthResult{Year: p.Year, Month: p.Month, Markers: markers}, nil
}

func (d *daemonRuntime) rpcCalendarAdd(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p calendarAddParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	day := p.Day
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	item, err := d.calSvc.AddItem(day, p.Title, p.Time)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.publishEvent(protocol.TopicCalendar, "added", map[string]any{"day": day, "item": item})
	return item, nil
}

func (d *daemonRuntime) rpcCalendarToggle(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p calendarLineParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if p.LineIdx == nil {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "line_idx is required"}
	}
	item, err := d.calSvc.ToggleItem(p.Day, *p.LineIdx, p.Line)
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	d.publishEvent(protocol.TopicCalendar, "toggled", map[string]any{"day": p.Day, "item": item})
	return item, nil
}

func (d *daemonRuntime) rpcCalendarDelete(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
	var p calendarLineParams
	if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if p.LineIdx == nil {
		return nil, &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "line_idx is required"}
	}
	if err := d.calSvc.DeleteItem(p.Day, *p.LineIdx, p.Line); err != nil {
		return nil, mapDomainRPCError(err)
	}
	res := calendarDeleteResult{Deleted: true, Day: p.Day, LineIdx: *p.LineIdx}
	d.publishEvent(protocol.TopicCalendar, "deleted", res)
	return res, nil
}

func (d *daemonRuntime) registerPomodoroHandlers() {
	d.handle(protocol.MethodPomodoroStatus, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		st, err := d.calSvc.PomodoroStatus()
		if err != nil {
			return nil, mapDomainRPCError(err)
		}
		return st, nil
	})
	d.handle(protocol.MethodPomodoroToggle, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return d.mutatePomodoro("toggled", d.calSvc.PomodoroToggle)
	})
	d.handle(protocol.MethodPomodoroReset, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return d.mutatePomodoro("reset", d.calSvc.PomodoroReset)
	})
	d.handle(protocol.MethodPomodoroSkip, func(_ context.Context, _ json.RawMessage) (any, *protocol.RPCError) {
		return d.mutatePomodoro("skipped", d.calSvc.PomodoroSkip)
	})
	d.handle(protocol.MethodPomodoroPreset, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p pomodoroPresetParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		return d.mutatePomodoro("preset", func() (calendar.PomodoroState, error) {
			return d.calSvc.PomodoroPatchPreset(calendar.PresetPatch{FocusMin: p.FocusMin, BreakMin: p.BreakMin, KeepTimer: p.KeepTimer})
		})
	})
}

func (d *daemonRuntime) mutatePomodoro(evType string, fn func() (calendar.PomodoroState, error)) (any, *protocol.RPCError) {
	st, err := fn()
	if err != nil {
		return nil, mapDomainRPCError(err)
	}
	signalNonBlocking(d.pomoWakeCh)
	d.publishEvent(protocol.TopicPomodoro, evType, pomodoroWaybarPayload(st))
	return st, nil
}

func (d *daemonRuntime) handlePomodoroTick(ctx context.Context) {
	ctx, op := trace.Start(ctx, "job", "pomodoro-tick")
	st, tr, err := d.calSvc.PomodoroTick()
	defer func() { op.End(err) }()
	if err != nil {
		return
	}
	if tr != nil {
		d.soundSvc.Play(sound.EventPomodoro)
		d.notifyTransition(ctx, *tr)
		d.publishEvent(protocol.TopicPomodoro, "transition", pomodoroWaybarPayload(st))
		return
	}
	if st.Status == "running" {
		d.publishEvent(protocol.TopicPomodoro, "tick", pomodoroWaybarPayload(st))
	}
}

func (d *daemonRuntime) notifyTransition(ctx context.Context, tr calendar.PomodoroTransition) {
	if d.dbusClient == nil {
		return
	}
	notifyCtx, cancel := context.WithTimeout(ctx, dbusNotifyTimeout)
	defer cancel()
	_, _ = d.dbusClient.Notify(notifyCtx, dbus.Notification{
		AppName: "kaiki",
		Summary: tr.Summary,
		Body:    tr.Body,
		Icon:    "alarm-symbolic",
		Urgency: dbus.UrgencyNormal,
		// The interval's end has its own sound, played above.
		SuppressSound: true,
	})
}

func (d *daemonRuntime) handleReminders(ctx context.Context) {
	d.logCalendarSettingsProblem()
	ctx, op := trace.Start(ctx, "job", "reminders")
	fired, err := d.calSvc.CheckReminders(ctx)
	op.End(err)
	if err != nil || len(fired) == 0 {
		return
	}
	d.publishEvent(protocol.TopicCalendar, "reminder", fired)
}

// logCalendarSettingsProblem says once what is wrong with calendar.json: a
// bad reminder lead runs on its default, a file that does not parse stops the
// reminders, and neither should happen in silence. Only the reminder ticker
// calls it.
func (d *daemonRuntime) logCalendarSettingsProblem() {
	problem := d.calSvc.SettingsProblem()
	if problem == d.calSettingsProblem {
		return
	}
	d.calSettingsProblem = problem
	if problem != "" {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: calendar settings: %s\n", problem)
	}
}
