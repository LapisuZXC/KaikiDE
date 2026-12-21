import QtQuick
import Quickshell
import Quickshell.Io

// What the outside sees of the notification center: the `notify` IPC target
// that `kaiki notify` calls, and the Waybar bell's status and signal.
Scope {
    id: ipc

    required property var center

    function barStatus() {
        const n = ipc.center.unread;
        const glyph = ipc.center.dnd ? "󰂛" : (n > 0 ? "󱅫" : "󰂚");
        const cls = [];
        if (ipc.center.dnd) cls.push("dnd");
        if (n > 0) cls.push("unread");
        if (ipc.center.criticalUnread) cls.push("critical");
        let tip = n === 0 ? "No new notifications" : (n + " unread" + (ipc.center.criticalUnread ? " · critical" : ""));
        if (ipc.center.dnd) tip += " · Do Not Disturb";
        tip += "\nClick: open · Right click: Do Not Disturb";
        return JSON.stringify({
            text: n > 0 ? glyph + " " + n : glyph,
            alt: ipc.center.dnd ? "dnd" : (n > 0 ? "unread" : "none"),
            class: cls,
            tooltip: tip
        });
    }

    // Waybar reads the bell once at login, usually before this shell answers,
    // and keeps the last count across a restart: tell it the shell is here.
    Component.onCompleted: signalBar()

    // Waybar reruns `kaiki waybar notify` on SIGRTMIN+11.
    function signalBar() {
        barSignal.running = false;
        barSignal.running = true;
    }

    Process {
        id: barSignal
        command: ["pkill", "-RTMIN+11", "-x", "waybar"]
    }

    IpcHandler {
        target: "notify"

        function toggle(): void {
            ipc.center.setHub(!ipc.center.hubOpen);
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
            ipc.center.setDnd(mode === "on" ? true : (mode === "off" ? false : !ipc.center.dnd));
        }

        function bar(): string {
            return ipc.barStatus();
        }
    }
}
