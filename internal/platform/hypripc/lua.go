package hypripc

import (
	"fmt"
	"strings"
)

// formatFocusWorkspaceLua formats a Hyprland 0.57 Lua dispatcher call to switch workspaces.
func formatFocusWorkspaceLua(id int) string {
	return fmt.Sprintf("hl.dsp.focus({ workspace = %d })", id)
}

// formatExecCmdLua formats an exec Lua dispatcher call with safe string escaping.
func formatExecCmdLua(cmd string) string {
	return fmt.Sprintf("hl.dsp.exec_cmd(%s)", quoteLuaString(cmd))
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
