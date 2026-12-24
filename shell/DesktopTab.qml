import QtQuick

// Settings hub tab: the desktop itself. The look of the active theme (radius,
// border, cursor) is saved per theme in ui.json; the idle
// times and the volume and brightness keys belong to no theme (desktop.json).
SettingsSection {
    id: tab

    sectionId: "desktop"
    title: "Desktop"
    listOpen: look.pickerOpen
    hint: look.pickerOpen ? "↑↓/jk move · Home/End jump · Enter pick"
        : (onNumber ? "↑↓/jk move · ←→/hl change · Shift step faster · R reset this setting" : "↑↓/jk move · Enter pick · R reset this setting")
    // The two halves name their fields differently ("radius", "idle.lock").
    sources: Object.assign({}, look.sources, system.sources)

    // R on a number is the number's own key (SettingStepper); what reaches
    // here is R on a choice, which names its field with `sourceKey`.
    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        for (var it = tab.Window.activeFocusItem; it && it !== tab; it = it.parent) {
            if (it.sourceKey) {
                look.reset(it.sourceKey);
                return true;
            }
        }
        tab.statusMessage("Move to a row with the arrows, then R restores its default", false);
        return true;
    }

    Flickable {
        anchors.fill: parent
        contentHeight: col.implicitHeight
        clip: true

        Column {
            id: col
            width: parent.width
            spacing: 12

            DesktopLook {
                id: look
                width: parent.width
                kaiki: tab.kaiki
                popupHost: tab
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
