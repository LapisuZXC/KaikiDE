-- [Screenshots] Saved to the XDG pictures folder under Screenshots/ and copied to
-- the clipboard. Laptops without a Print key use SUPER + P.
local k = ...

-- One shell line per mode so a cancelled selection (slurp exits non-zero) does
-- nothing: no empty file, no clipboard change, no notification.
local function shot(geometry)
	return [[d="$(xdg-user-dir PICTURES 2>/dev/null || echo "$HOME/Pictures")/Screenshots"; mkdir -p "$d"; f="$d/$(date +%Y-%m-%d_%H-%M-%S).png"; ]]
		.. "grim " .. geometry .. [[ "$f" && wl-copy --type image/png < "$f" && notify-send -a kaiki -i "$f" "Screenshot saved" "$f"]]
end

hl.bind("Print", hl.dsp.exec_cmd(shot([[-g "$(slurp)"]])), { description = "[Screenshots] Area" })
hl.bind(k.mod .. " + P", hl.dsp.exec_cmd(shot([[-g "$(slurp)"]])), { description = "[Screenshots] Area" })
hl.bind("SHIFT + Print", hl.dsp.exec_cmd(shot("")), { description = "[Screenshots] Full screen" })
hl.bind(k.mod .. " + SHIFT + P", hl.dsp.exec_cmd(shot("")), { description = "[Screenshots] Full screen" })
