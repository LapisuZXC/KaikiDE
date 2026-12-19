#!/usr/bin/env bash
# Records the README media on a live KaikiDE session: one screenshot per built-in
# theme and an animated WebP of theme switches with window motion (hyprimate physics).
#
#   scripts/showcase/showcase.sh [shots|gif|all] [--out DIR] [--workspace N] [--password-file F]
#
# It runs on the real desktop: it switches themes (rewriting the generated app
# configs), sets the built-in wallpapers, opens kitty windows on an empty
# workspace and turns on Do Not Disturb. On exit, even on Ctrl+C, it restores the
# theme, the wallpaper, Do Not Disturb and the workspace, and closes its windows.
#
# The animation needs OBS with the WebSocket server enabled and a scene that captures
# the screen; the password comes from --password-file or $OBS_WS_PASSWORD.
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
THEMES=(kage yomi shiro)

mode="${1:-all}"
[[ $# -gt 0 ]] && shift
OUT="${XDG_CACHE_HOME:-$HOME/.cache}/kaiki/showcase"
WORKSPACE=9
PASSWORD_FILE=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --out) OUT="$2"; shift 2 ;;
        --workspace) WORKSPACE="$2"; shift 2 ;;
        --password-file) PASSWORD_FILE="$2"; shift 2 ;;
        *) echo "showcase: unknown argument $1" >&2; exit 2 ;;
    esac
done
case "$mode" in shots|gif|all) ;; *) echo "usage: $0 [shots|gif|all] [--out DIR] [--workspace N] [--password-file F]" >&2; exit 2 ;; esac

for bin in kaiki hyprctl grim awww kitty swaync-client python3; do
    command -v "$bin" >/dev/null || { echo "showcase: $bin not found" >&2; exit 1; }
done
if [[ "$mode" != shots ]]; then
    command -v ffmpeg >/dev/null || { echo "showcase: ffmpeg not found" >&2; exit 1; }
fi
mkdir -p "$OUT"

obs() {
    local args=()
    [[ -n "$PASSWORD_FILE" ]] && args+=(--password-file "$PASSWORD_FILE")
    python3 -I "$SCRIPT_DIR/obsws.py" "${args[@]}" "$@"
}
dispatch() { hyprctl dispatch "$1" >/dev/null; }

# --- state to restore ---
orig_theme="$(kaiki theme --json current | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
orig_wallpaper="$(awww query | sed -n 's/.*image: //p' | head -n1)"
orig_workspace="$(hyprctl -j activeworkspace | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
orig_dnd="$(swaync-client --get-dnd 2>/dev/null || echo false)"
recording=0
window_pids=()

if [[ "$(hyprctl -j workspaces | python3 -I -c "import json,sys; print(sum(w['windows'] for w in json.load(sys.stdin) if w['id']==$WORKSPACE))")" != 0 ]]; then
    echo "showcase: workspace $WORKSPACE has windows; pick an empty one with --workspace" >&2
    exit 1
fi

restore() {
    set +e
    if [[ "$recording" -eq 1 ]]; then obs StopRecord >/dev/null 2>&1; fi
    for pid in "${window_pids[@]}"; do kill "$pid" 2>/dev/null; done
    kaiki theme switch "$orig_theme" --no-notify >/dev/null 2>&1
    [[ -n "$orig_wallpaper" && -f "$orig_wallpaper" ]] && awww img "$orig_wallpaper" >/dev/null 2>&1
    [[ "$orig_dnd" == true ]] || swaync-client --dnd-off >/dev/null 2>&1
    dispatch "hl.dsp.focus({ workspace = $orig_workspace })"
    echo "showcase: restored theme $orig_theme, wallpaper and workspace $orig_workspace"
}
trap restore EXIT
trap 'exit 130' INT TERM

# --- scene ---
builtin_wallpaper() { find "$REPO_ROOT/configs/wallpapers/$1" -maxdepth 1 -type f | sort | head -n1; }

use_theme() {
    kaiki theme switch "$1" --no-notify >/dev/null
    awww img "$(builtin_wallpaper "$1")" >/dev/null
}

open_window() { # title, command...
    local title="$1"; shift
    # resize_draw_strategy=scale: no "N by M cells" overlay while windows animate.
    setsid kitty --class kaiki-showcase --title "$title" --directory "$REPO_ROOT" \
        -o resize_draw_strategy=scale "$@" >/dev/null 2>&1 &
    window_pids+=("$!")
    sleep 1.2
}

close_window() { # index into window_pids
    kill "${window_pids[$1]}" 2>/dev/null || true
    unset "window_pids[$1]"
    window_pids=("${window_pids[@]}")
    sleep 1.2
}

close_all_windows() {
    while [[ ${#window_pids[@]} -gt 0 ]]; do close_window 0; done
}

# Neutral content only: no shell prompt (it shows user and host), no personal
# files, and no `kaiki theme list` (it lists personal themes too). The windows
# show this checkout's bin/kaiki, which may be newer than the installed one.
[[ -x "$REPO_ROOT/bin/kaiki" ]] || { echo "showcase: run 'make build' first" >&2; exit 1; }
# Neovim is opened after each theme switch: a running lazy.nvim reacts to the
# switch with a "Config Change Detected" popup.
# LazyVim warns about plugin order on start in some setups; the flag only mutes that check.
win_code=(nvim --cmd 'let g:lazyvim_check_order = v:false' -R -n internal/theme/apply.go)
win_log=(sh -c 'git -c safe.directory="$PWD" log --graph --oneline --decorate --color=always -n 40 | cat; exec sleep infinity')
win_help=(sh -c '"$0" help; exec sleep infinity' "$REPO_ROOT/bin/kaiki")
win_anim=(sh -c '"$0" anim status; exec sleep infinity' "$REPO_ROOT/bin/kaiki")
# fastfetch with the theme's logo, from a copy of the config kaiki just wrote minus the
# title line (it shows user@host) and the GPU line (too long for a half-width window).
# An interactive bash runs it from an rc file, so fastfetch reports bash and kitty;
# under `sh -c` it skips the wrapper and names the processes above kitty instead.
ff_config="$OUT/.fastfetch-showcase.jsonc"
ff_rc="$OUT/.fastfetch-showcase.rc"
printf 'fastfetch -c %q\nexec sleep infinity\n' "$ff_config" > "$ff_rc"
win_fetch=(bash --noprofile --rcfile "$ff_rc" -i)
write_ff_config() {
    python3 -I - "${XDG_CONFIG_HOME:-$HOME/.config}/fastfetch/config.jsonc" "$ff_config" <<'PY'
import json, sys
cfg = json.load(open(sys.argv[1]))
drop = ("title", "separator")
cfg["modules"] = [m for m in cfg["modules"] if m not in drop and not (isinstance(m, dict) and m.get("type") == "gpu")]
json.dump(cfg, open(sys.argv[2], "w"), indent=2)
PY
}

swaync-client --dnd-on >/dev/null
dispatch "hl.dsp.focus({ workspace = $WORKSPACE })"
sleep 0.5

if [[ "$mode" == shots || "$mode" == all ]]; then
    for t in "${THEMES[@]}"; do
        use_theme "$t"
        sleep 2.5 # theme reloads and the wallpaper transition settle
        write_ff_config
        open_window "theme engine" "${win_code[@]}"
        open_window "kaiki help" "${win_help[@]}"
        open_window "fastfetch" "${win_fetch[@]}"
        sleep 2
        grim "$OUT/$t.png"
        echo "showcase: $OUT/$t.png"
        close_all_windows
    done
fi

if [[ "$mode" == gif || "$mode" == all ]]; then
    use_theme kage
    sleep 3
    obs StartRecord >/dev/null
    recording=1
    sleep 0.8
    # Windows pop in one by one on the bare wallpaper.
    open_window "log" "${win_log[@]}"
    open_window "kaiki help" "${win_help[@]}"
    open_window "animations" "${win_anim[@]}"
    sleep 0.6
    use_theme yomi; sleep 2.2
    # The newest window has focus; move it across and swap it back.
    dispatch 'hl.dsp.window.move({ direction = "right" })'; sleep 1.2
    dispatch 'hl.dsp.window.swap({ direction = "left" })'; sleep 1.2
    use_theme shiro; sleep 2.2
    dispatch 'hl.dsp.window.fullscreen({ mode = "maximized" })'; sleep 1.2
    dispatch 'hl.dsp.window.fullscreen({ mode = "maximized" })'; sleep 1.2
    close_window 1
    use_theme kage; sleep 2.2
    close_all_windows
    sleep 0.5
    video="$(obs StopRecord | python3 -I -c 'import json,sys; print(json.load(sys.stdin)["outputPath"])')"
    recording=0
    # OBS may still be finalizing the file when StopRecord returns.
    for _ in $(seq 20); do [[ -s "$video" ]] && break; sleep 0.5; done
    sleep 1
    mv "$video" "$OUT/theme-switch.${video##*.}"
    video="$OUT/theme-switch.${video##*.}"
    # Animated WebP: a smooth 24 fps at a fraction of a GIF's size; GitHub renders it.
    ffmpeg -loglevel error -y -i "$video" -vf "fps=24,scale=960:-1:flags=lanczos" \
        -c:v libwebp_anim -quality 70 -loop 0 "$OUT/theme-switch.webp"
    echo "showcase: $OUT/theme-switch.webp ($(du -h "$OUT/theme-switch.webp" | cut -f1))"
fi
