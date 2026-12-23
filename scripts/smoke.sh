#!/usr/bin/env bash
set -euo pipefail

BIN_DIR="${1:-./bin}"
KAIKI="$BIN_DIR/kaiki"
KAIKID="$BIN_DIR/kaikid"

if [[ ! -x "$KAIKI" || ! -x "$KAIKID" ]]; then
    echo "smoke: missing executable $KAIKI or $KAIKID" >&2
    exit 1
fi

TMP_ROOT="$(mktemp -d)"
DAEMON_PID=""
BUS_PID=""
cleanup() {
    if [[ -n "$DAEMON_PID" ]]; then
        kill -TERM "$DAEMON_PID" 2>/dev/null || true
        wait "$DAEMON_PID" 2>/dev/null || true
    fi
    if [[ -n "$BUS_PID" ]]; then
        kill -TERM "$BUS_PID" 2>/dev/null || true
        wait "$BUS_PID" 2>/dev/null || true
    fi
    rm -rf "$TMP_ROOT"
}
trap cleanup EXIT

export HOME="$TMP_ROOT/home"
export XDG_RUNTIME_DIR="$TMP_ROOT/run"
export XDG_CONFIG_HOME="$TMP_ROOT/config"
export XDG_CACHE_HOME="$TMP_ROOT/cache"
export XDG_STATE_HOME="$TMP_ROOT/state"
export XDG_DATA_HOME="$TMP_ROOT/data"
# No system sound themes, and players that log instead of playing: the smoke
# test must never make a noise on the machine it runs on.
export XDG_DATA_DIRS="$TMP_ROOT/share"
PLAY_LOG="$TMP_ROOT/play.log"
unset WAYLAND_DISPLAY HYPRLAND_INSTANCE_SIGNATURE
# A bus of its own: on the session's bus kaikid would ask for
# org.freedesktop.Notifications. Set rather than unset, because without an
# address the D-Bus library starts a dbus-launch daemon that outlives the test.
export DBUS_SESSION_BUS_ADDRESS="unix:path=$XDG_RUNTIME_DIR/bus"

mkdir -p -m 0700 "$HOME" "$XDG_RUNTIME_DIR" "$XDG_CONFIG_HOME" "$XDG_CACHE_HOME" "$XDG_STATE_HOME" "$XDG_DATA_HOME"
mkdir -p "$TMP_ROOT/stubs" "$XDG_DATA_HOME/sounds"
for player in pw-play paplay; do
    printf '#!/bin/sh\necho "%s $*" >>"%s"\n' "$player" "$PLAY_LOG" >"$TMP_ROOT/stubs/$player"
    chmod +x "$TMP_ROOT/stubs/$player"
done
export PATH="$TMP_ROOT/stubs:$PATH"
REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cp -r "$REPO_ROOT/configs/sounds/kaiki-shrine" "$XDG_DATA_HOME/sounds/"

"$KAIKI" version >/dev/null
"$KAIKI" theme list >/dev/null
"$KAIKI" theme validate >/dev/null
"$KAIKI" theme switch --dry-run --no-notify >/dev/null
"$KAIKI" anim status >/dev/null
"$KAIKI" anim apply --dry-run --quiet >/dev/null
"$KAIKI" calendar vaults >/dev/null
"$KAIKI" pomodoro status >/dev/null
"$KAIKI" overlay status >/dev/null
"$KAIKI" deploy status >/dev/null
"$KAIKI" deploy apply --dry-run --yes >/dev/null
"$KAIKI" sound --dry-run volume 40 >/dev/null
"$KAIKI" plugin list >/dev/null

shutter="$XDG_DATA_HOME/sounds/kaiki-shrine/stereo/screen-capture.wav"
if ! "$KAIKI" sound status | grep -qF "$shutter"; then
    echo "smoke: kaiki sound status does not resolve the bundled theme:" >&2
    "$KAIKI" sound status >&2
    exit 1
fi

keybinds_out="$("$KAIKI" menu keybinds --list)"
if [[ -z "$keybinds_out" ]]; then
    echo "smoke: empty output from kaiki menu keybinds --list" >&2
    exit 1
fi

# With no dbus-daemon installed kaikid runs without a bus, as it has to anyway.
# The config names no service directories, so nothing can be activated.
if command -v dbus-daemon >/dev/null 2>&1; then
    cat >"$TMP_ROOT/bus.conf" <<EOF
<busconfig>
  <type>session</type>
  <listen>$DBUS_SESSION_BUS_ADDRESS</listen>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
EOF
    dbus-daemon --config-file="$TMP_ROOT/bus.conf" --nofork --nopidfile >"$TMP_ROOT/bus.log" 2>&1 &
    BUS_PID=$!
    for _ in $(seq 1 60); do
        [[ -S "$XDG_RUNTIME_DIR/bus" ]] && break
        sleep 0.05
    done
fi

"$KAIKID" >"$TMP_ROOT/kaikid.log" 2>&1 &
DAEMON_PID=$!

sock="$XDG_RUNTIME_DIR/kaiki.sock"
for _ in $(seq 1 60); do
    if [[ -S "$sock" ]]; then
        break
    fi
    if ! kill -0 "$DAEMON_PID" 2>/dev/null; then
        echo "smoke: kaikid exited prematurely:" >&2
        cat "$TMP_ROOT/kaikid.log" >&2
        exit 1
    fi
    sleep 0.05
done

if [[ ! -S "$sock" ]]; then
    echo "smoke: timed out waiting for $sock" >&2
    cat "$TMP_ROOT/kaikid.log" >&2
    exit 1
fi

health_out="$("$KAIKI" diag health)"
if ! grep -q "kaiki.sock=UP" <<<"$health_out"; then
    echo "smoke: expected kaiki.sock=UP in diag health, got:" >&2
    echo "$health_out" >&2
    exit 1
fi

"$KAIKI" pomodoro --json status >/dev/null
"$KAIKI" theme --json list >/dev/null

play_out="$("$KAIKI" sound play screen-capture)"
if [[ "$play_out" != "screen-capture: played" ]]; then
    echo "smoke: kaiki sound play said '$play_out'" >&2
    exit 1
fi
for _ in $(seq 1 60); do
    grep -qF "$shutter" "$PLAY_LOG" 2>/dev/null && break
    sleep 0.05
done
if ! grep -qF -- "pw-play --volume=0.60 --media-role=Notification -- $shutter" "$PLAY_LOG"; then
    echo "smoke: the player was not run for the screenshot sound:" >&2
    cat "$PLAY_LOG" >&2 || true
    exit 1
fi

kill -TERM "$DAEMON_PID"
wait "$DAEMON_PID"
status=$?
DAEMON_PID=""
if [[ "$status" -ne 0 ]]; then
    echo "smoke: kaikid exited with status $status" >&2
    cat "$TMP_ROOT/kaikid.log" >&2
    exit "$status"
fi

echo "smoke: OK (kaiki + kaikid CLI & IPC verified)"
