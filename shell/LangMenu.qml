import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import Quickshell.Hyprland

// The Waybar language dropdown. `kaiki ui lang` opens it under the cursor with
// `qs ipc call lang toggleAt <x> <y>`; kaikid owns the list (v1/lang.list) and the
// switch (v1/lang.set), so this file only shows rows and sends the chosen id.
Scope {
    id: menu

    required property var kaiki

    property bool open: false
    property var entries: []
    property string source: ""
    property string errorText: ""
    property int selectedIdx: 0
    // Cursor position in global layout coordinates; -1 opens at the top right.
    property int anchorX: -1
    property int anchorY: -1
    property string pendingId: ""

    readonly property int rowHeight: 36
    readonly property int menuWidth: 280
    readonly property int edgeGap: 10
    // Waybar floats 6 px from the top and is 32 px tall; the menu opens just below it.
    readonly property int barBottom: 44

    function show(x, y) {
        anchorX = x;
        anchorY = y;
        entries = [];
        errorText = "";
        open = true;
        refresh();
    }

    function hide() {
        open = false;
    }

    function refresh() {
        if (!kaiki) return;
        kaiki.call("v1/lang.list", null, function(res, err) {
            if (!res) {
                errorText = (err && err.message) ? err.message : "No input source";
                return;
            }
            source = res.source || "";
            entries = res.entries || [];
            selectedIdx = 0;
            for (var i = 0; i < entries.length; i++) {
                if (entries[i].active) selectedIdx = i;
            }
        });
    }

    function move(delta) {
        if (entries.length === 0) return;
        selectedIdx = (selectedIdx + delta + entries.length) % entries.length;
    }

    function choose(idx) {
        if (idx < 0 || idx >= entries.length) return;
        pendingId = entries[idx].id;
        hide();
        // fcitx5 can keep a method per window. Switching after the menu has given
        // keyboard focus back makes the switch land on the window the user types in.
        switchTimer.restart();
    }

    function screenAt(x, y) {
        var screens = Quickshell.screens;
        for (var i = 0; i < screens.length; i++) {
            var s = screens[i];
            if (x >= s.x && x < s.x + s.width && y >= s.y && y < s.y + s.height) return s;
        }
        return screens.length > 0 ? screens[0] : null;
    }

    Timer {
        id: switchTimer
        interval: 150
        onTriggered: {
            if (menu.kaiki && menu.pendingId) menu.kaiki.call("v1/lang.set", { id: menu.pendingId }, null);
            menu.pendingId = "";
        }
    }

    IpcHandler {
        target: "lang"

        function toggle(): void {
            if (menu.open) menu.hide();
            else menu.show(-1, -1);
        }

        function toggleAt(x: int, y: int): void {
            if (menu.open) menu.hide();
            else menu.show(x, y);
        }

        function close(): void {
            menu.hide();
        }
    }

    PanelWindow {
        id: win

        readonly property var targetScreen: menu.screenAt(Math.max(menu.anchorX, 0), Math.max(menu.anchorY, 0))
        readonly property int screenW: targetScreen ? targetScreen.width : 1280
        readonly property int localX: targetScreen ? menu.anchorX - targetScreen.x : menu.anchorX
        readonly property int localY: targetScreen ? menu.anchorY - targetScreen.y : menu.anchorY

        screen: targetScreen
        visible: menu.open
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.namespace: "kaiki-lang"
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.keyboardFocus: menu.open ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None

        anchors {
            top: true
            left: true
        }

        margins {
            left: menu.anchorX < 0
                ? win.screenW - menu.menuWidth - menu.edgeGap
                : Math.max(menu.edgeGap, Math.min(win.localX - menu.menuWidth / 2, win.screenW - menu.menuWidth - menu.edgeGap))
            top: (menu.anchorY < 0 || win.localY < menu.barBottom) ? menu.barBottom : win.localY + 8
        }

        implicitWidth: menu.menuWidth
        implicitHeight: card.implicitHeight

        onVisibleChanged: {
            if (!visible) return;
            Qt.callLater(function() { card.forceActiveFocus(); });
            cardIn.restart();
        }

        // The menu unfolds from its top edge, under the bar: a scale, not a
        // slide, so it never leaves its window and gets cut.
        ParallelAnimation {
            id: cardIn
            NumberAnimation { target: card; property: "opacity"; from: 0; to: 1; duration: menu.kaiki.ms(160); easing.type: Easing.OutCubic }
            NumberAnimation { target: cardScale; property: "yScale"; from: 0.92; to: 1; duration: menu.kaiki.ms(200); easing.type: Easing.OutCubic }
        }

        HyprlandFocusGrab {
            windows: [win]
            active: menu.open
            onCleared: menu.hide()
        }

        LangMenuCard {
            id: card
            anchors.fill: parent
            owner: menu
            transform: Scale { id: cardScale; origin.y: 0 }
        }
    }
}
