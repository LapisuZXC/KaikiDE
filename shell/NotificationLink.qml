import QtQuick

// A small text link of the notification hub: "more", "copy", "terminal",
// "reset", "check now".
Text {
    id: link

    required property var kaiki
    signal clicked()

    color: kaiki.accent1
    font.family: kaiki.fontUI
    font.pixelSize: 10

    MouseArea {
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: link.clicked()
    }
}
