import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland

// The eye launcher, one of the two (`launcher` in desktop.json). `kaiki ui
// launcher` opens it over the focused screen; kaikid lists the applications
// (v1/launcher.list) and starts the chosen one by its id.
Scope {
    id: launcher

    required property var kaiki

    property bool open: false
    property var screen: null
    property var apps: []
    property var lines: []
    // The launch that is under way, so that a late answer to an earlier one
    // does nothing.
    property int launches: 0
    // A launch waits for its window.
    property bool awaiting: false
    // Something was launched since the launcher opened.
    property bool tried: false
    // The scene stays loaded for whoever chose it: building it is what
    // would make the key feel slow.
    readonly property bool preferred: !!(kaiki.desktopStatus && kaiki.desktopStatus.values.launcher === "eyes")

    function show() {
        let monitor = Hyprland.focusedMonitor, screens = Quickshell.screens;
        screen = screens.find(function(s) { return monitor && s.name === monitor.name; }) || screens[0];
        tried = false;
        open = true;
        refresh();
    }

    function hide() {
        launches++;
        awaiting = false;
        patience.stop();
        open = false;
    }

    // What was listed last shows at once; the answer changes it only when
    // something was installed, removed or set since.
    function refresh() {
        kaiki.call("v1/launcher.list", null, function(res, err) {
            if (!res) {
                if (open && scene) scene.problem = (err && err.message) || "kaikid does not answer";
                return;
            }
            if (JSON.stringify(res.lines) !== JSON.stringify(lines)) lines = res.lines;
            if (JSON.stringify(res.apps) !== JSON.stringify(apps)) apps = res.apps;
            if (open && scene && res.problem && !scene.problem) scene.problem = res.problem;
        });
    }

    readonly property var scene: loader.item ? loader.item.scene : null

    // gaze opens a window as an eye: the chosen one goes there and becomes it.
    readonly property bool handsOver: kaiki.animConfig.window_style === "gaze" && kaiki.animEffective === "hyprimate" && kaiki.motion !== "minimal"

    function launch(app) {
        let turn = ++launches, hands = handsOver;
        tried = true;
        awaiting = hands;
        patience.restart();
        kaiki.call("v1/launcher.launch", { id: app.id }, function(res, err) {
            if (turn !== launches || !open) {
                // The launcher has left already, and a failure must not pass in silence.
                if (err) Quickshell.execDetached(["notify-send", "-a", "kaiki", "--", app.name + " did not start", err.message]);
            } else if (err) {
                launches++;
                awaiting = false;
                patience.stop();
                scene.failed(app.name + " did not start: " + err.message);
            } else if (!hands) {
                settle(null);
            }
        });
    }

    function settle(goal) {
        patience.stop();
        awaiting = false;
        launches++;
        if (open && scene) scene.handOver(goal);
    }

    // Where the window came up, if that is in sight on this screen. Patience
    // goes on: the answer may be late too.
    function follow(address) {
        let turn = launches, monitor = Hyprland.focusedMonitor;
        awaiting = false;
        kaiki.call("v1/launcher.window", { address: address }, function(res) {
            if (turn !== launches) return;
            let x = res ? res.x + res.width / 2 - screen.x : -1, y = res ? res.y + res.height / 2 - screen.y : -1;
            let here = res && monitor && monitor.activeWorkspace && monitor.activeWorkspace.id === res.workspace;
            settle(here && x >= 0 && x < screen.width && y >= 0 && y < screen.height ? { x: x, y: y, width: res.width } : null);
        });
    }

    // A program may be slow, or open no window at all, and so may kaikid. The
    // launcher does not stand in the way until they are done.
    Timer {
        id: patience
        interval: 1500
        onTriggered: launcher.settle(null)
    }

    Connections {
        target: Hyprland
        enabled: launcher.awaiting
        function onRawEvent(event) {
            if (launcher.awaiting && event.name === "openwindow") launcher.follow("0x" + event.data.split(",")[0]);
        }
    }

    onPreferredChanged: if (preferred) refresh()

    ShellCalls { kaiki: launcher.kaiki; handler: launcherIpc }
    IpcHandler {
        id: launcherIpc
        target: "launcher"

        function toggle(): void {
            if (launcher.open) launcher.hide();
            else launcher.show();
        }

        function close(): void {
            launcher.hide();
        }
    }

    LazyLoader {
        id: loader
        active: launcher.preferred || launcher.open

        PanelWindow {
            id: win

            readonly property alias scene: eyes
            // While the application starts the keyboard is free for it.
            readonly property bool choosing: launcher.open && eyes.phase === "open"

            screen: launcher.screen
            visible: launcher.open
            color: "transparent"
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.namespace: "kaiki-launcher"
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.keyboardFocus: choosing ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

            anchors {
                top: true
                bottom: true
                left: true
                right: true
            }

            HyprlandFocusGrab {
                windows: [win]
                // Not again after a launch that failed: the end of the grab
                // that the launch gave up is heard of only then, and would
                // close the launcher with its message.
                active: win.choosing && !launcher.tried
                onCleared: if (win.choosing && !launcher.tried) launcher.hide()
            }

            LauncherScene {
                id: eyes
                anchors.fill: parent
                kaiki: launcher.kaiki
                shown: launcher.open
                lines: launcher.lines
                apps: launcher.apps
                onShownChanged: if (shown) start()
                onLaunched: function(app) { launcher.launch(app); }
                onClosed: launcher.hide()
                Component.onCompleted: if (shown) start()
            }
        }
    }
}
