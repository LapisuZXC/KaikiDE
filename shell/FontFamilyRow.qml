import QtQuick
import QtQuick.Layouts

// A row of the Fonts tab's list of installed families, written in its own font.
Rectangle {
    id: row

    required property var kaiki
    required property var modelData
    required property int index
    // The family the selected role uses now.
    property bool current: false

    signal clicked()

    width: ListView.view.width
    height: 28
    radius: kaiki.corner(5)
    color: current ? kaiki.accent1 : (mouse.containsMouse ? kaiki.bg2 : "transparent")

    SettingFocusRing {
        kaiki: row.kaiki
        visible: row.ListView.isCurrentItem && row.ListView.view.activeFocus
        onAccent: row.current
    }

    RowLayout {
        anchors.fill: parent
        anchors.leftMargin: 8
        anchors.rightMargin: 8
        spacing: 6

        Text {
            Layout.fillWidth: true
            textFormat: Text.PlainText
            text: row.modelData.family
            color: row.current ? row.kaiki.accent1Fg : row.kaiki.fg0
            font.family: row.modelData.family
            font.pixelSize: 11
            font.bold: row.current
            elide: Text.ElideRight
        }

        Text {
            visible: !!row.modelData.mono
            text: "MONO"
            color: row.current ? row.kaiki.accent1Fg : row.kaiki.noteColor
            font.family: row.kaiki.fontUI
            font.pixelSize: 9
            font.bold: true
        }

        Text {
            visible: !!row.modelData.managed
            text: "USER"
            color: row.current ? row.kaiki.accent1Fg : row.kaiki.accent2
            font.family: row.kaiki.fontUI
            font.pixelSize: 9
            font.bold: true
        }
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: {
            row.ListView.view.currentIndex = row.index;
            row.ListView.view.forceActiveFocus();
            row.clicked();
        }
    }
}
