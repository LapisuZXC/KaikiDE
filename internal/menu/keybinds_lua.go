package menu

import (
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// normalizeLuaBinds rewrites binds from Hyprland's Lua config into the hyprlang
// dispatcher vocabulary the rest of the merge understands. The Lua config reports
// `HL.Dispatcher(<name>)` with an opaque Lua reference id as the arg, so the
// command and most arguments are not recoverable over IPC: the arg is dropped and,
// where a key makes the intent unambiguous (digits, arrows, wheel), derived from it.
func normalizeLuaBinds(live []hypripc.Bind) []hypripc.Bind {
	out := make([]hypripc.Bind, len(live))
	for i, b := range live {
		name, ok := luaDispatcherName(b.Dispatcher)
		if ok {
			b.Dispatcher, b.Arg = legacyDispatcher(name, strings.ToLower(strings.TrimSpace(b.Key)))
		}
		out[i] = b
	}
	return out
}

func luaDispatcherName(dispatcher string) (string, bool) {
	inner, ok := strings.CutPrefix(strings.TrimSpace(dispatcher), "HL.Dispatcher(")
	if !ok {
		return "", false
	}
	return strings.TrimSuffix(inner, ")"), true
}

func legacyDispatcher(name, key string) (dispatcher, arg string) {
	switch name {
	case "exec_cmd":
		return "exec", ""
	case "close":
		return "killactive", ""
	case "float":
		return "togglefloating", ""
	case "drag":
		return "movewindow", ""
	case "move":
		if ws := workspaceFromDigitKey(key); ws != "" {
			return "movetoworkspace", ws
		}
		return "movewindow", ""
	case "resize":
		return "resizewindow", ""
	case "toggle_special":
		return "togglespecialworkspace", ""
	case "focus":
		return focusFromKey(key)
	default:
		return name, ""
	}
}

func focusFromKey(key string) (dispatcher, arg string) {
	if ws := workspaceFromDigitKey(key); ws != "" {
		return "workspace", ws
	}
	switch key {
	case "left", "right", "up", "down":
		return "movefocus", key
	case "mouse_down":
		return "workspace", "e+1"
	case "mouse_up":
		return "workspace", "e-1"
	default:
		return "focus", ""
	}
}

// workspaceFromDigitKey follows the universal 1..9,0 -> workspaces 1..10 layout.
func workspaceFromDigitKey(key string) string {
	if len(key) != 1 || key[0] < '0' || key[0] > '9' {
		return ""
	}
	if key == "0" {
		return "10"
	}
	return key
}

// liveCommandHidden reports an exec bind whose command Hyprland did not expose.
func liveCommandHidden(dispatcher, cmd string) bool {
	return isExecDispatcher(dispatcher) && cmd == ""
}
