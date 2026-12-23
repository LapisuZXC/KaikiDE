#!/usr/bin/env bash
# Records the README and demo-page media in an isolated, nested KaikiDE session.
#
#   scripts/showcase/showcase.sh [shots|gif|all|page] [--out DIR] [--workspace N] [--password-file F]
#
#   shots  three screenshots per built-in theme: windows, the settings hub with
#          the notification center, and the theme selector
#   gif    screen recordings through OBS: theme switches with window motion, a tour
#          of the panels, and the hubs
#   all    both
#   page   the demo page (index.html plus WebP media) from what is already in --out
#
# Nothing of the running desktop gets into a frame: the script deploys KaikiDE into
# a throwaway HOME and starts its own Hyprland as a window on an empty workspace,
# with its own runtime dir, D-Bus session, kaikid, Quickshell and Waybar.
# Only the built-in themes exist there, with the theme repositories a clean install
# imports (kaiki-theme-base: Yomi's wallpaper), and the only notifications are
# the ones the script sends. It runs in its own user, PID and mount namespaces, so
# kaiki's reload signals (kitty, waybar) reach only the nested session's processes.
#
# On the running desktop it focuses --workspace, turns on Do Not Disturb and makes
# the nested window fullscreen; on exit, even on Ctrl+C, it restores the
# workspace and Do Not Disturb and removes the throwaway HOME.
#
# The recordings need OBS with the WebSocket server enabled and a scene that captures
# the screen; the password comes from --password-file or $OBS_WS_PASSWORD.
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
THEMES=(kage yomi shiro)
# Keep in step with THEME_REPOS in scripts/install.sh.
THEME_REPOS=("https://github.com/LapisuZXC/kaiki-theme-base")

obs() {
    local args=()
    [[ -n "${PASSWORD_FILE:-}" ]] && args+=(--password-file "$PASSWORD_FILE")
    python3 -I "$SCRIPT_DIR/obsws.py" "${args[@]}" "$@"
}

json_field() { python3 -I -c "import json,sys; print(json.load(sys.stdin)$1)"; }

# ---------------------------------------------------------------------------
# Inner phase: inside the namespaces and the private D-Bus session.
# ---------------------------------------------------------------------------

# The running desktop's Hyprland, reached by its socket path.
live_dispatch() {
    XDG_RUNTIME_DIR="$LIVE_RUNTIME" HYPRLAND_INSTANCE_SIGNATURE="$LIVE_SIG" hyprctl dispatch "$1" >/dev/null
}

use_theme() { # id [notify]
    if [[ "${2:-}" == notify ]]; then
        kaiki theme switch "$1" >/dev/null
    else
        kaiki theme switch "$1" --no-notify >/dev/null
    fi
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

panel() { qs -c kaiki ipc call kaiki "$@" >/dev/null; }
# KaikiDE's notification hub, in the same shell.
hub() { qs -c kaiki ipc call notify "$@" >/dev/null; }

# The panel opens centered (and focused); the notification center slides in on the
# right, so move the hub to the left edge first.
hub_aside() { hyprctl dispatch 'hl.dsp.window.move({ x = 24, y = 60 })' >/dev/null; }
# The panels share one window, which keeps the hub's position: center it again.
panel_center() { # width height
    local x=$(((1280 - $1) / 2)) y=$(((720 - $2) / 2))
    hyprctl dispatch "hl.dsp.window.move({ x = $x, y = $y })" >/dev/null
}

# Plausible notifications, sent into the nested kaikid only.
send_sample_notifications() {
    notify-send -a "Pomodoro" "Focus block finished" "25 minutes done. Take a five-minute break."
    sleep 0.4
    notify-send -a "kaiki" "Wallpapers imported" "2 new wallpapers for yomi"
    sleep 0.4
    notify-send -a "Screenshot" "Screenshot saved" "Copied to the clipboard"
    sleep 0.4
}

# Window contents are neutral: no shell prompt (it shows user and host) and no
# files outside this checkout. `kaiki` is this checkout's bin/kaiki.
setup_windows() {
    win_code=(nvim -R -n internal/theme/apply.go)
    win_log=(sh -c 'git -c safe.directory="$PWD" log --oneline --decorate --color=always -n 40 | cat; exec sleep infinity')
    win_help=(sh -c 'kaiki help; exec sleep infinity')
    win_anim=(sh -c 'kaiki anim status; exec sleep infinity')
    # fastfetch with the theme's logo, from a copy of the config kaiki just wrote minus
    # the title line (user@host) and the GPU line (too long for a half-width window).
    # An interactive bash runs it from an rc file, so fastfetch reports bash and kitty.
    ff_config="$HOME/.fastfetch-showcase.jsonc"
    ff_rc="$HOME/.fastfetch-showcase.rc"
    printf 'fastfetch -c %q\nexec sleep infinity\n' "$ff_config" >"$ff_rc"
    win_fetch=(bash --noprofile --rcfile "$ff_rc" -i)
}

write_ff_config() {
    python3 -I - "$HOME/.config/fastfetch/config.jsonc" "$ff_config" <<'PY'
import json, sys
cfg = json.load(open(sys.argv[1]))
drop = ("title", "separator")
cfg["modules"] = [m for m in cfg["modules"] if m not in drop and not (isinstance(m, dict) and m.get("type") == "gpu")]
json.dump(cfg, open(sys.argv[2], "w"), indent=2)
PY
}

shot() { grim "$OUT/$1.png"; echo "showcase: $OUT/$1.png"; }

inner_shots() {
    for t in "${THEMES[@]}"; do
        use_theme "$t"
        sleep 2.5 # theme reloads and the wallpaper transition settle
        write_ff_config
        open_window "theme engine" "${win_code[@]}"
        open_window "kaiki help" "${win_help[@]}"
        open_window "fastfetch" "${win_fetch[@]}"
        sleep 2
        shot "$t"
        close_all_windows

        # The settings hub with the notification center beside it.
        hub clear
        send_sample_notifications
        panel open settings
        sleep 1
        hub_aside
        hub open
        sleep 1.5
        shot "$t-hub"
        hub close
        panel close
        sleep 0.8

        panel open theme
        sleep 0.5
        panel_center 480 440
        sleep 1.8 # the move animation settles
        shot "$t-themes"
        panel close
        sleep 0.8
    done
}

record_start() {
    obs StartRecord >/dev/null
    recording=1
    sleep 0.8
}

record_stop() { # name
    local video
    video="$(obs StopRecord | json_field '["outputPath"]')"
    recording=0
    # OBS may still be finalizing the file when StopRecord returns.
    for _ in $(seq 20); do [[ -s "$video" ]] && break; sleep 0.5; done
    sleep 1
    # OBS records the microphone along with the screen by default: keep the picture only.
    ffmpeg -loglevel error -y -i "$video" -map 0:v -c copy "$OUT/$1.${video##*.}"
    rm -f "$video"
    echo "showcase: $OUT/$1.${video##*.}"
}

inner_gif() {
    # 1. Theme switches with windows moving (hyprimate physics when it is built).
    use_theme kage
    sleep 3
    record_start
    open_window "log" "${win_log[@]}"
    open_window "kaiki help" "${win_help[@]}"
    open_window "animations" "${win_anim[@]}"
    sleep 0.6
    use_theme yomi; sleep 2.2
    # The newest window has focus; move it across and swap it back.
    hyprctl dispatch 'hl.dsp.window.move({ direction = "right" })' >/dev/null; sleep 1.2
    hyprctl dispatch 'hl.dsp.window.swap({ direction = "left" })' >/dev/null; sleep 1.2
    use_theme shiro; sleep 2.2
    hyprctl dispatch 'hl.dsp.window.fullscreen({ mode = "maximized" })' >/dev/null; sleep 1.2
    hyprctl dispatch 'hl.dsp.window.fullscreen({ mode = "maximized" })' >/dev/null; sleep 1.2
    close_window 1
    use_theme kage; sleep 2.2
    close_all_windows
    sleep 0.5
    record_stop theme-switch

    # 2. The panels: the theme selector following switches, the hub, notifications.
    hub clear
    sleep 1
    record_start
    panel open theme; sleep 0.5
    panel_center 480 440; sleep 1
    use_theme yomi notify; sleep 2.2
    use_theme shiro notify; sleep 2.2
    use_theme kage notify; sleep 2
    panel close; sleep 0.8
    panel open settings; sleep 1
    hub_aside; sleep 1
    send_sample_notifications
    sleep 1.5
    hub open; sleep 2.5
    hub close; sleep 0.8
    panel close; sleep 1
    record_stop panels

    # 3. The hubs: sections of the settings hub, notifications as talismans and in the
    # paranormal hub, and the apps hub over open windows, each in another theme.
    hub clear
    use_theme yomi
    sleep 2.5
    write_ff_config
    open_window "theme engine" "${win_code[@]}"
    open_window "fastfetch" "${win_fetch[@]}"
    sleep 1
    record_start
    panel open settings; sleep 0.5
    panel_center 900 540; sleep 1.5
    local section
    for section in animations clock desktop sounds; do
        panel toggleSection settings "$section"; sleep 1.8
    done
    panel close; sleep 1
    send_sample_notifications
    sleep 2
    hub open; sleep 3.5
    use_theme kage; sleep 3
    hub close; sleep 1
    qs -c kaiki ipc call apps open >/dev/null; sleep 3.5
    use_theme shiro; sleep 3
    qs -c kaiki ipc call apps close >/dev/null; sleep 1
    record_stop hubs
    close_all_windows
}

inner_main() {
    local mode="$1"
    window_pids=()
    recording=0
    hypr_pid=""

    inner_cleanup() {
        set +e
        if [[ "$recording" -eq 1 ]]; then obs StopRecord >/dev/null 2>&1; fi
        for pid in "${window_pids[@]}"; do kill "$pid" 2>/dev/null; done
        [[ -n "$hypr_pid" ]] && kill "$hypr_pid" 2>/dev/null
    }
    trap inner_cleanup EXIT
    trap 'exit 130' INT TERM

    # Services the private bus starts on demand (portals)
    # must land in the nested session, never on the running desktop: point the bus at
    # the nested display before anything can trigger an activation. An empty runtime
    # dir gives the nested Hyprland the socket wayland-1; it is checked below.
    dbus-update-activation-environment WAYLAND_DISPLAY=wayland-1
    # WAYLAND_DISPLAY here still names the running desktop: Hyprland opens as a window there.
    Hyprland >"$HOME/.hyprland.log" 2>&1 &
    hypr_pid=$!
    local sock=""
    for _ in $(seq 100); do
        sock="$(find "$XDG_RUNTIME_DIR/hypr" -name .socket.sock 2>/dev/null | head -n1 || true)"
        [[ -n "$sock" && -S "$XDG_RUNTIME_DIR/wayland-1" ]] && break
        sleep 0.2
    done
    [[ -n "$sock" && -S "$XDG_RUNTIME_DIR/wayland-1" ]] || {
        echo "showcase: the nested Hyprland did not start on wayland-1" >&2
        tail -n 20 "$HOME/.hyprland.log" >&2
        exit 1
    }
    HYPRLAND_INSTANCE_SIGNATURE="$(basename "$(dirname "$sock")")"
    export HYPRLAND_INSTANCE_SIGNATURE
    export WAYLAND_DISPLAY=wayland-1
    # The nested output follows its window: fullscreen gives the desktop's logical
    # size (a smaller window would make Hyprland shrink the output on the next resize).
    sleep 1
    live_dispatch 'hl.dsp.window.fullscreen({ mode = "fullscreen" })'
    for _ in $(seq 50); do [[ -S "$XDG_RUNTIME_DIR/kaiki.sock" ]] && break; sleep 0.2; done
    sleep 3

    # The session's startup `kaiki theme switch` signals waybar while it is still
    # starting, which can kill it; make sure one is up.
    if ! hyprctl -j layers | grep -q '"namespace": "waybar"'; then
        hyprctl dispatch 'hl.dsp.exec_cmd("waybar")' >/dev/null
        sleep 2
    fi

    setup_windows
    if [[ "$mode" == hold ]]; then
        printf 'export XDG_RUNTIME_DIR=%q HYPRLAND_INSTANCE_SIGNATURE=%q WAYLAND_DISPLAY=wayland-1 DBUS_SESSION_BUS_ADDRESS=%q HOME=%q\n' \
            "$XDG_RUNTIME_DIR" "$HYPRLAND_INSTANCE_SIGNATURE" "$DBUS_SESSION_BUS_ADDRESS" "$HOME" >"$OUT/session.env"
        echo "showcase: holding the session; its environment is in $OUT/session.env"
        sleep infinity
    fi
    if [[ "$mode" == gif || "$mode" == all ]]; then inner_gif; fi
    if [[ "$mode" == shots || "$mode" == all ]]; then inner_shots; fi
}

if [[ "${1:-}" == --inner ]]; then
    shift
    inner_main "$@"
    exit 0
fi

# ---------------------------------------------------------------------------
# Outer phase: on the running desktop.
# ---------------------------------------------------------------------------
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
case "$mode" in
    shots|gif|all|page|hold) ;;
    *) echo "usage: $0 [shots|gif|all|page] [--out DIR] [--workspace N] [--password-file F]" >&2; exit 2 ;;
esac
mkdir -p "$OUT"
OUT="$(cd -- "$OUT" && pwd)"

# The demo page: WebP copies of what is in --out, next to a static index.html.
if [[ "$mode" == page ]]; then
    for bin in magick ffmpeg; do
        command -v "$bin" >/dev/null || { echo "showcase: $bin not found" >&2; exit 1; }
    done
    page="$OUT/page"
    mkdir -p "$page"
    for png in "$OUT"/*.png; do
        [[ -e "$png" ]] || continue
        magick "$png" -strip -quality 88 "$page/$(basename "${png%.png}").webp"
    done
    for video in "$OUT"/*.mkv "$OUT"/*.mp4; do
        [[ -e "$video" ]] || continue
        # Animated WebP: a smooth 24 fps at a fraction of a GIF's size.
        ffmpeg -loglevel error -y -i "$video" -vf "fps=24,scale=1280:-1:flags=lanczos" \
            -c:v libwebp_anim -quality 72 -loop 0 "$page/$(basename "${video%.*}").webp"
    done
    cp "$SCRIPT_DIR/page.html" "$page/index.html"
    echo "showcase: $page/index.html"
    exit 0
fi

for bin in kaiki hyprctl grim kitty waybar awww qs Hyprland unshare dbus-run-session python3 notify-send nvim fastfetch; do
    command -v "$bin" >/dev/null || { echo "showcase: $bin not found" >&2; exit 1; }
done
[[ -x "$REPO_ROOT/bin/kaiki" && -x "$REPO_ROOT/bin/kaikid" ]] || { echo "showcase: run 'make build' first" >&2; exit 1; }
if [[ "$mode" == gif || "$mode" == all ]]; then
    command -v ffmpeg >/dev/null || { echo "showcase: ffmpeg not found" >&2; exit 1; }
    obs GetVersion >/dev/null || { echo "showcase: cannot reach OBS" >&2; exit 1; }
fi

LIVE_RUNTIME="$XDG_RUNTIME_DIR"
LIVE_SIG="$HYPRLAND_INSTANCE_SIGNATURE"
LIVE_WAYLAND="$LIVE_RUNTIME/${WAYLAND_DISPLAY:-wayland-1}"
orig_workspace="$(hyprctl -j activeworkspace | json_field '["id"]')"
# The bar module prints the current state first and then keeps running, hence the timeout.
bar_state="$(timeout 3 kaiki waybar notify 2>/dev/null | head -n1 || true)"
orig_dnd=false
[[ "$bar_state" == *'"alt":"dnd"'* ]] && orig_dnd=true

if [[ "$(hyprctl -j workspaces | python3 -I -c "import json,sys; print(sum(w['windows'] for w in json.load(sys.stdin) if w['id']==$WORKSPACE))")" != 0 ]]; then
    echo "showcase: workspace $WORKSPACE has windows; pick an empty one with --workspace" >&2
    exit 1
fi

# Hyprland's socket path must stay under 108 bytes, so the runtime dir is short.
session_home="$(mktemp -d)"
session_run="$(mktemp -d /tmp/kss.XXXXXX)"
chmod 700 "$session_run"

restore() {
    set +e
    [[ "$orig_dnd" == true ]] || qs -c kaiki ipc call notify dnd off >/dev/null 2>&1
    hyprctl dispatch "hl.dsp.focus({ workspace = $orig_workspace })" >/dev/null
    rm -rf "$session_home" "$session_run"
    echo "showcase: restored workspace $orig_workspace and Do Not Disturb"
}
trap restore EXIT
trap 'exit 130' INT TERM

# --- the throwaway HOME ---
H="$session_home"
# GTK_A11Y=none: the private bus has no accessibility service, and GTK programs would
# wait for one.
base_env=(env -i PATH="$REPO_ROOT/bin:/usr/local/bin:/usr/bin" HOME="$H" XDG_RUNTIME_DIR="$session_run"
    LANG="${LANG:-C.UTF-8}" GTK_A11Y=none NO_AT_BRIDGE=1)
mkdir -p "$H/.local/share/kaiki/wallpapers" "$H/.config/quickshell/kaiki" "$H/.config/nvim" "$H/.config/hypr"
cp -r "$REPO_ROOT"/configs/wallpapers/*/ "$H/.local/share/kaiki/wallpapers/"
cp "$REPO_ROOT"/shell/*.qml "$H/.config/quickshell/kaiki/"
cp -r "$REPO_ROOT"/shell/shaders "$H/.config/quickshell/kaiki/"
mkdir -p "$H/.local/share/sounds"
cp -r "$REPO_ROOT"/configs/sounds/*/ "$H/.local/share/sounds/"
# The apps hub looks a window's icon up by its class; the scene's windows are kitty.
if [[ -f /usr/share/icons/hicolor/256x256/apps/kitty.png ]]; then
    install -Dm644 /usr/share/icons/hicolor/256x256/apps/kitty.png \
        "$H/.local/share/icons/hicolor/256x256/apps/kaiki-showcase.png"
fi
# hyprimate is a user-space build; borrow it read-only when this machine has one.
if [[ -f "$HOME/.local/share/kaiki/hyprimate/hyprimate.so" ]]; then
    ln -s "$HOME/.local/share/kaiki/hyprimate" "$H/.local/share/kaiki/hyprimate"
fi
# No WAYLAND_DISPLAY here, so kaiki treats the session as offline and signals nothing.
"${base_env[@]}" kaiki deploy apply --yes --skip-systemd >"$H/.deploy.log" 2>&1 \
    || { echo "showcase: deploy into the throwaway HOME failed:" >&2; tail -n 20 "$H/.deploy.log" >&2; exit 1; }
"${base_env[@]}" kaiki anim apply >/dev/null 2>&1 || true
# The frames show what a clean install looks like, so the session imports the
# same theme repositories install.sh does.
for repo in "${THEME_REPOS[@]}"; do
    "${base_env[@]}" kaiki theme import "$repo" >>"$H/.deploy.log" 2>&1 \
        || { echo "showcase: import of $repo failed:" >&2; tail -n 5 "$H/.deploy.log" >&2; exit 1; }
done

# A plain Neovim with the generated colorscheme, not anyone's personal setup.
cat >"$H/.config/nvim/init.lua" <<'LUA'
vim.o.termguicolors = true
vim.o.number = true
vim.o.cursorline = true
vim.o.laststatus = 2
vim.opt.shortmess:append("I")
pcall(vim.cmd.colorscheme, "kaiki")
LUA
cat >"$H/.config/hypr/user.lua" <<'LUA'
-- Showcase session: the output follows the (fullscreen) window at scale 1, and no
-- first-start dialogs or banners. The generated config starts kaikid and the shell.
hl.monitor({ output = "WAYLAND-1", mode = "preferred", position = "0x0", scale = 1 })
hl.config({
	ecosystem = { no_update_news = true, no_donation_nag = true },
	misc = { disable_watchdog_warning = true },
})
-- kitty asks to be maximized on map now and then; the scene wants tiled windows.
hl.window_rule({ name = "showcase-tiled", match = { class = "^kaiki-showcase$" }, suppress_event = "maximize" })
LUA

# --- run ---
qs -c kaiki ipc call notify dnd on >/dev/null
hyprctl dispatch "hl.dsp.focus({ workspace = $WORKSPACE })" >/dev/null
sleep 0.5

inner_env=(
    "${base_env[@]}"
    WAYLAND_DISPLAY="$LIVE_WAYLAND"
    OUT="$OUT" LIVE_RUNTIME="$LIVE_RUNTIME" LIVE_SIG="$LIVE_SIG"
    PASSWORD_FILE="$PASSWORD_FILE"
)
[[ -n "${OBS_WS_PASSWORD:-}" ]] && inner_env+=(OBS_WS_PASSWORD="$OBS_WS_PASSWORD")
# bash, not dbus-run-session, is the namespace's PID 1: it reaps orphans silently.
"${inner_env[@]}" unshare --user --map-current-user --pid --fork --kill-child --mount --mount-proc \
    bash -c 'dbus-run-session -- bash "$0" --inner "$1"; exit $?' "$SCRIPT_DIR/showcase.sh" "$mode"
