package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// Sentinel errors for the TUI layer.
var (
	ErrInvalidMode = errors.New("invalid tui mode")
	ErrNoBackend   = errors.New("tui backend not configured")
)

// Mode selects the active `kaiki tui` tab/mode.
type Mode string

// Supported keyboard TUI modes for KaikiDE.
const (
	ModeKeybinds Mode = "keybinds"
	ModeWiFi     Mode = "wifi"
	ModePower    Mode = "power"
	ModeClip     Mode = "clip"
	ModeTheme    Mode = "theme"
	ModeCalendar Mode = "calendar"
	ModePomodoro Mode = "pomodoro"
)

// Modes returns an ordered list of all TUI tabs.
func Modes() []Mode {
	return []Mode{
		ModeKeybinds,
		ModeWiFi,
		ModePower,
		ModeClip,
		ModeTheme,
		ModeCalendar,
		ModePomodoro,
	}
}

// ParseMode validates a TUI mode name (empty string defaults to ModeKeybinds).
func ParseMode(raw string) (Mode, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" {
		return ModeKeybinds, nil
	}
	m := Mode(norm)
	if !slices.Contains(Modes(), m) {
		return "", fmt.Errorf("%w: %q", ErrInvalidMode, raw)
	}
	return m, nil
}

// Backend is a narrow consumer port from the TUI to KaikiDE data and commands.
// In production this is LiveBackend (kaiki.sock + local fallback); in tests it is an in-memory fake.
type Backend interface {
	CurrentTheme(ctx context.Context) (theme.ResolvedTheme, error)
	ListThemes(ctx context.Context) ([]theme.Summary, error)
	SwitchTheme(ctx context.Context, id string) error

	Keybinds(ctx context.Context, query string) ([]menu.KeybindEntry, error)
	RunKeybind(ctx context.Context, entry menu.KeybindEntry) error

	WiFiStatus(ctx context.Context) (menu.WiFiState, error)
	ToggleWiFi(ctx context.Context, enable bool) error
	ConnectWiFi(ctx context.Context, ssid, password string) error
	ConnectSavedWiFi(ctx context.Context, ssid string) error
	DisconnectWiFi(ctx context.Context, ssid string) error

	PowerActions() []menu.PowerAction
	ExecutePower(ctx context.Context, id string, confirmed bool) error

	ClipList(ctx context.Context) ([]menu.ClipEntry, error)
	ClipCopy(ctx context.Context, rawLine string) error
	ClipDelete(ctx context.Context, rawLine string) error
	ClipWipe(ctx context.Context) error

	CalendarDay(ctx context.Context, day string) ([]calendar.DayItem, error)
	CalendarAdd(ctx context.Context, day, title, timeRange string) (calendar.DayItem, error)
	CalendarToggle(ctx context.Context, day string, item calendar.DayItem) (calendar.DayItem, error)
	CalendarDelete(ctx context.Context, day string, item calendar.DayItem) error

	PomodoroStatus(ctx context.Context) (calendar.PomodoroState, error)
	PomodoroToggle(ctx context.Context) (calendar.PomodoroState, error)
	PomodoroReset(ctx context.Context) (calendar.PomodoroState, error)
	PomodoroSkip(ctx context.Context) (calendar.PomodoroState, error)
	PomodoroSetPreset(ctx context.Context, focusMin, breakMin int) (calendar.PomodoroState, error)

	Subscribe(ctx context.Context) (<-chan protocol.Event, func(), error)
}

// Config supplies construction parameters for a TUI Model.
type Config struct {
	Mode    Mode
	Backend Backend
	Palette Palette
	Now     func() time.Time
	// Hidden tabs are left out; the others keep their digits.
	Hidden []Mode
}
