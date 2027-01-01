// Package theme implements KaikiDE theme schemas, inheritance, palette auto-derivation, WCAG validation, and parallel target application.
package theme

import (
	"context"
	"errors"
	"syscall"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// Domain sentinel errors for theme operations.
var (
	ErrNotFound          = errors.New("theme not found")
	ErrInvalidTheme      = errors.New("invalid theme definition")
	ErrCyclicInheritance = errors.New("cyclic theme inheritance")
)

// ClockConfig holds optional desktop-clock defaults bundled with a theme.
type ClockConfig struct {
	Style    string `json:"style,omitempty"`
	Position string `json:"position,omitempty"`
	Size     string `json:"size,omitempty"`
	Font     string `json:"font,omitempty"`
}

// UIConfig holds optional surface geometry and layout overrides in a raw theme.
type UIConfig struct {
	Radius        *int     `json:"radius,omitempty"`
	BorderWidth   *int     `json:"border_width,omitempty"`
	GlowIntensity *float64 `json:"glow_intensity,omitempty"`
	Layout        string   `json:"layout,omitempty"`
	// Launcher is what the launcher key opens in this theme: rofi or eyes.
	Launcher string `json:"launcher,omitempty"`
}

// AnimConfig holds optional animation defaults bundled with a theme.
type AnimConfig struct {
	Engine        string `json:"engine,omitempty"`
	WindowStyle   string `json:"window_style,omitempty"`
	Intensity     string `json:"intensity,omitempty"`
	Speed         string `json:"speed,omitempty"`
	DragEnabled   *bool  `json:"drag_enabled,omitempty"`
	BorderShimmer *bool  `json:"border_shimmer,omitempty"`
	BlurEnabled   *bool  `json:"blur_enabled,omitempty"`
}

// FontConfig holds optional font preferences and package hints in a raw theme.
type FontConfig struct {
	UI       string   `json:"ui,omitempty"`
	Mono     string   `json:"mono,omitempty"`
	CJK      string   `json:"cjk,omitempty"`
	Size     *int     `json:"size,omitempty"`
	Fallback []string `json:"fallback,omitempty"`
	Packages []string `json:"packages,omitempty"`
}

// ResolvedFonts holds normalized font preferences for a theme.
type ResolvedFonts struct {
	UI       string   `json:"ui"`
	Mono     string   `json:"mono"`
	CJK      string   `json:"cjk"`
	Size     int      `json:"size"`
	Fallback []string `json:"fallback,omitempty"`
	Packages []string `json:"packages,omitempty"`
}

// ResolvedUI holds normalized surface geometry and layout defaults for a theme.
type ResolvedUI struct {
	Radius        int     `json:"radius"`
	BorderWidth   int     `json:"border_width"`
	GlowIntensity float64 `json:"glow_intensity"`
	Layout        string  `json:"layout"`
	Launcher      string  `json:"launcher"`
}

// RawTheme describes the raw JSON theme definition.
type RawTheme struct {
	ID               string            `json:"id,omitempty"`
	Extends          string            `json:"extends,omitempty"`
	Order            *int              `json:"order,omitempty"`
	Short            string            `json:"short,omitempty"`
	Label            string            `json:"label,omitempty"`
	Variant          string            `json:"variant,omitempty"`
	IconGlyph        string            `json:"icon_glyph,omitempty"`
	DefaultWallpaper string            `json:"default_wallpaper,omitempty"`
	Cursor           string            `json:"cursor,omitempty"`
	CursorSize       int               `json:"cursor_size,omitempty"`
	IconThemes       []string          `json:"icon_themes,omitempty"`
	Colors           map[string]string `json:"colors,omitempty"`
	ANSI             []string          `json:"ansi,omitempty"`
	Clock            *ClockConfig      `json:"clock,omitempty"`
	UI               *UIConfig         `json:"ui,omitempty"`
	Anim             *AnimConfig       `json:"anim,omitempty"`
	Fonts            *FontConfig       `json:"fonts,omitempty"`
	Fastfetch        *FastfetchConfig  `json:"fastfetch,omitempty"`
	Reading          *ReadingConfig    `json:"reading,omitempty"`
	// Oddities lets the shell be a little wrong, such as an eye of the launcher
	// that watches the user. Absent, a theme based on another takes its choice.
	Oddities *bool `json:"oddities,omitempty"`
}

// ReadingConfig holds a theme's own colors (#rrggbb) for long texts with marked
// words. KaikiDE only carries them; a reading program picks its own color for
// each one that is missing, so the block and any part of it may be left out.
type ReadingConfig struct {
	Text     string `json:"text,omitempty"`
	New      string `json:"new,omitempty"`      // a word met for the first time
	Learning string `json:"learning,omitempty"` // a word being learned
	Note     string `json:"note,omitempty"`     // small text by a word, such as furigana
	Due      string `json:"due,omitempty"`      // the line under a word to review
}

// FastfetchConfig is the theme's own fastfetch logo: separate from the
// wallpapers, because a terminal icon is drawn at about 22 columns and needs its own art.
type FastfetchConfig struct {
	Logo  string `json:"logo,omitempty"`
	Width int    `json:"width,omitempty"`
	Tint  bool   `json:"tint,omitempty"`
}

// Palette stores the complete normalized set of 15 named theme colors (#rrggbb).
type Palette struct {
	BG0       string `json:"bg0"`
	BG1       string `json:"bg1"`
	BG2       string `json:"bg2"`
	BorderIn  string `json:"border_in"`
	FG0       string `json:"fg0"`
	FG1       string `json:"fg1"`
	Muted     string `json:"muted"`
	Accent1   string `json:"accent1"`
	Accent2   string `json:"accent2"`
	Accent1FG string `json:"accent1_fg"`
	OK        string `json:"ok"`
	Warn      string `json:"warn"`
	Err       string `json:"err"`
	Info      string `json:"info"`
	Purple    string `json:"purple"`
}

// ResolvedTheme is a fully resolved and normalized theme ready to apply to targets.
type ResolvedTheme struct {
	ID               string          `json:"id"`
	Order            int             `json:"order"`
	Short            string          `json:"short"`
	Label            string          `json:"label"`
	Variant          string          `json:"variant"`
	IconGlyph        string          `json:"icon_glyph"`
	DefaultWallpaper string          `json:"default_wallpaper,omitempty"`
	Cursor           string          `json:"cursor"`
	CursorSize       int             `json:"cursor_size"`
	IconThemes       []string        `json:"icon_themes"`
	Colors           Palette         `json:"colors"`
	ANSI             []string        `json:"ansi"`
	Clock            ClockConfig     `json:"clock"`
	UI               ResolvedUI      `json:"ui"`
	Anim             AnimConfig      `json:"anim"`
	Fonts            ResolvedFonts   `json:"fonts"`
	Fastfetch        FastfetchConfig `json:"fastfetch"`
	Reading          *ReadingConfig  `json:"reading,omitempty"`
	Oddities         bool            `json:"oddities,omitempty"`
}

// Summary holds compact theme metadata for lists, RPC, and CLI output.
type Summary struct {
	ID        string `json:"id"`
	Order     int    `json:"order"`
	Short     string `json:"short"`
	Label     string `json:"label"`
	Variant   string `json:"variant"`
	IconGlyph string `json:"icon_glyph"`
	Active    bool   `json:"active"`
	// Builtin says the theme compiled into kaiki is the one in effect. It is
	// false for a user copy of it, which can be deleted.
	Builtin bool `json:"builtin"`
	// Base says the theme belongs to KaikiDE's own set although it is installed
	// from its repository, so a list does not offer to delete it.
	Base     bool     `json:"base,omitempty"`
	Swatches []string `json:"swatches,omitempty"`
	// Error says why the theme cannot be used. Such a theme is listed with its
	// ID only, so a typo in its file does not make it vanish from the lists.
	Error string `json:"error,omitempty"`
}

// ValidationResult holds WCAG and schema errors and warnings for a single theme.
type ValidationResult struct {
	ID       string   `json:"id"`
	Valid    bool     `json:"valid"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

// State describes the persistent active theme and selected wallpapers ($XDG_STATE_HOME/kaiki/state.json).
// The active theme is state, not a setting: switching themes must not rewrite a file the user edits.
type State struct {
	Theme      string            `json:"theme"`
	Wallpapers map[string]string `json:"wallpapers,omitempty"`
	// MovedTold lists the themes that left the core and whose new home the user
	// was told about.
	MovedTold []string `json:"moved_told,omitempty"`
}

// Settings holds the user-edited theme settings (~/.config/kaiki/theme.json).
type Settings struct {
	// DefaultTheme is the theme a machine starts with before any switch is recorded in state.
	DefaultTheme string `json:"default_theme,omitempty"`
}

// HyprReloader is the narrow port to Hyprland IPC for config reloads and cursor changes.
type HyprReloader interface {
	Reload(ctx context.Context) error
	SetCursor(ctx context.Context, theme string, size int) error
	// Exec starts a program as Hyprland's own child, so it outlives kaikid.
	Exec(ctx context.Context, cmd string) error
	// ExecOn is Exec for a window that opens on workspace without the focus.
	ExecOn(ctx context.Context, cmd, workspace string) error
	Clients(ctx context.Context) ([]hypripc.ClientInfo, error)
	Monitors(ctx context.Context) ([]hypripc.Monitor, error)
}

// CommandRunner is the seam for invoking external live-reload helpers (gsettings, tmux, swaync-client, pywalfox, awww, notify-send, qdbus6).
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

// SignalSender is the seam for delivering POSIX signals to processes (waybar SIGUSR2 / SIGRTMIN+8).
type SignalSender interface {
	SignalPID(pid int, sig syscall.Signal) error
}

// KittyBroadcaster is the seam for broadcasting palette updates to open Kitty sockets.
type KittyBroadcaster interface {
	BroadcastColors(ctx context.Context, colors map[string]string) error
}

// Deps configures external paths and platform adapters for Service.
type Deps struct {
	HomeDir        string
	ConfigDir      string
	CacheDir       string
	StateDir       string
	DataDir        string
	SystemDataDir  string
	UserThemesDir  string
	UserFontsDir   string
	FontsFile      string
	UIFile         string
	SystemIconsDir string
	SettingsFile   string
	StateFile      string
	ProcDir        string
	WaylandDisplay string
	// LoginDir returns where the login screen reads its theme, or "" when it is
	// off. A function, because it is turned on while kaikid runs.
	LoginDir func() string
	Hypr     HyprReloader
	Runner   CommandRunner
	Signaler SignalSender
	Kitty    KittyBroadcaster
	LookPath func(file string) (string, error)
	// WallpaperCopiesMax is how many bytes the copies of wallpapers may take.
	WallpaperCopiesMax int64
}
