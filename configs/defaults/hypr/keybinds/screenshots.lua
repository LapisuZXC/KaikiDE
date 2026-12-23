-- [Screenshots] Saved to the XDG pictures folder under Screenshots/ and copied to
-- the clipboard. Laptops without a Print key use SUPER + P.
local k = ...

-- One shell line per mode so a cancelled selection (slurp exits non-zero) does
-- nothing: no empty file, no clipboard change, no sound, no notification.
-- The shutter sound is asked for as soon as the picture is taken (kaikid
-- decides whether it plays: `kaiki sound`), so the notification that follows
-- carries the suppress-sound hint and stays quiet.
local function shot(geometry)
	return [[d="$(xdg-user-dir PICTURES 2>/dev/null || echo "$HOME/Pictures")/Screenshots"; mkdir -p "$d"; f="$d/$(date +%Y-%m-%d_%H-%M-%S).png"; ]]
		.. "grim " .. geometry .. [[ "$f" && { kaiki sound play screen-capture >/dev/null 2>&1; wl-copy --type image/png < "$f" && notify-send -a kaiki -h boolean:suppress-sound:true -i "$f" "Screenshot saved" "$f"; }]]
end

hl.bind("Print", hl.dsp.exec_cmd(shot([[-g "$(slurp)"]])), { description = "[Screenshots] Area" })
hl.bind(k.mod .. " + P", hl.dsp.exec_cmd(shot([[-g "$(slurp)"]])), { description = "[Screenshots] Area" })
hl.bind("SHIFT + Print", hl.dsp.exec_cmd(shot("")), { description = "[Screenshots] Full screen" })
hl.bind(k.mod .. " + SHIFT + P", hl.dsp.exec_cmd(shot("")), { description = "[Screenshots] Full screen" })
