import QtQuick

// An on/off setting of the settings hub: "Blur            On [ =]". Enter,
// Space or a click anywhere on the row turns it over.
SettingRow {
    id: toggle

    property bool checked: false
    // The setting does nothing right now; `note` says why.
    property bool dim: false

    signal toggled(bool checked)

    opacity: dim ? 0.55 : 1
    color: mouse.containsMouse ? kaiki.bg2 : kaiki.bg0
    Behavior on color { ColorAnimation { duration: toggle.kaiki.hoverMs } }

    Keys.onPressed: function(event) {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            // A held key would answer the question its first press asks.
            if (!event.isAutoRepeat) toggle.toggled(!toggle.checked);
            event.accepted = true;
        }
    }

    SettingSwitch {
        kaiki: toggle.kaiki
        on: toggle.checked
    }

    MouseArea {
        id: mouse
        parent: toggle
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: toggle.toggled(!toggle.checked)
    }
}
