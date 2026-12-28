import QtQuick

// A row of a panel's list. The current row carries the focus ring, also while
// a search field above the list has the keyboard.
Rectangle {
    id: row

    required property var kaiki
    // The owner of a list says which row is current; a row that is a focus
    // stop of its own (FocusWalk) is so while it has the keyboard.
    property bool current: activeFocus
    property bool settingFocusable: false
    property bool hasMenu: false
    // The one in force: filled with the accent, as a chosen button is.
    property bool on: false
    readonly property bool hovered: mouse.containsMouse

    signal clicked()
    signal entered()
    signal menuRequested()

    radius: kaiki.corner(8)
    color: on ? kaiki.accent1 : current || hovered ? kaiki.bg2 : kaiki.bg0
    // The ring moves at once with the keyboard; only the mouse eases.
    Behavior on color { enabled: !row.current; ColorAnimation { duration: row.kaiki.hoverMs } }
    border.width: 1
    border.color: kaiki.borderIn

    Keys.onPressed: function(event) {
        // The current row of a ListView has the focus too, but the list its keys.
        if (!row.settingFocusable || !row.activeFocus || (event.key !== Qt.Key_Return && event.key !== Qt.Key_Enter && event.key !== Qt.Key_Space)) return;
        if (!event.isAutoRepeat) row.clicked();
        event.accepted = true;
    }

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
        acceptedButtons: row.hasMenu ? Qt.LeftButton | Qt.RightButton : Qt.LeftButton
        onClicked: function(event) {
            if (event.button === Qt.RightButton) row.menuRequested();
            else row.clicked();
        }
    }
}
