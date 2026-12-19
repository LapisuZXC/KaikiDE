-- [Workspaces] Numbered workspaces 1-10 on keys 1-9 and 0; the reference
-- collapses each set into one row.
local k = ...

for i = 1, 10 do
	local key = tostring(i % 10)
	hl.bind(k.mod .. " + " .. key, hl.dsp.focus({ workspace = i }), { description = "[Workspaces] Switch to workspace " .. i })
	hl.bind(k.mod .. " + SHIFT + " .. key, hl.dsp.window.move({ workspace = i }), { description = "[Workspaces] Move window to workspace " .. i })
end

hl.bind(k.mod .. " + S", hl.dsp.workspace.toggle_special("scratchpad"), { description = "[Workspaces] Toggle scratchpad" })
hl.bind(k.mod .. " + SHIFT + S", hl.dsp.window.move({ workspace = "special:scratchpad" }), { description = "[Workspaces] Move window to scratchpad" })
hl.bind(k.mod .. " + mouse_down", hl.dsp.focus({ workspace = "e+1" }), { description = "[Workspaces] Next workspace (scroll)" })
hl.bind(k.mod .. " + mouse_up", hl.dsp.focus({ workspace = "e-1" }), { description = "[Workspaces] Previous workspace (scroll)" })
