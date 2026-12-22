package diag

import (
	"strconv"
	"strings"
)

// Compat says how a Hyprland version relates to the one KaikiDE is built for.
type Compat string

const (
	// CompatOK is the minor series KaikiDE is tested on.
	CompatOK Compat = "ok"
	// CompatTooOld predates the Lua config KaikiDE writes: it will not load.
	CompatTooOld Compat = "too-old"
	// CompatNewer is untested: the Lua API or the hyprimate ABI may have moved.
	CompatNewer Compat = "newer"
	// CompatUnknown means the version could not be read (a git build, no IPC).
	CompatUnknown Compat = "unknown"
)

// The Hyprland minor series KaikiDE targets: the Lua config arrived in 0.57,
// and the hyprimate pin is verified against it. Raise both together.
const (
	hyprMajor = 0
	hyprMinor = 57
)

// HyprCompat classifies a Hyprland tag such as "v0.57.2".
func HyprCompat(tag string) Compat {
	parts := strings.SplitN(strings.TrimPrefix(tag, "v"), ".", 3)
	if len(parts) < 2 {
		return CompatUnknown
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return CompatUnknown
	}
	switch {
	case major < hyprMajor || (major == hyprMajor && minor < hyprMinor):
		return CompatTooOld
	case major > hyprMajor || minor > hyprMinor:
		return CompatNewer
	}
	return CompatOK
}

// HyprTarget is the series KaikiDE targets, for messages ("0.57").
func HyprTarget() string {
	return strconv.Itoa(hyprMajor) + "." + strconv.Itoa(hyprMinor)
}
