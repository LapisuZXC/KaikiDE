-- [System] Session and notifications.
local k = ...

hl.bind(k.mod .. " + L", hl.dsp.exec_cmd("kaiki menu power --action=lock"), { description = "[System] Lock screen" })
hl.bind(k.mod .. " + M", hl.dsp.exec_cmd("kaiki menu power"), { description = "[System] Power menu" })
hl.bind(k.mod .. " + N", hl.dsp.exec_cmd("swaync-client -t -sw"), { description = "[System] Notification center" })
