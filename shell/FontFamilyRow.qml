import QtQuick
import QtQuick.Layouts

// A row of the Fonts tab's list of installed families: the name in the UI font
// and a sample in the family's own. The name is never in its own font, since a
// font of ornaments draws ornaments for letters, and fontconfig does not tell
// such a font from a text one.
Rectangle {
    id: row

    required property var kaiki
    required property var modelData
    required property int index
    // The family the selected role uses now.
    property bool current: false
    property string sample: "Quick fox 0123"

    signal clicked()

    width: ListView.view.width
    height: 30
    clip: true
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
            font.family: row.kaiki.fontUI
            font.pixelSize: 12
            font.bold: row.current
            elide: Text.ElideRight
        }

        // Its column is as wide on every row, so the samples line up.
        Text {
            Layout.preferredWidth: 130
            Layout.maximumWidth: 130
            textFormat: Text.PlainText
            text: row.sample
            color: row.current ? row.kaiki.accent1Fg : row.kaiki.fg1
            font.family: row.modelData.family
            font.pixelSize: 13
            maximumLineCount: 1
            elide: Text.ElideRight
        }

        Text {
            visible: !!row.modelData.managed
            text: "Yours"
            color: row.current ? row.kaiki.accent1Fg : row.kaiki.accent2
            font.family: row.kaiki.fontUI
            font.pixelSize: 11
        }

        Text {
            Layout.preferredWidth: 30
            opacity: row.modelData.mono ? 1 : 0
            text: "Mono"
            color: row.current ? row.kaiki.accent1Fg : row.kaiki.noteColor
            font.family: row.kaiki.fontUI
            font.pixelSize: 11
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
