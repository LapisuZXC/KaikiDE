import QtQuick
import QtQuick.Layouts

// A program in the Fonts section's Other apps page: its name, a line about it,
// and what a click on the button at its right edge does.
Rectangle {
    id: row

    required property var kaiki
    required property var modelData
    property string note: ""
    property bool warn: false
    property string action: "+"
    // The button takes something away, so it turns to the colour of an error.
    property bool removes: false

    signal clicked()
    signal actionClicked()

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
        cursorShape: row.removes ? Qt.ArrowCursor : Qt.PointingHandCursor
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
                text: row.modelData.program
                color: row.kaiki.fg0
                font.family: row.kaiki.fontUI
                font.pixelSize: 11
                font.bold: true
                elide: Text.ElideRight
            }
            Text {
                Layout.fillWidth: true
                visible: text !== ""
                textFormat: Text.PlainText
                text: row.note
                color: row.warn ? row.kaiki.err : row.kaiki.noteColor
                font.family: row.kaiki.fontUI
                font.pixelSize: 11
                elide: Text.ElideRight
            }
        }

        Rectangle {
            implicitWidth: 22
            implicitHeight: 22
            radius: row.kaiki.corner(5)
            color: actionMouse.containsMouse ? (row.removes ? row.kaiki.err : row.kaiki.accent1) : row.kaiki.bg0
            Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
            border.width: 1
            border.color: row.kaiki.borderIn

            Text {
                anchors.centerIn: parent
                text: row.action
                color: actionMouse.containsMouse ? row.kaiki.accent1Fg : row.kaiki.noteColor
                Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
                font.pixelSize: 11
                font.bold: true
            }

            MouseArea {
                id: actionMouse
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: row.actionClicked()
            }
        }
    }
}
