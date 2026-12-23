-- [Windows] Window management. Arrows act on the active window: plain focuses,
-- CTRL moves, CTRL + SHIFT swaps, ALT resizes. SUPER + SHIFT + up/down stay free
-- for the wallpaper binds in kaiki.lua.
local k = ...

hl.bind(k.mod .. " + Q", hl.dsp.window.close(), { description = "[Windows] Close active window" })
hl.bind(k.mod .. " + V", hl.dsp.window.float({ action = "toggle" }), { description = "[Windows] Toggle floating window" })
hl.bind(k.mod .. " + F", hl.dsp.window.fullscreen(), { description = "[Windows] Toggle fullscreen" })
hl.bind(k.mod .. " + SHIFT + F", hl.dsp.window.fullscreen({ mode = "maximized" }), { description = "[Windows] Toggle maximize" })
hl.bind(k.mod .. " + SHIFT + space", hl.dsp.layout("togglesplit"), { description = "[Windows] Toggle split direction" })

for _, dir in ipairs({ "left", "right", "up", "down" }) do
	hl.bind(k.mod .. " + " .. dir, hl.dsp.focus({ direction = dir }), { description = "[Windows|Focus] Focus " .. dir })
end
for _, dir in ipairs({ "left", "right", "up", "down" }) do
	hl.bind(k.mod .. " + CTRL + " .. dir, hl.dsp.window.move({ direction = dir }), { description = "[Windows|Move] Move window " .. dir })
end
for _, dir in ipairs({ "left", "right", "up", "down" }) do
	hl.bind(k.mod .. " + CTRL + SHIFT + " .. dir, hl.dsp.window.swap({ direction = dir }), { description = "[Windows|Move] Swap window " .. dir })
end

-- Resize steps are in logical pixels; holding the key repeats.
local resizeSteps = { left = { -40, 0 }, right = { 40, 0 }, up = { 0, -40 }, down = { 0, 40 } }
for _, dir in ipairs({ "left", "right", "up", "down" }) do
	local step = resizeSteps[dir]
	hl.bind(k.mod .. " + ALT + " .. dir, hl.dsp.window.resize({ x = step[1], y = step[2], relative = true }), { repeating = true, description = "[Windows|Resize] Resize " .. dir })
end

hl.bind(k.mod .. " + mouse:272", hl.dsp.window.drag(), { mouse = true, description = "[Windows|Mouse] Move window" })
hl.bind(k.mod .. " + mouse:273", hl.dsp.window.resize(), { mouse = true, description = "[Windows|Mouse] Resize window" })
