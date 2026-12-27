// Package hypripc implements the native Unix socket client for Hyprland 0.57 (Lua).
package hypripc

import "math"

// VersionInfo describes the `j/version` response from Hyprland.
type VersionInfo struct {
	Branch  string   `json:"branch"`
	Commit  string   `json:"commit"`
	Tag     string   `json:"tag"`
	ABIHash string   `json:"abiHash,omitempty"`
	Flags   []string `json:"flags"`
}

// Workspace describes a Hyprland workspace.
type Workspace struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Monitor describes a physical display from `j/monitors`.
type Monitor struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	RefreshRate float64 `json:"refreshRate"`
	Scale       float64 `json:"scale"`
	// Transform is how the screen is turned: an odd one is by 90 or 270 degrees.
	Transform       int       `json:"transform"`
	Focused         bool      `json:"focused"`
	ActiveWorkspace Workspace `json:"activeWorkspace"`
}

// LogicalWidth returns the fractional-scaled logical width of the monitor.
func (m Monitor) LogicalWidth() int {
	if m.Scale <= 0 {
		return m.Width
	}
	return int(math.Round(float64(m.Width) / m.Scale))
}

// LogicalHeight returns the fractional-scaled logical height of the monitor.
func (m Monitor) LogicalHeight() int {
	if m.Scale <= 0 {
		return m.Height
	}
	return int(math.Round(float64(m.Height) / m.Scale))
}

// ClientInfo describes an open window from `j/clients`.
type ClientInfo struct {
	Address   string    `json:"address"`
	At        [2]int    `json:"at"`
	Size      [2]int    `json:"size"`
	Workspace Workspace `json:"workspace"`
	Floating  bool      `json:"floating"`
	// Fullscreen is 0, WindowMaximized or WindowFullscreen.
	Fullscreen int    `json:"fullscreen"`
	PID        int    `json:"pid"`
	Class      string `json:"class"`
	Title      string `json:"title"`
}

// LayerSurface describes a normalized wlr-layer-shell surface from `j/layers`.
type LayerSurface struct {
	Monitor   string `json:"monitor"`
	Level     int    `json:"level"`
	LevelName string `json:"level_name"`
	Address   string `json:"address"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	W         int    `json:"w"`
	H         int    `json:"h"`
	Namespace string `json:"namespace"`
}

// Bind describes a keybinding from `j/binds`.
type Bind struct {
	Modmask    int    `json:"modmask"`
	Key        string `json:"key"`
	Dispatcher string `json:"dispatcher"`
	Arg        string `json:"arg"`
	// Description is the author's label (`description` in Lua `hl.bind` options,
	// `bindd` in hyprlang); under the Lua config it is the only readable intent.
	Description string `json:"description"`
	// Keycode is set for a key bound by its number, 0 otherwise.
	Keycode int `json:"keycode"`
	// CatchAll binds every key that has no bind of its own.
	CatchAll bool `json:"catch_all"`
	// Submap is empty for a bind of the global map.
	Submap    string `json:"submap"`
	Release   bool   `json:"release"`
	LongPress bool   `json:"longPress"`
}

// PluginInfo describes a loaded Hyprland plugin from `j/plugin list`.
type PluginInfo struct {
	Name        string `json:"name"`
	Author      string `json:"author"`
	Handle      string `json:"handle"`
	Version     string `json:"version"`
	Description string `json:"description"`
}
