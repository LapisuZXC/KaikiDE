import QtQuick

// A small pill the hubs use for tabs and switches: accent when on, dimmed
// when it does not apply (a muted app's popups).
Rectangle {
    id: chip

    required property var kaiki
    property string label: ""
    property bool on: false
    property bool dim: false
    property int textSize: 10

    signal clicked()

    implicitWidth: chipText.implicitWidth + 16
    implicitHeight: 22
    radius: height / 2
    color: on ? kaiki.accent1 : kaiki.bg2
    border.width: 1
    border.color: kaiki.borderIn
    opacity: dim ? 0.45 : 1

    Text {
        id: chipText
        anchors.centerIn: parent
        textFormat: Text.PlainText
        text: chip.label
        color: chip.on ? chip.kaiki.accent1Fg : chip.kaiki.fg1
        font.family: chip.kaiki.fontUI
        font.pixelSize: chip.textSize
    }

    MouseArea {
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: chip.clicked()
    }
}
