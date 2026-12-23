import QtQuick
import QtQuick.Layouts

// A row of the Files section: one file the user may edit, with its state.
// The first row of a group carries the group's title above it.
Item {
    id: row

    required property var kaiki
    required property var modelData

    signal clicked()

    readonly property color stateColor: {
        switch (modelData.state) {
        case "broken": return kaiki.err;
        case "generated": return kaiki.warn;
        case "yours":
        case "overridden": return kaiki.ok;
        default: return kaiki.muted;
        }
    }

    width: ListView.view.width
    height: groupTitle.height + body.height

    Text {
        id: groupTitle
        visible: row.modelData.groupTitle !== ""
        height: visible ? implicitHeight + 10 : 0
        verticalAlignment: Text.AlignBottom
        bottomPadding: 4
        leftPadding: 4
        text: row.modelData.groupTitle
        color: row.kaiki.accent1
        font.family: row.kaiki.fontUI
        font.pixelSize: 10
        font.bold: true
    }

    Rectangle {
        id: body
        anchors.top: groupTitle.bottom
        width: parent.width
        height: 28
        radius: 6
        color: rowMouse.containsMouse ? row.kaiki.bg2 : row.kaiki.bg1
        Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
        border.width: 1
        border.color: row.modelData.state === "broken" ? row.kaiki.err : row.kaiki.borderIn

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
            anchors.leftMargin: 10
            anchors.rightMargin: 10
            spacing: 10

            Text {
                text: row.modelData.id
                color: row.modelData.state === "missing" || row.modelData.state === "built-in" ? row.kaiki.fg1 : row.kaiki.fg0
                font.family: row.kaiki.fontMono
                font.pixelSize: 11
                font.bold: true
            }
            Text {
                Layout.fillWidth: true
                text: row.modelData.purpose
                color: row.kaiki.muted
                font.family: row.kaiki.fontUI
                font.pixelSize: 10
                elide: Text.ElideRight
            }
            Text {
                text: row.modelData.state
                color: row.stateColor
                font.family: row.kaiki.fontUI
                font.pixelSize: 10
                font.bold: row.modelData.state === "broken"
            }
        }
    }
}
