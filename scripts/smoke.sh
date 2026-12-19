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
cleanup() {
    if [[ -n "$DAEMON_PID" ]]; then
        kill -TERM "$DAEMON_PID" 2>/dev/null || true
        wait "$DAEMON_PID" 2>/dev/null || true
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
unset WAYLAND_DISPLAY HYPRLAND_INSTANCE_SIGNATURE

mkdir -p -m 0700 "$HOME" "$XDG_RUNTIME_DIR" "$XDG_CONFIG_HOME" "$XDG_CACHE_HOME" "$XDG_STATE_HOME" "$XDG_DATA_HOME"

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

keybinds_out="$("$KAIKI" menu keybinds --list)"
if [[ -z "$keybinds_out" ]]; then
    echo "smoke: empty output from kaiki menu keybinds --list" >&2
    exit 1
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
