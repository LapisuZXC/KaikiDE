import QtQuick

// The drawing of an on/off state: the word, then a track with a knob. The word
// and the knob's place say it without the colour. It has no input of its own;
// the row it sits on does.
Row {
    id: sw

    required property var kaiki
    property bool on: false

    spacing: 8

    Text {
        anchors.verticalCenter: parent.verticalCenter
        text: sw.on ? "On" : "Off"
        color: sw.on ? sw.kaiki.fg0 : sw.kaiki.noteColor
        font.family: sw.kaiki.fontUI
        font.pixelSize: 11
    }

    Rectangle {
        anchors.verticalCenter: parent.verticalCenter
        width: 34
        height: 18
        radius: sw.kaiki.corner(9)
        color: sw.on ? sw.kaiki.accent1 : sw.kaiki.bg1
        Behavior on color { ColorAnimation { duration: sw.kaiki.hoverMs } }
        border.width: 1
        border.color: sw.on ? sw.kaiki.accent1 : sw.kaiki.noteColor

        Rectangle {
            x: sw.on ? parent.width - width - 3 : 3
            Behavior on x { NumberAnimation { duration: sw.kaiki.hoverMs } }
            anchors.verticalCenter: parent.verticalCenter
            width: 12
            height: 12
            radius: Math.max(0, parent.radius - 3)
            color: sw.on ? sw.kaiki.accent1Fg : sw.kaiki.noteColor
        }
    }
}
