-- [Kaiki] KaikiDE surfaces: themes, wallpapers, calendar, clipboard, this reference.
local k = ...

hl.bind(k.mod .. " + SHIFT + T", hl.dsp.exec_cmd("kaiki ui theme"), { description = "[Kaiki] Theme switcher" })
hl.bind(k.mod .. " + SHIFT + W", hl.dsp.exec_cmd("kaiki ui wallpaper"), { description = "[Kaiki] Wallpaper & configuration hub" })
hl.bind(k.mod .. " + SHIFT + up", hl.dsp.exec_cmd("kaiki theme wallpaper next"), { description = "[Kaiki] Next wallpaper" })
hl.bind(k.mod .. " + SHIFT + down", hl.dsp.exec_cmd("kaiki theme wallpaper prev"), { description = "[Kaiki] Previous wallpaper" })
hl.bind(k.mod .. " + SHIFT + C", hl.dsp.exec_cmd("kaiki calendar open"), { description = "[Kaiki] Calendar & Pomodoro" })
hl.bind(k.mod .. " + SHIFT + V", hl.dsp.exec_cmd("kaiki ui clip"), { description = "[Kaiki] Clipboard history" })
hl.bind(k.mod .. " + slash", hl.dsp.exec_cmd("kaiki ui keybinds"), { description = "[Kaiki] Keybinds reference" })
