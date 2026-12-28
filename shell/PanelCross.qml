import QtQuick

// The ✕ of a row that removes it. With `asking` set it stays lit and says so
// in a word: the next click is the one that counts.
Rectangle {
    id: cross

    required property var kaiki
    property bool asking: false
    // The row is filled with the accent.
    property bool onAccent: false
    property string askText: "Sure?"
    readonly property bool lit: asking || mouse.containsMouse

    signal clicked()

    implicitWidth: Math.max(24, label.implicitWidth + 12)
    implicitHeight: 24
    radius: kaiki.corner(6)
    color: lit ? kaiki.err : "transparent"
    Behavior on color { ColorAnimation { duration: cross.kaiki.hoverMs } }

    Text {
        id: label
        anchors.centerIn: parent
        text: cross.asking ? cross.askText : "✕"
        color: cross.lit ? cross.kaiki.errFg : cross.onAccent ? cross.kaiki.accent1Fg : cross.kaiki.noteColor
        Behavior on color { ColorAnimation { duration: cross.kaiki.hoverMs } }
        font.family: cross.kaiki.fontUI
        font.pixelSize: 11
        font.bold: cross.asking
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: cross.clicked()
    }
}
