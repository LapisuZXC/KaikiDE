import QtQuick
import QtQuick.Layouts

// A row of the Fonts tab's list of font files KaikiDE installed for the user:
// a click applies the file's family, the cross removes the file.
Rectangle {
    id: row

    required property var kaiki
    required property var modelData

    signal clicked()
    signal removeClicked()

    width: ListView.view.width
    height: Math.max(42, names.implicitHeight + 10)
    radius: kaiki.corner(6)
    color: rowMouse.containsMouse ? kaiki.bg2 : kaiki.bg1
    Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
    border.width: 1
    border.color: kaiki.borderIn

    SettingFocusRing {
        kaiki: row.kaiki
        visible: row.ListView.isCurrentItem && row.ListView.view.activeFocus
    }

    MouseArea {
        id: rowMouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: row.clicked()
    }

    RowLayout {
        anchors.fill: parent
        anchors.leftMargin: 8
        anchors.rightMargin: 6
        spacing: 6

        ColumnLayout {
            id: names
            Layout.fillWidth: true
            spacing: 1

            Text {
                Layout.fillWidth: true
                textFormat: Text.PlainText
                text: row.modelData.family ? row.modelData.family : row.modelData.name
                color: row.kaiki.fg0
                font.family: row.kaiki.fontUI
                font.pixelSize: 11
                font.bold: true
                elide: Text.ElideRight
            }
            Text {
                Layout.fillWidth: true
                textFormat: Text.PlainText
                text: row.modelData.name + " · " + row.modelData.size_kb + " KB"
                color: row.kaiki.noteColor
                font.family: row.kaiki.fontUI
                font.pixelSize: 11
                elide: Text.ElideRight
            }
        }

        Rectangle {
            width: 22; height: 22; radius: row.kaiki.corner(5)
            color: delMouse.containsMouse ? row.kaiki.err : row.kaiki.bg0
            Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
            border.width: 1
            border.color: row.kaiki.borderIn

            Text {
                anchors.centerIn: parent
                text: "✕"
                color: delMouse.containsMouse ? row.kaiki.accent1Fg : row.kaiki.noteColor
                Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
                font.pixelSize: 11
                font.bold: true
            }

            MouseArea {
                id: delMouse
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: row.removeClicked()
            }
        }
    }
}
