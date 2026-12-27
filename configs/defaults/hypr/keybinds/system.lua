-- [System] Session, notifications and the input language.
local k = ...

hl.bind(k.mod .. " + L", hl.dsp.exec_cmd("kaiki menu power --action=lock"), { description = "[System] Lock screen" })
hl.bind(k.mod .. " + M", hl.dsp.exec_cmd("kaiki menu power"), { description = "[System] Power menu" })
hl.bind(k.mod .. " + N", hl.dsp.exec_cmd("kaiki notify toggle"), { description = "[System] Notification center" })
-- The one key for the input language. It cycles what the bar's language button
-- lists: xkb layouts and, with fcitx5, its input methods. A bind per order of
-- pressing and side; it works on the lock screen, where a password may need the
-- other layout, and apps still get their own Alt + Shift shortcuts.
for _, keys in ipairs({ "SHIFT + ALT_L", "ALT + SHIFT_L", "SHIFT + ALT_R", "ALT + SHIFT_R" }) do
	hl.bind(keys, hl.dsp.exec_cmd("kaiki lang next"), { description = "[System] Next input language", locked = true, non_consuming = true })
end
