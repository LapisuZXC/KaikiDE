package theme

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/targets"
)

// fontAppRule makes fontconfig give Program the theme's fonts in place of the
// ones it names.
type fontAppRule struct {
	Program  string
	UI, Mono []string
}

// commonUIFonts and commonMonoFonts are what programs written for other
// systems, and web pages inside programs, usually name.
func commonUIFonts() []string {
	return []string{
		"Arial", "Helvetica", "Helvetica Neue", "Segoe UI", "Roboto", "Open Sans", "Noto Sans", "Inter", "Cantarell",
		"Ubuntu", "DejaVu Sans", "Liberation Sans", "Adwaita Sans", "Tahoma", "Verdana",
	}
}

func commonMonoFonts() []string {
	return []string{
		"Consolas", "Menlo", "Monaco", "Courier New", "Roboto Mono", "DejaVu Sans Mono", "Liberation Mono", "Adwaita Mono",
		"Noto Sans Mono", "Cascadia Code",
	}
}

// writeFontApps renders the rules for the font_apps of targets.json. The file
// is written whole each time, so an app taken off the list loses its rule. A
// bad entry is reported and the others still apply.
func writeFontApps(t ResolvedTheme, env targetEnv) error {
	file, err := readTargetsFile(env)
	if err != nil {
		return nil //nolint:nilerr // userTargets reports it; the rules stay as they are
	}
	out := filepath.Join(env.deps.ConfigDir, "fontconfig", "conf.d", "98-kaiki-apps.conf")
	if len(file.FontApps) == 0 && !pathExists(out) {
		return nil
	}
	data := newTemplateData(t, env)
	var bad []error
	for _, app := range file.FontApps {
		if err := app.Check(); err != nil {
			bad = append(bad, err)
			continue
		}
		data.FontApps = append(data.FontApps, newFontAppRule(app, t.Fonts))
	}
	return errors.Join(append(bad, renderAndWrite(env, "fontconfig-apps.conf.tmpl", out, data))...)
}

func newFontAppRule(app targets.FontApp, fonts ResolvedFonts) fontAppRule {
	// The rules run one after another, so a font the theme uses would be
	// replaced again by the other role's.
	inTheme := func(family string) bool {
		return strings.EqualFold(family, fonts.UI) || strings.EqualFold(family, fonts.Mono)
	}
	return fontAppRule{
		Program: app.Program,
		UI:      slices.DeleteFunc(append(commonUIFonts(), app.UI...), inTheme),
		Mono:    slices.DeleteFunc(append(commonMonoFonts(), app.Mono...), inTheme),
	}
}

// learnHarnessTarget installs a plugin that gives LearnHarness the theme's
// fonts: the app brings its own, so fontconfig is never asked.
type learnHarnessTarget struct{}

func (learnHarnessTarget) Name() string { return "learnharness" }

func (learnHarnessTarget) Available(env targetEnv) bool {
	return env.deps.ConfigDir != "" && pathExists(learnHarnessData(env))
}

func learnHarnessData(env targetEnv) string {
	return filepath.Join(env.deps.ConfigDir, "LearnHarness", "data")
}

func (learnHarnessTarget) Apply(_ context.Context, t ResolvedTheme, env targetEnv) error {
	plugin := filepath.Join(learnHarnessData(env), "plugins", "kaiki-font")
	data := newTemplateData(t, env)
	// The font lies beside the code, not in it: the app reloads changed code
	// only after a restart, while the plugin reads this file again by itself.
	for tmpl, out := range map[string]string{
		"learnharness-font.css.tmpl":      filepath.Join("data", "font.css"),
		"learnharness-manifest.json.tmpl": filepath.Join("dist", "manifest.json"),
		"learnharness-main.js.tmpl":       filepath.Join("dist", "main.js"),
		"learnharness-backend.cjs.tmpl":   filepath.Join("dist", "backend.cjs"),
	} {
		if err := renderAndWrite(env, tmpl, filepath.Join(plugin, out), data); err != nil {
			return err
		}
	}
	return nil
}

const (
	telegramQuitWait = 5 * time.Second
	telegramQuitPoll = 50 * time.Millisecond
)

// telegramRestartTarget restarts a running Telegram for a new font, which it
// reads only when it starts.
type telegramRestartTarget struct{}

func (telegramRestartTarget) Name() string { return "telegram-restart" }

func (telegramRestartTarget) Available(env targetEnv) bool {
	return env.deps.CacheDir != "" && env.waylandLive && env.deps.Hypr != nil && env.deps.Runner != nil && env.hasBin("Telegram")
}

func (telegramRestartTarget) Apply(ctx context.Context, t ResolvedTheme, env targetEnv) error {
	seen := filepath.Join(env.deps.CacheDir, "telegram", "font")
	if last, err := os.ReadFile(filepath.Clean(seen)); err == nil && string(last) == t.Fonts.UI {
		return nil
	}
	if len(telegramPIDs(env)) > 0 {
		if err := restartTelegram(ctx, env); err != nil {
			return err
		}
	}
	return writeFileAtomic(seen, []byte(t.Fonts.UI))
}

func telegramPIDs(env targetEnv) []int {
	return findPIDsByComm(env.deps.ProcDir, "Telegram")
}

// restartTelegram brings Telegram back as it was: its window on the workspace
// it had, or only in the tray when no window was open.
func restartTelegram(ctx context.Context, env targetEnv) error {
	windows, err := env.deps.Hypr.Clients(ctx)
	if err != nil {
		return fmt.Errorf("look for Telegram's window: %w", err)
	}
	pids := telegramPIDs(env)
	window := slices.IndexFunc(windows, func(w hypripc.ClientInfo) bool { return slices.Contains(pids, w.PID) })
	if _, _, err := env.deps.Runner.Run(ctx, "Telegram", "-quit"); err != nil {
		return fmt.Errorf("ask Telegram to quit: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, telegramQuitWait)
	defer cancel()
	tick := time.NewTicker(telegramQuitPoll)
	defer tick.Stop()
	for len(telegramPIDs(env)) > 0 {
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for Telegram to quit: %w", ctx.Err())
		case <-tick.C:
		}
	}
	if window < 0 {
		err = env.deps.Hypr.Exec(ctx, "Telegram -startintray")
	} else {
		err = env.deps.Hypr.ExecOn(ctx, "Telegram", workspaceSelector(windows[window].Workspace))
	}
	if err != nil {
		return fmt.Errorf("start Telegram again: %w", err)
	}
	return nil
}

// workspaceSelector names a workspace the way window rules do.
func workspaceSelector(w hypripc.Workspace) string {
	switch {
	case w.ID > 0:
		return strconv.Itoa(w.ID)
	case strings.HasPrefix(w.Name, "special"):
		return w.Name
	default:
		return "name:" + w.Name
	}
}
