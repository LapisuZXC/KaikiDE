-- [System] Session, notifications and the input language.
local k = ...

hl.bind(k.mod .. " + L", hl.dsp.exec_cmd("kaiki menu power --action=lock"), { description = "[System] Lock screen" })
hl.bind(k.mod .. " + M", hl.dsp.exec_cmd("kaiki menu power"), { description = "[System] Power menu" })
hl.bind(k.mod .. " + N", hl.dsp.exec_cmd("kaiki notify toggle"), { description = "[System] Notification center" })
-- Cycles what the bar's language button lists: xkb layouts and, with fcitx5, its
-- input methods. fcitx5's own Ctrl + Space only switches inside fcitx5.
hl.bind(k.mod .. " + space", hl.dsp.exec_cmd("kaiki lang next"), { description = "[System] Next input language" })
