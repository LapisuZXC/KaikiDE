import QtQuick
import Quickshell

// Runs the calls kaikid passes on for one IpcHandler (v1/shell.call), as if they
// had come through `qs ipc call`: a key press need not start qs for them.
Scope {
    id: calls

    required property var kaiki
    required property var handler

    Connections {
        target: calls.kaiki

        function onEventReceived(topic, eventType, data) {
            if (topic !== "shell" || eventType !== "call" || !data || data.target !== calls.handler.target) return;
            var fn = calls.handler[data.function];
            if (typeof fn !== "function") {
                console.warn("kaiki: no function", data.target, data.function);
                return;
            }
            // qs turns the text of an argument into the parameter's type. JavaScript
            // does so for numbers, but takes "false" for true.
            fn.apply(calls.handler, (data.args || []).map(function(a) {
                return a === "true" ? true : a === "false" ? false : a;
            }));
        }
    }
}
