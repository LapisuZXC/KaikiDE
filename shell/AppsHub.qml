import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import Quickshell.Hyprland
import Quickshell.Services.SystemTray

// The apps hub, in place of the tray: the background apps (tray items, read
// straight from D-Bus by Quickshell) and the open windows by workspace (from
// kaikid, which knows Hyprland). It slides out from the bar like the
// notification hub and follows its layout: "talismans" draws the shrine
// shelf (AppsKamidana), "stacks" the plain list (AppsPlain).
Scope {
    id: appsHub

    required property var kaiki
    // The notification hub's layout, so the two hubs keep one style.
    property string layout: "talismans"
    property bool shown: false
    // What kaikid last reported: { active, count, workspaces: [{ id, name, windows }] }.
    property var snapshot: ({ active: 0, count: 0, workspaces: [] })
    property string _snapshotText: ""
    // kaikid could not list windows (no Hyprland, or no kaikid): the layouts
    // say so instead of showing an empty desktop.
    property bool windowsUnavailable: false
    readonly property var trayItems: SystemTray.items.values
    // When the focus grab last closed the hub: the click on the bar button
    // that cleared it also runs `kaiki ui apps`, which must not reopen it.
    property real _grabClosedAt: 0

    function toggle() {
        if (!shown && Date.now() - _grabClosedAt < 300) return;
        setShown(!shown);
    }
    function setShown(open) {
        shown = open;
        if (open) refresh();
    }

    function refresh() {
        kaiki.call("v1/apps.windows", null, function(res, err) {
            appsHub.windowsUnavailable = !res;
            if (!res) return;
            // Only a real change replaces the model: a new object rebuilds
            // every delegate, dropping hover and a click in flight, and
            // window titles change all the time.
            const text = JSON.stringify(res);
            if (text === appsHub._snapshotText) return;
            appsHub._snapshotText = text;
            appsHub.snapshot = res;
        });
    }

    function itemName(item) { return item.tooltipTitle || item.title || item.id; }

    // A window or workspace picked in the hub: go there and get out of the way.
    function focusWindow(address) {
        kaiki.call("v1/apps.focus", { address: address }, null);
        setShown(false);
    }
    function closeWindow(address) {
        kaiki.call("v1/apps.close", { address: address }, function() { if (!refreshSoon.running) refreshSoon.start(); });
    }
    function switchTo(id) {
        kaiki.call("v1/apps.workspace", { id: id }, null);
        setShown(false);
    }

    // A tray item: left click opens the app; an item that is only a menu,
    // or a right click, opens its menu.
    function activate(item) {
        if (item.onlyMenu && item.hasMenu) return false;
        item.activate();
        setShown(false);
        return true;
    }

    // The icon of a window's app: its desktop entry's icon, else one named
    // after the class, else a generic one; "" when the icon theme has none of
    // them (AppIcon then draws a letter, not Quickshell's missing-image pattern).
    function windowIcon(cls) {
        // The entries are read in the background, and the lookup itself does
        // not notify: reading the list makes the binding run again.
        const loaded = DesktopEntries.applications.values.length;
        const entry = loaded > 0 ? DesktopEntries.heuristicLookup(cls) : null;
        for (const name of [entry ? entry.icon : "", cls.toLowerCase(), "application-x-executable"]) {
            if (!name) continue;
            if (name.startsWith("/")) return "file://" + encodeURI(name).replace(/#/g, "%23").replace(/\?/g, "%3F");
            const found = Quickshell.iconPath(name, true);
            if (found) return found;
        }
        return "";
    }

    // A tray item's icon, or "" when it names one the icon theme does not
    // have. An item with its own icon directory ("?path=") is left alone.
    function trayIcon(item) {
        const named = /^image:\/\/icon\/([^?]+)$/.exec(item.icon);
        return named && !Quickshell.iconPath(decodeURIComponent(named[1]), true) ? "" : item.icon;
    }

    function workspaceTitle(ws) {
        return ws.windows.length > 0 ? ws.windows[0].title : "";
    }

    // Hyprland's events keep the open hub current: windows come, go, move
    // and get renamed while it is up.
    Connections {
        target: Hyprland
        enabled: appsHub.shown
        function onRawEvent(ev) {
            if (/^(openwindow|closewindow|movewindow|windowtitle|workspace|focusedmon|createworkspace|destroyworkspace)/.test(ev.name) && !refreshSoon.running) refreshSoon.start();
        }
    }
    Connections {
        target: appsHub.kaiki
        function onConnectedChanged() {
            if (appsHub.shown && appsHub.kaiki.connected) appsHub.refresh();
        }
    }
    // At most one refresh per interval, however fast the events come.
    Timer { id: refreshSoon; interval: 150; onTriggered: appsHub.refresh() }

    IpcHandler {
        target: "apps"
        function toggle(): void { appsHub.toggle(); }
        function open(): void { appsHub.setShown(true); }
        function close(): void { appsHub.setShown(false); }
    }

    PanelWindow {
        id: win
        // Hyprland's layer animations (layersIn/layersOut) show and hide it.
        visible: appsHub.shown
        color: "transparent"
        anchors { top: true; right: true; bottom: true }
        margins { top: 8; right: 10; bottom: 10 }
        implicitWidth: Math.min(appsHub.layout === "stacks" ? 410 : 450, (screen ? screen.width : 1280) - 40)
        exclusionMode: ExclusionMode.Normal
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "kaiki-apps-hub"
        WlrLayershell.keyboardFocus: appsHub.shown ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

        HyprlandFocusGrab {
            windows: [win]
            active: appsHub.shown
            onCleared: {
                appsHub._grabClosedAt = Date.now();
                appsHub.setShown(false);
            }
        }

        Rectangle {
            anchors.fill: parent
            radius: appsHub.kaiki.uiRadius
            color: appsHub.kaiki.bg0
            border.width: appsHub.kaiki.uiBorderWidth
            border.color: Qt.tint(appsHub.kaiki.borderIn, Qt.rgba(appsHub.kaiki.accent1.r, appsHub.kaiki.accent1.g, appsHub.kaiki.accent1.b, 0.35))
            clip: true

            // The Loader is a focus scope: it, not the frame, must hold the
            // focus, or the plain layout's filter never gets the keys.
            Loader {
                anchors.fill: parent
                anchors.margins: 14
                focus: appsHub.shown
                Keys.onEscapePressed: appsHub.setShown(false)
                active: appsHub.shown
                sourceComponent: appsHub.layout === "stacks" ? plain : kamidana
            }
        }

        Component { id: kamidana; AppsKamidana { hub: appsHub; kaiki: appsHub.kaiki } }
        Component { id: plain; AppsPlain { hub: appsHub; kaiki: appsHub.kaiki } }
    }
}
