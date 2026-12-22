-- [Apps] Applications. `k` carries shared values from hyprland.lua.
local k = ...

hl.bind(k.mod .. " + Return", hl.dsp.exec_cmd(k.terminal), { description = "[Apps] Terminal (kitty)" })
hl.bind(k.mod .. " + D", hl.dsp.exec_cmd(k.launcher), { description = "[Apps] App launcher (rofi)" })
hl.bind(k.mod .. " + Tab", hl.dsp.exec_cmd("kaiki ui apps"), { description = "[Apps] Apps hub: background apps and open windows" })
hl.bind(k.mod .. " + E", hl.dsp.exec_cmd(k.fileManager), { description = "[Apps] File manager (thunar)" })
