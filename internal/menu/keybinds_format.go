package menu

import (
	"fmt"
	"strings"
)

func cleanExecCommand(arg string) string {
	cleaned := strings.TrimSpace(arg)
	if idx := strings.LastIndex(cleaned, "||"); idx >= 0 {
		cleaned = strings.TrimSpace(cleaned[idx+2:])
	}
	for _, prefix := range []string{"~/.local/bin/", "$HOME/.local/bin/", "/usr/local/bin/", "/usr/bin/"} {
		cleaned = strings.TrimPrefix(cleaned, prefix)
	}
	return strings.TrimSpace(cleaned)
}

func describeLiveBind(dispatcher, arg string) string {
	if isExecDispatcher(dispatcher) {
		cleaned := cleanExecCommand(arg)
		if label := describeKaikiCommand(cleaned); label != "" {
			return label
		}
		return cleaned
	}
	return describeWindowDispatcher(dispatcher, arg)
}

func describeKaikiCommand(cleaned string) string {
	if isSettingsHubCommand(cleaned) {
		return "Settings"
	}
	switch strings.ToLower(cleaned) {
	case "kaiki ui theme", "kaiki tui theme", "kaiki theme switch":
		return "Theme switcher"
	case "kaiki theme wallpaper next":
		return "Next wallpaper"
	case "kaiki theme wallpaper prev":
		return "Previous wallpaper"
	case "kaiki overlay toggle clock":
		return "Toggle desktop clock"
	default:
		return ""
	}
}

func describeWindowDispatcher(dispatcher, arg string) string {
	disp := strings.ToLower(strings.TrimSpace(dispatcher))
	if label, ok := staticWindowAction(disp); ok {
		return label
	}
	trimmedArg := strings.TrimSpace(arg)
	switch disp {
	case "movefocus":
		return "Focus " + normalizeDirection(trimmedArg)
	case "togglespecialworkspace":
		return formatScratchpadAction("Toggle scratchpad", trimmedArg)
	case "workspace", "focusworkspaceoncurrentmonitor":
		return describeWorkspaceArg(trimmedArg)
	case "movetoworkspace", "movetoworkspacesilent":
		return describeMoveWorkspaceArg(trimmedArg)
	default:
		if trimmedArg == "" {
			return dispatcher
		}
		return dispatcher + ": " + trimmedArg
	}
}

func staticWindowAction(disp string) (string, bool) {
	switch disp {
	case "killactive":
		return "Close active window", true
	case "togglefloating":
		return "Toggle floating", true
	case "fullscreen":
		return "Toggle fullscreen", true
	case "movewindow":
		return "Move window", true
	case "resizewindow":
		return "Resize window", true
	default:
		return "", false
	}
}

func normalizeDirection(arg string) string {
	switch strings.ToLower(arg) {
	case "l", "left":
		return "left"
	case "r", "right":
		return "right"
	case "u", "up":
		return "up"
	case "d", "down":
		return "down"
	default:
		return arg
	}
}

func formatScratchpadAction(prefix, name string) string {
	if name == "" {
		return prefix
	}
	return fmt.Sprintf("%s (%s)", prefix, name)
}

func describeWorkspaceArg(arg string) string {
	switch arg {
	case "e+1":
		return "Next workspace"
	case "e-1":
		return "Previous workspace"
	default:
		return "Switch to workspace " + arg
	}
}

func describeMoveWorkspaceArg(arg string) string {
	if name, ok := strings.CutPrefix(arg, "special:"); ok {
		return formatScratchpadAction("Move window to scratchpad", name)
	}
	return "Move window to workspace " + arg
}

// isSettingsHubCommand reports a command that opens the settings hub: on a
// section, or by `kaiki ui wallpaper`, its name in older keybind files.
func isSettingsHubCommand(text string) bool {
	return containsAny(strings.ToLower(text), "kaiki ui settings", "kaiki ui wallpaper")
}
