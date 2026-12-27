package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/assets"
	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const daemonDialTimeout = 250 * time.Millisecond

type themeSwitchParams struct {
	Target   string `json:"target,omitempty"`
	DryRun   bool   `json:"dry_run,omitempty"`
	NoNotify bool   `json:"no_notify,omitempty"`
}

type animApplyParams struct {
	DryRun       bool `json:"dry_run,omitempty"`
	Quiet        bool `json:"quiet,omitempty"`
	ReloadPlugin bool `json:"reload_plugin,omitempty"`
}

type calendarVaultsResult struct {
	Active calendar.Vault   `json:"active"`
	Vaults []calendar.Vault `json:"vaults"`
}

type calendarSetVaultParams struct {
	Name string `json:"name"`
}

type calendarDayParams struct {
	Day string `json:"day,omitempty"`
}

type calendarDayResult struct {
	Day   string             `json:"day"`
	Items []calendar.DayItem `json:"items"`
}

type calendarMonthParams struct {
	Year  int `json:"year"`
	Month int `json:"month"`
}

type calendarMonthResult struct {
	Year    int                        `json:"year"`
	Month   int                        `json:"month"`
	Markers map[int]calendar.DayMarker `json:"markers"`
}

type calendarAddParams struct {
	Day   string `json:"day,omitempty"`
	Title string `json:"title"`
	Time  string `json:"time,omitempty"`
}

type calendarLineParams struct {
	Day     string `json:"day"`
	LineIdx *int   `json:"line_idx"`
	// Line is the "line" of the item the client was shown. Without it only the
	// number is checked: a client written for the earlier contract does not send it.
	Line string `json:"line,omitempty"`
}

type calendarDeleteResult struct {
	Deleted bool   `json:"deleted"`
	Day     string `json:"day"`
	LineIdx int    `json:"line_idx"`
}

// pomodoroPresetParams is a patch: a length that is not named stays.
type pomodoroPresetParams struct {
	FocusMin *int `json:"focus_min,omitempty"`
	BreakMin *int `json:"break_min,omitempty"`
	// KeepTimer leaves a running or paused interval alone (the settings hub);
	// without it the timer starts over (the calendar panel's preset buttons).
	KeepTimer bool `json:"keep_timer,omitempty"`
}

type dbusCalendarNotifier struct {
	client *dbus.Client
}

func (n dbusCalendarNotifier) Notify(ctx context.Context, summary, body, urgency string) error {
	if n.client == nil {
		return nil
	}
	notifyCtx, cancel := context.WithTimeout(ctx, dbusNotifyTimeout)
	defer cancel()
	_, err := n.client.Notify(notifyCtx, dbus.Notification{
		AppName: "kaiki",
		Summary: summary,
		Body:    body,
		Icon:    "alarm-symbolic",
		Urgency: dbus.ParseUrgency(urgency),
	})
	return err
}

func buildCalendarService(notifier calendar.Notifier) *calendar.Service {
	return calendar.New(calendarDeps(notifier))
}

func calendarDeps(notifier calendar.Notifier) calendar.Deps {
	home, _ := os.UserHomeDir()
	return calendar.Deps{
		HomeDir:   home,
		ConfigDir: kaikiConfigRoot(),
		StateDir:  kaikiStateDir(),
		DataDir:   kaikiDataDir(),
		Notifier:  notifier,
	}
}

func pomodoroWaybarPayload(st calendar.PomodoroState) protocol.WaybarPayload {
	v := calendar.FormatPomodoroWaybar(st)
	return protocol.WaybarPayload{
		Text:       v.Text,
		Alt:        v.Alt,
		Tooltip:    v.Tooltip,
		Class:      v.Class,
		Percentage: v.Percentage,
	}
}

func themeWaybarPayload(t theme.ResolvedTheme) protocol.WaybarPayload {
	text := t.Short
	if text == "" {
		text = t.ID
	}
	return protocol.WaybarPayload{
		Text: text,
		Alt:  t.Variant,
		// The bar's theme button also opens the settings hub (default config.jsonc).
		Tooltip: fmt.Sprintf("%s (%s · %s)\nLeft click: themes · Right click: settings · Scroll: wallpaper", t.Label, t.ID, t.Variant),
		Class:   t.Variant,
	}
}

func daemonSocketPath() (string, error) {
	return ipc.SocketPath(os.Getenv("XDG_RUNTIME_DIR"))
}

// tryDaemonCall invokes an RPC method on live kaikid; if the daemon is unreachable, returns (false, nil).
func tryDaemonCall(ctx context.Context, method string, params, dst any) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	sockPath, err := daemonSocketPath()
	if err != nil {
		return false, nil
	}
	dialCtx, cancel := context.WithTimeout(ctx, daemonDialTimeout)
	client, err := ipc.Dial(dialCtx, sockPath)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		return false, nil
	}
	defer func() { _ = client.Close() }()
	return true, client.Call(ctx, method, params, dst)
}

// tryDaemonChange is tryDaemonCall for a command that has a --dry-run: that
// one is worked out here, since kaikid would make the change.
func tryDaemonChange(ctx context.Context, dryRun bool, method string, params, dst any) (bool, error) {
	if dryRun {
		return false, nil
	}
	return tryDaemonCall(ctx, method, params, dst)
}

func ensureDir(dir string) error {
	// The directory was validated by calendar.DailyFolderPath (containment, symlinks, no _private).
	return os.MkdirAll(filepath.Clean(dir), 0o750)
}

func waitForResetOrDelay(ctx context.Context, resetCh <-chan struct{}, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-resetCh:
		return true
	case <-t.C:
		return true
	}
}

func resetTimer(t *time.Timer, d time.Duration) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}

func signalNonBlocking(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func parseDaemonFlags(args []string, stderr io.Writer) (string, bool) {
	fs := flag.NewFlagSet("kaikid", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sock := fs.String("socket", "", "override Unix socket path (defaults to $XDG_RUNTIME_DIR/kaiki.sock)")
	if err := fs.Parse(args); err != nil {
		return "", false
	}
	if !requireNoArgs(fs.Args(), "Usage: kaikid [--socket=<path>] | kaikid version", stderr) {
		return "", false
	}
	return *sock, true
}

func isWatchableDailyNote(path string) bool {
	base := filepath.Base(path)
	return !strings.HasPrefix(base, ".") && strings.HasSuffix(strings.ToLower(base), ".md")
}

func connectOptionalDBus() (*dbus.Client, func()) {
	c, err := dbus.ConnectSession()
	if err != nil {
		return nil, func() {}
	}
	return c, func() { _ = c.Close() }
}

func decodeOptionalParams(raw json.RawMessage, dst any) *protocol.RPCError {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	if err := json.Unmarshal(trimmed, dst); err != nil {
		return &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: err.Error()}
	}
	return nil
}

func decodeRequiredParams(raw json.RawMessage, dst any) *protocol.RPCError {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: "params object is required"}
	}
	if err := json.Unmarshal(trimmed, dst); err != nil {
		return &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: err.Error()}
	}
	return nil
}

func mapDomainRPCError(err error) *protocol.RPCError {
	switch {
	case errorsIsAny(err, lang.ErrUnavailable, hypripc.ErrUnavailable, feature.ErrOff):
		return &protocol.RPCError{Code: protocol.CodeUnavailable, Message: err.Error()}
	case errorsIsAny(err, theme.ErrNotFound, feature.ErrUnknown, assets.ErrNotFound, lang.ErrUnknownEntry, plugin.ErrNotFound, calendar.ErrInvalidVault, os.ErrNotExist):
		return &protocol.RPCError{Code: protocol.CodeNotFound, Message: err.Error()}
	case errorsIsAny(err, theme.ErrInvalidTheme, feature.ErrInvalidFile, plugin.ErrInvalid, theme.ErrCyclicInheritance, theme.ErrAlreadyExists, anim.ErrInvalidConfig, calendar.ErrInvalidState, calendar.ErrNoteChanged, overlay.ErrInvalidState, theme.ErrInvalidFontsStore, theme.ErrInvalidUIStore, theme.ErrInvalidTarget,
		desktop.ErrInvalidFile, desktop.ErrUserManaged):
		return &protocol.RPCError{Code: protocol.CodeValidationFailed, Message: err.Error()}
	case errorsIsAny(err,
		theme.ErrInvalidFont, theme.ErrInvalidBundle, theme.ErrInvalidUI, desktop.ErrInvalidValue, plugin.ErrValue,
		assets.ErrInvalidArgument, assets.ErrInvalidAsset, assets.ErrTooLarge,
		menu.ErrInvalidAction, menu.ErrInvalidEntry,
		calendar.ErrInvalidDate, calendar.ErrInvalidTime, calendar.ErrInvalidLine, calendar.ErrInvalidPreset, calendar.ErrInvalidSetting, calendar.ErrUnsafePath,
		overlay.ErrInvalidConfig, overlay.ErrInvalidStyle, overlay.ErrInvalidPosition, overlay.ErrInvalidSize, overlay.ErrInvalidTarget,
	):
		return &protocol.RPCError{Code: protocol.CodeInvalidParams, Message: err.Error()}
	default:
		return &protocol.RPCError{Code: protocol.CodeInternalError, Message: err.Error()}
	}
}

func errorsIsAny(err error, targets ...error) bool {
	for _, target := range targets {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
