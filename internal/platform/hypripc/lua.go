package hypripc

import (
	"fmt"
	"regexp"
	"strings"
)

// formatFocusWorkspaceLua formats a Hyprland 0.57 Lua dispatcher call to switch workspaces.
func formatFocusWorkspaceLua(id int) string {
	return fmt.Sprintf("hl.dsp.focus({ workspace = %d })", id)
}

// windowAddress matches the window addresses Hyprland reports ("0x55d0…").
var windowAddress = regexp.MustCompile(`^0x[0-9a-fA-F]+$`)

// formatWindowSelectorLua names one window by its address for a dispatcher.
func formatWindowSelectorLua(address string) string {
	return fmt.Sprintf(`{ window = "address:%s" }`, address)
}

// formatExecCmdLua formats an exec Lua dispatcher call with safe string escaping.
func formatExecCmdLua(cmd string) string {
	return fmt.Sprintf("hl.dsp.exec_cmd(%s)", quoteLuaString(cmd))
}

func formatExecOnLua(cmd, workspace string) string {
	return fmt.Sprintf("hl.dsp.exec_cmd(%s, { workspace = %s })", quoteLuaString(cmd), quoteLuaString(workspace+" silent"))
}

// quoteLuaString escapes a string as a double-quoted Lua literal.
func quoteLuaString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := range len(s) {
		ch := s[i]
		switch ch {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case 0:
			// Always emit three digits so trailing digits cannot merge with \0 into \ddd in Lua.
			b.WriteString(`\000`)
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}
