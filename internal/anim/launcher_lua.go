package anim

import "strings"

// writeLauncherRules places the two windows of the eye launcher (shell/Launcher.qml) over the
// whole screen: the veil with the blur, and the eyes above it. The effects of hyprimate draw a
// window without blur only, hence two. They come last, for the rules above take the blur away.
//
// The size and the border of every other window belong to the theme; these two are no windows
// to the eye, so what the theme says of a window is not for them.
//
// The handler brings the launcher back after a key that is made for windows, such as the one
// that makes a window float: it would leave the eyes as a tile beside their veil.
func writeLauncherRules(b *strings.Builder) {
	b.WriteString(`
local function launcher_window(name, title, more)
	local rule = {
		name = name,
		match = { class = "^org\\.quickshell$", title = "^" .. title .. "$" },
		float = true,
		pin = true,
		size = { "monitor_w", "monitor_h" },
		move = { 0, 0 },
		border_size = 0,
		rounding = 0,
		no_shadow = true,
		no_dim = true,
		opacity = "1.0 override 1.0 override",
	}
	for k, v in pairs(more) do
		rule[k] = v
	end
	hl.window_rule(rule)
end
launcher_window("kaiki-launcher-veil", "KaikiDE launcher veil", { no_blur = false, no_focus = true, animation = "fade" })
launcher_window("kaiki-launcher", "KaikiDE launcher", { no_blur = true, stay_focused = true })

local function launcher_home(w)
	if not w or not w.mapped or w.class ~= "org.quickshell" then
		return
	end
	if w.title ~= "KaikiDE launcher" and w.title ~= "KaikiDE launcher veil" then
		return
	end
	if w.floating and w.pinned then
		return
	end
	local m, sel = w.monitor, "address:" .. w.address
	if not m then
		return
	end
	-- As the monitor says it: neither scaled nor turned.
	local width, height = m.width / m.scale, m.height / m.scale
	if m.transform % 2 == 1 then
		width, height = height, width
	end
	if not w.floating then
		hl.dispatch(hl.dsp.window.float({ action = "set", window = sel }))
	end
	hl.dispatch(hl.dsp.window.resize({ x = width, y = height, window = sel }))
	hl.dispatch(hl.dsp.window.move({ x = m.x, y = m.y, window = sel }))
	if not w.pinned then
		hl.dispatch(hl.dsp.window.pin({ action = "set", window = sel }))
	end
end
hl.on("window.update_state", function(w)
	-- The state is not settled inside the event.
	hl.timer(function() launcher_home(w) end, { timeout = 1, type = "oneshot" })
end)
`)
}
