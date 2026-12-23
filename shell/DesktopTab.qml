import QtQuick

// Settings hub tab: the desktop itself. The look of the active theme (radius,
// border, glow, card layout, cursor) is saved per theme in ui.json; the idle
// times and the volume and brightness keys belong to no theme (desktop.json).
SettingsSection {
    id: tab

    sectionId: "desktop"
    title: "Desktop"
    hint: sourceHint !== "" ? sourceHint : "←↑↓→/hjkl · Enter · R row default"
    // The two halves name their fields differently ("radius", "idle.lock").
    sources: Object.assign({}, look.sources, system.sources)

    // The SettingRow the keyboard focus is in, if any.
    function focusedRow() {
        for (var it = tab.Window.activeFocusItem; it && it !== tab; it = it.parent) {
            if (it.settingRow === true) return it;
        }
        return null;
    }

    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        var row = focusedRow();
        if (row) row.resetRequested();
        else tab.statusMessage("Move to a row with the arrows, then R restores its default", false);
        return true;
    }

    Flickable {
        anchors.fill: parent
        contentHeight: col.implicitHeight
        clip: true

        Column {
            id: col
            width: parent.width
            spacing: 14

            DesktopLook {
                id: look
                width: parent.width
                kaiki: tab.kaiki
                onStatusMessage: function(msg, isError) { tab.statusMessage(msg, isError); }
            }

            DesktopSystem {
                id: system
                width: parent.width
                kaiki: tab.kaiki
                onStatusMessage: function(msg, isError) { tab.statusMessage(msg, isError); }
            }
        }
    }
}
