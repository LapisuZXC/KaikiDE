import QtQuick

// A small text link of the hubs: "burn all", "more", "copy", "reset", "check
// now". It is a focus stop, unless it sits in one, as in a notification.
Text {
    id: link

    required property var kaiki
    // It takes something away: red under the mouse.
    property bool danger: false
    property bool settingFocusable: true

    signal clicked()

    color: danger && mouse.containsMouse ? kaiki.err : kaiki.accent1
    font.family: kaiki.fontUI
    font.pixelSize: 11

    Keys.onPressed: function(event) {
        if (event.key !== Qt.Key_Return && event.key !== Qt.Key_Enter && event.key !== Qt.Key_Space) return;
        if (!event.isAutoRepeat) link.clicked();
        event.accepted = true;
    }

    Rectangle {
        visible: link.activeFocus
        anchors.fill: parent
        anchors.margins: -4
        radius: link.kaiki.corner(5)
        color: "transparent"
        border.width: 2
        border.color: link.kaiki.accent1
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        anchors.margins: -4
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: link.clicked()
    }
}
