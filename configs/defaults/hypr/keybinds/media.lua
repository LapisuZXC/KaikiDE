-- [Media] Hardware keys. The keybinds reference lists plain XF86 keys only in a search.
-- `kaiki osd` runs wpctl or brightnessctl and shows the new level in the shell's OSD.
hl.bind("XF86AudioRaiseVolume", hl.dsp.exec_cmd("kaiki osd volume up"), { locked = true, repeating = true, description = "[Media] Volume up" })
hl.bind("XF86AudioLowerVolume", hl.dsp.exec_cmd("kaiki osd volume down"), { locked = true, repeating = true, description = "[Media] Volume down" })
hl.bind("XF86AudioMute", hl.dsp.exec_cmd("kaiki osd volume mute"), { locked = true, repeating = true, description = "[Media] Mute" })
hl.bind("XF86MonBrightnessUp", hl.dsp.exec_cmd("kaiki osd brightness up"), { locked = true, repeating = true, description = "[Media] Brightness up" })
hl.bind("XF86MonBrightnessDown", hl.dsp.exec_cmd("kaiki osd brightness down"), { locked = true, repeating = true, description = "[Media] Brightness down" })
