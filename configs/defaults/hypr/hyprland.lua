-- KaikiDE OSS starter Hyprland 0.57 Lua config.
-- Safe to customize directly, or leave intact and put overrides in ~/.config/hypr/user.lua.

local home = os.getenv("HOME") or ""
local xdgConfig = os.getenv("XDG_CONFIG_HOME")
if not xdgConfig or xdgConfig == "" then
	xdgConfig = home .. "/.config"
end

local ok, theme = pcall(dofile, xdgConfig .. "/hypr/theme.lua")
if not ok or type(theme) ~= "table" then
	theme = {
		active_border = { colors = { "rgba(dcdcdeee)", "rgba(8e9099ee)" }, angle = 45 },
		inactive_border = "rgba(27272eaa)",
		shadow_color = 0xbb09090b,
		rounding = 14,
		border_size = 1,
		cursor = "Bibata-Modern-Classic",
		cursor_size = "24",
	}
end

pcall(dofile, xdgConfig .. "/kaiki/generated/hypr-kaiki.lua")

hl.monitor({
	output = "",
	mode = "preferred",
	position = "auto",
	scale = "auto",
})

local terminal = "kitty"
local launcher = "pkill rofi || rofi -show drun"
local fileManager = "thunar"

hl.on("hyprland.start", function()
	hl.exec_cmd("awww-daemon")
	hl.exec_cmd("swaync")
	hl.exec_cmd("waybar")
	hl.exec_cmd("wl-paste --type text --watch cliphist store")
	hl.exec_cmd("wl-paste --type image --watch cliphist store")
	hl.exec_cmd("kaiki theme switch --no-notify")
end)

hl.env("XCURSOR_THEME", theme.cursor or "Bibata-Modern-Classic")
hl.env("XCURSOR_SIZE", tostring(theme.cursor_size or "24"))
hl.env("HYPRCURSOR_THEME", theme.cursor or "Bibata-Modern-Classic")
hl.env("HYPRCURSOR_SIZE", tostring(theme.cursor_size or "24"))
hl.env("QT_QPA_PLATFORM", "wayland")

hl.config({
	xwayland = {
		force_zero_scaling = true,
	},
	general = {
		gaps_in = 5,
		gaps_out = 10,
		border_size = theme.border_size or 1,
		col = {
			active_border = theme.active_border,
			inactive_border = theme.inactive_border,
		},
		layout = "dwindle",
	},
	decoration = {
		rounding = theme.rounding or 14,
		shadow = {
			enabled = true,
			range = 16,
			render_power = 3,
			color = theme.shadow_color,
		},
		blur = {
			enabled = true,
			size = 6,
			passes = 2,
		},
	},
	input = {
		kb_layout = "us",
		follow_mouse = 1,
		touchpad = {
			natural_scroll = true,
		},
	},
})

-- Keybinds live in one module per group under keybinds/. This list is also their
-- order in the keybinds reference (SUPER + /); reorder, add or drop modules here.
-- Each bind's `description = "[Group] text"` names its row and group there.
local keybindCtx = { mod = "SUPER", terminal = terminal, launcher = launcher, fileManager = fileManager }
for _, name in ipairs({ "apps", "kaiki", "system", "windows", "workspaces", "screenshots", "media" }) do
	local path = xdgConfig .. "/hypr/keybinds/" .. name .. ".lua"
	local chunk, err = loadfile(path)
	if chunk then
		local okRun, runErr = pcall(chunk, keybindCtx)
		err = not okRun and runErr or nil
	end
	-- A broken module must not take the remaining keybinds down with it.
	if err then
		hl.notification.create({ text = "keybinds/" .. name .. ".lua: " .. tostring(err), timeout = 10000 })
	end
end

-- Optional personal overrides (installed via `kaiki deploy pack`).
pcall(dofile, xdgConfig .. "/hypr/user.lua")
