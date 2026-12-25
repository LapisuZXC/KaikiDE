import QtQuick

// A line of a pack's plan: a path with what happens to it, or only words. The
// first line of a group carries the group's title.
Item {
    id: row

    required property var kaiki
    required property var modelData

    signal clicked()

    width: ListView.view.width
    height: title.height + body.height

    Text {
        id: title
        visible: row.modelData.groupTitle !== ""
        height: visible ? implicitHeight + 10 : 0
        verticalAlignment: Text.AlignBottom
        bottomPadding: 3
        leftPadding: 6
        textFormat: Text.PlainText
        text: row.modelData.groupTitle
        color: row.modelData.warn ? row.kaiki.warn : row.kaiki.accent1
        font.family: row.kaiki.fontUI
        font.pixelSize: 11
        font.bold: true
    }

    Rectangle {
        id: body
        anchors.top: title.bottom
        width: parent.width
        height: words.implicitHeight + 8
        radius: row.kaiki.corner(6)
        color: "transparent"

        SettingFocusRing {
            kaiki: row.kaiki
            visible: row.ListView.isCurrentItem && row.ListView.view.activeFocus
        }

        MouseArea {
            anchors.fill: parent
            onClicked: row.clicked()
        }

        Column {
            id: words
            anchors.verticalCenter: parent.verticalCenter
            x: 8
            width: parent.width - 16
            spacing: 1

            Text {
                visible: text !== ""
                width: parent.width
                textFormat: Text.PlainText
                text: row.modelData.path
                color: row.kaiki.fg0
                font.family: row.kaiki.fontUI
                font.pixelSize: 11
                elide: Text.ElideMiddle
            }
            Text {
                visible: text !== ""
                width: parent.width
                textFormat: Text.PlainText
                text: row.modelData.note
                color: row.modelData.path === "" ? row.kaiki.fg1 : row.kaiki.noteColor
                font.family: row.kaiki.fontUI
                font.pixelSize: 11
                wrapMode: Text.Wrap
            }
        }
    }
}
