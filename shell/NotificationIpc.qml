import QtQuick
import Quickshell
import Quickshell.Io

// The shell's `notify` IPC target. `kaiki notify` and the Waybar bell talk to
// kaikid now (ADR-0010); this keeps `qs ipc call notify …` working for scripts
// that used it, through the same calls the hub makes.
Scope {
    id: ipc

    required property var center

    IpcHandler {
        target: "notify"

        // Modes go to kaikid as they are: it resolves a toggle against its
        // own state, not the shell's mirror.
        function toggle(): void {
            ipc.center.rpc("v1/notify.hub", { mode: "toggle" });
        }

        function open(): void {
            ipc.center.setHub(true);
        }

        function close(): void {
            ipc.center.setHub(false);
        }

        function clear(): void {
            ipc.center.clearAll();
        }

        function dnd(mode: string): void {
            ipc.center.rpc("v1/notify.dnd", { mode: mode === "on" || mode === "off" ? mode : "toggle" });
        }
    }
}
