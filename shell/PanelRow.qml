import QtQuick

// A row of a panel's list. The current row carries the focus ring, also while
// a search field above the list has the keyboard.
Rectangle {
    id: row

    required property var kaiki
    property bool current: false
    // The one in force: filled with the accent, as a chosen button is.
    property bool on: false
    readonly property bool hovered: mouse.containsMouse

    signal clicked()
    signal entered()

    radius: kaiki.corner(8)
    color: on ? kaiki.accent1 : current || hovered ? kaiki.bg2 : kaiki.bg0
    // The ring moves at once with the keyboard; only the mouse eases.
    Behavior on color { enabled: !row.current; ColorAnimation { duration: row.kaiki.hoverMs } }
    border.width: 1
    border.color: kaiki.borderIn

    SettingFocusRing {
        kaiki: row.kaiki
        visible: row.current
        onAccent: row.on
    }

    // Under what the row holds, so its buttons get their own clicks.
    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onEntered: row.entered()
        onClicked: row.clicked()
    }
}
