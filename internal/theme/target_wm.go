package theme

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
)

const sigRTMINPlus8 = syscall.Signal(34 + 8)

type hyprlandTarget struct{}

func (hyprlandTarget) Name() string { return "hyprland" }
func (hyprlandTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && (env.hasBin("Hyprland") || pathExists(filepath.Join(env.deps.ConfigDir, "hypr")))
}

func (hyprlandTarget) Apply(ctx context.Context, t ResolvedTheme, env targetEnv) error {
	outPath := filepath.Join(env.deps.ConfigDir, "hypr", "theme.lua")
	if err := renderAndWrite(env, "hypr.lua.tmpl", outPath, newTemplateData(t, env)); err != nil {
		return err
	}
	if env.waylandLive && env.deps.Hypr != nil {
		var reloadErr error
		if env.syncHypr == nil || !env.syncHypr(ctx, t) {
			reloadErr = env.deps.Hypr.Reload(ctx)
		}
		return errors.Join(
			reloadErr,
			env.deps.Hypr.SetCursor(ctx, env.cursor, t.CursorSize),
		)
	}
	return nil
}

type hyprlockTarget struct{}

func (hyprlockTarget) Name() string { return "hyprlock" }
func (hyprlockTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && (env.hasBin("hyprlock") || pathExists(filepath.Join(env.deps.ConfigDir, "hypr", "hyprlock.conf")))
}

func (hyprlockTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	outPath := filepath.Join(env.deps.ConfigDir, "hypr", "hyprlock.conf")
	return renderAndWrite(env, "hyprlock.conf.tmpl", outPath, newTemplateData(t, env))
}

type waybarTarget struct{}

func (waybarTarget) Name() string { return "waybar" }
func (waybarTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && (env.hasBin("waybar") || pathExists(filepath.Join(env.deps.ConfigDir, "waybar")))
}

func (waybarTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	outPath := filepath.Join(env.deps.ConfigDir, "waybar", "theme.css")
	if err := renderAndWrite(env, "waybar.css.tmpl", outPath, newTemplateData(t, env)); err != nil {
		return err
	}
	if env.waylandLive {
		signalProcessByName(env.deps.ProcDir, "waybar", []syscall.Signal{syscall.SIGUSR2, sigRTMINPlus8}, env.deps.Signaler)
	}
	return nil
}

type swayncTarget struct{}

func (swayncTarget) Name() string { return "swaync" }
func (swayncTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && (env.hasBin("swaync") || pathExists(filepath.Join(env.deps.ConfigDir, "swaync")))
}

func (swayncTarget) Apply(ctx context.Context, t ResolvedTheme, env targetEnv) error {
	swayncDir := filepath.Join(env.deps.ConfigDir, "swaync")
	data := newTemplateData(t, env)
	if err := renderAndWrite(env, "swaync.css.tmpl", filepath.Join(swayncDir, "theme.css"), data); err != nil {
		return err
	}
	stylePath := filepath.Join(swayncDir, "style.css")
	if !pathExists(stylePath) {
		if err := renderAndWrite(env, "swaync-style.css.tmpl", stylePath, data); err != nil {
			return err
		}
	}
	if env.waylandLive && env.deps.Runner != nil && env.hasBin("swaync-client") {
		_, _, _ = env.deps.Runner.Run(ctx, "swaync-client", "-rs")
	}
	return nil
}

type rofiTarget struct{}

func (rofiTarget) Name() string { return "rofi" }
func (rofiTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && (env.hasBin("rofi") || pathExists(filepath.Join(env.deps.ConfigDir, "rofi")))
}

func (rofiTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	rofiDir := filepath.Join(env.deps.ConfigDir, "rofi")
	data := newTemplateData(t, env)
	// A sprite that cannot be read leaves the wallpaper there; theme validate
	// says what is wrong with it.
	if sprite, err := rofiSprite(t, env); err == nil && sprite != "" {
		data.RofiBanner = fmt.Sprintf(`url(%q, width)`, sprite)
	}
	if err := renderAndWrite(env, "rofi.rasi.tmpl", filepath.Join(rofiDir, "theme.rasi"), data); err != nil {
		return err
	}
	cfgPath := filepath.Join(rofiDir, "config.rasi")
	if !pathExists(cfgPath) {
		return renderAndWrite(env, "rofi-config.rasi.tmpl", cfgPath, data)
	}
	return nil
}

type wallpaperTarget struct{}

func (wallpaperTarget) Name() string { return "wallpaper" }
func (wallpaperTarget) Available(env targetEnv) bool {
	return env.waylandLive && env.wallpaper != "" && env.deps.Runner != nil && env.hasBin("awww")
}

func (wallpaperTarget) Apply(ctx context.Context, _ ResolvedTheme, env targetEnv) error {
	_, stderr, err := env.deps.Runner.Run(
		ctx, "awww", "img", wallpaperToShow(ctx, env.deps, env.wallpaper),
		"--transition-type", "grow",
		"--transition-pos", "top-right",
		"--transition-duration", "0.85",
		"--transition-fps", "60",
	)
	if err != nil {
		return fmt.Errorf("awww img: %s (%w)", strings.TrimSpace(stderr), err)
	}
	return nil
}
