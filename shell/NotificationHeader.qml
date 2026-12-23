import QtQuick
import QtQuick.Layouts

// The header both hub layouts share: title, counts, Do Not Disturb, Clear all
// and the close button. One copy, so the two layouts cannot drift apart. How
// the notifications leave on Clear all is the layout's own business, so that
// button only asks.
RowLayout {
    id: header

    required property var center
    required property var kaiki
    required property string title
    property string titleFont: kaiki.fontUI
    property int titleSize: 15

    signal clearRequested()

    ColumnLayout {
        spacing: 1
        Layout.fillWidth: true
        Text {
            text: header.title
            color: header.kaiki.fg0
            font.family: header.titleFont
            font.pixelSize: header.titleSize
            font.bold: true
        }
        Text {
            text: { header.center.revision; return header.center.history.length + " in history · " + header.center.unread + " unread"; }
            color: header.kaiki.muted
            font.family: header.kaiki.fontUI
            font.pixelSize: 10
        }
    }

    Rectangle {
        implicitWidth: dndRow.implicitWidth + 16
        implicitHeight: 26
        radius: 13
        color: header.center.dnd ? header.kaiki.accent1 : header.kaiki.bg2
        border.width: 1
        border.color: header.kaiki.borderIn
        Row {
            id: dndRow
            anchors.centerIn: parent
            spacing: 6
            Text {
                text: header.center.dnd ? "󰂛" : "󰂚"
                color: header.center.dnd ? header.kaiki.accent1Fg : header.kaiki.fg1
                font.family: header.kaiki.fontUI
                font.pixelSize: 12
            }
            Text {
                text: "DND"
                color: header.center.dnd ? header.kaiki.accent1Fg : header.kaiki.fg1
                font.family: header.kaiki.fontUI
                font.pixelSize: 11
                font.bold: true
            }
        }
        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            onClicked: header.center.setDnd(!header.center.dnd)
        }
    }

    // The settings hub's Notifications section: layout, popup times, history.
    Rectangle {
        width: 26; height: 26
        radius: Math.max(4, Math.min(header.kaiki.uiRadius, 8))
        color: settingsHover.containsMouse ? header.kaiki.accent1 : header.kaiki.bg2
        border.width: 1
        border.color: header.kaiki.borderIn
        Text {
            anchors.centerIn: parent
            text: "󰒓"
            color: settingsHover.containsMouse ? header.kaiki.accent1Fg : header.kaiki.fg1
            font.family: header.kaiki.fontUI
            font.pixelSize: 13
        }
        MouseArea {
            id: settingsHover
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: header.center.openSettings()
        }
    }

    Rectangle {
        implicitWidth: clearTxt.implicitWidth + 18
        implicitHeight: 26
        radius: Math.max(4, Math.min(header.kaiki.uiRadius, 8))
        // history changes in place: read it through the revision.
        readonly property bool any: { header.center.revision; return header.center.history.length > 0; }
        opacity: any ? 1 : 0.4
        color: clearHover.containsMouse && any ? header.kaiki.err : header.kaiki.bg2
        border.width: 1
        border.color: header.kaiki.borderIn
        Text {
            id: clearTxt
            anchors.centerIn: parent
            text: "Clear all"
            color: clearHover.containsMouse && parent.any ? header.kaiki.accent1Fg : header.kaiki.fg1
            font.family: header.kaiki.fontUI
            font.pixelSize: 11
            font.bold: true
        }
        MouseArea {
            id: clearHover
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: header.clearRequested()
        }
    }

    Rectangle {
        width: 26; height: 26
        radius: Math.max(4, Math.min(header.kaiki.uiRadius, 8))
        color: closeHover.containsMouse ? header.kaiki.err : header.kaiki.bg2
        border.width: 1
        border.color: header.kaiki.borderIn
        Text {
            anchors.centerIn: parent
            text: "✕"
            color: closeHover.containsMouse ? header.kaiki.accent1Fg : header.kaiki.fg1
            font.pixelSize: 12
            font.bold: true
        }
        MouseArea {
            id: closeHover
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: header.center.setHub(false)
        }
    }
}
