import QtQuick
import QtQuick.Layouts

// The hub's System tab: failed systemd units (system and user) and .pacnew
// files an update left in /etc. kaikid looks every minute (/etc again once
// pacman has run); a click opens the unit's journal or the diff in a terminal.
Flickable {
    id: sys

    required property var center
    required property var kaiki

    readonly property var failed: sys.center.system.failed
    readonly property var pacnew: sys.center.system.pacnew
    readonly property var unanswered: sys.center.system.unanswered || []

    contentHeight: col.implicitHeight + 12
    clip: true
    boundsBehavior: Flickable.StopAtBounds

    // One clickable row: a title, a detail line and what a click does.
    component ProblemRow: Rectangle {
        id: prow
        property string title: ""
        property string detail: ""
        property string hint: ""
        signal clicked()
        width: col.width
        implicitHeight: prowCol.implicitHeight + 14
        radius: Math.max(3, sys.kaiki.uiRadius * 0.5)
        color: area.containsMouse ? sys.kaiki.bg2 : sys.kaiki.bg1
        border.width: 1
        border.color: sys.kaiki.borderIn
        RowLayout {
            anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter; margins: 8 }
            spacing: 8
            ColumnLayout {
                id: prowCol
                Layout.fillWidth: true
                spacing: 2
                Text {
                    textFormat: Text.PlainText
                    text: prow.title
                    color: sys.kaiki.fg0
                    font.family: sys.kaiki.fontUI
                    font.pixelSize: 12
                    elide: Text.ElideMiddle
                    Layout.fillWidth: true
                }
                Text {
                    visible: prow.detail !== ""
                    textFormat: Text.PlainText
                    text: prow.detail
                    color: sys.kaiki.muted
                    font.family: sys.kaiki.fontUI
                    font.pixelSize: 10
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }
            }
            Text {
                textFormat: Text.PlainText
                text: prow.hint
                color: sys.kaiki.accent1
                font.family: sys.kaiki.fontUI
                font.pixelSize: 10
            }
        }
        MouseArea {
            id: area
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: Qt.PointingHandCursor
            onClicked: prow.clicked()
        }
    }

    component Heading: Text {
        color: sys.kaiki.fg1
        font.family: sys.kaiki.fontUI
        font.pixelSize: 11
        font.bold: true
        topPadding: 4
    }

    Column {
        id: col
        width: sys.width - 6
        spacing: 8

        RowLayout {
            width: col.width
            spacing: 12
            Text {
                text: "Checked every minute; .pacnew after pacman runs."
                color: sys.kaiki.muted
                font.family: sys.kaiki.fontUI
                font.pixelSize: 10
                elide: Text.ElideRight
                Layout.fillWidth: true
            }
            NotificationLink {
                kaiki: sys.kaiki
                text: "check now"
                onClicked: sys.center.refreshSystem()
            }
        }

        // A scope systemd did not answer for: its units may be missing.
        Text {
            visible: sys.unanswered.length > 0
            width: col.width
            wrapMode: Text.WordWrap
            textFormat: Text.PlainText
            text: "Could not ask systemd (" + sys.unanswered.join(", ") + "): failed units there may be missing."
            color: sys.kaiki.warn
            font.family: sys.kaiki.fontUI
            font.pixelSize: 10
        }

        Heading {
            visible: sys.failed.length > 0
            text: "Failed units · " + sys.failed.length
        }
        Repeater {
            model: sys.failed
            ProblemRow {
                required property var modelData
                title: modelData.name
                detail: modelData.description + (modelData.scope === "user" ? " · user unit" : "")
                hint: "journal"
                onClicked: sys.center.openTerminal({ unit: modelData.name, scope: modelData.scope })
            }
        }

        Heading {
            visible: sys.pacnew.length > 0
            text: ".pacnew files · " + sys.pacnew.length
        }
        Text {
            visible: sys.pacnew.length > 0
            width: col.width
            text: "An update left a new version beside a config you changed. Merge it with sudo pacdiff."
            color: sys.kaiki.muted
            font.family: sys.kaiki.fontUI
            font.pixelSize: 10
            wrapMode: Text.Wrap
        }
        Repeater {
            model: sys.pacnew
            ProblemRow {
                required property var modelData
                title: modelData.path
                detail: Qt.formatDateTime(new Date(modelData.time), "d MMM yyyy, hh:mm")
                hint: "diff"
                onClicked: sys.center.openTerminal({ pacnew: modelData.path })
            }
        }

        Column {
            visible: sys.failed.length === 0 && sys.pacnew.length === 0 && sys.unanswered.length === 0
            width: col.width
            topPadding: 60
            spacing: 6
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "系"
                color: sys.kaiki.muted
                font.family: sys.kaiki.fontCJK
                font.pixelSize: 36
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "All quiet: no failed units, no .pacnew files."
                color: sys.kaiki.muted
                font.family: sys.kaiki.fontUI
                font.pixelSize: 11
            }
        }
    }
}
