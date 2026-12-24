import QtQuick
import QtQuick.Layouts

// A row of the Sounds section's list: one desktop event, its switch, where
// its sound comes from, and a button that previews it.
Rectangle {
    id: row

    required property var kaiki
    required property int index
    // The row's number again: what SettingList hands to `activated`.
    required property int modelData
    // The event as v1/sound.status describes it. The list's model is only a
    // count, so a new status updates the rows in place and the list keeps
    // its scroll position.
    property var event: ({})
    // The master switch is off: the event's own switch shows, dimmed.
    property bool muted: false
    readonly property bool on: !!event.enabled
    // Where the sound comes from, or why there is none. An override in a
    // settings file is named with its file: the hub shows it, the command
    // line changes it.
    readonly property string origin: {
        var e = event;
        if (e.disabled_by_theme) return "disabled by the theme";
        if (e.local_file) return "machine-local · " + e.local_file + (e.source === "local" ? "" : " (missing)");
        if (e.config_file) return "your file · " + e.config_file + (e.source === "config" ? "" : " (missing)");
        return e.file ? "" : "no sound in this theme";
    }
    readonly property bool originWarns: !event.file

    signal toggled()
    signal previewed()

    width: ListView.view.width
    height: 28
    radius: kaiki.corner(5)
    color: mouse.containsMouse ? kaiki.bg2 : "transparent"

    SettingFocusRing {
        kaiki: row.kaiki
        visible: row.ListView.isCurrentItem && row.ListView.view.activeFocus
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: {
            row.ListView.view.currentIndex = row.index;
            row.ListView.view.forceActiveFocus();
            row.toggled();
        }
    }

    RowLayout {
        anchors.fill: parent
        anchors.leftMargin: 8
        anchors.rightMargin: 6
        spacing: 8

        Rectangle {
            Layout.preferredWidth: 34
            Layout.preferredHeight: 18
            radius: row.kaiki.corner(5)
            opacity: row.muted ? 0.45 : 1
            color: row.on ? row.kaiki.accent1 : row.kaiki.bg1
            border.width: 1
            border.color: row.kaiki.borderIn

            Text {
                anchors.centerIn: parent
                text: row.on ? "ON" : "OFF"
                color: row.on ? row.kaiki.accent1Fg : row.kaiki.noteColor
                font.family: row.kaiki.fontUI
                font.pixelSize: 9
                font.bold: true
            }
        }

        Text {
            textFormat: Text.PlainText
            text: row.event.label
            color: row.on && !row.muted ? row.kaiki.fg0 : row.kaiki.fg1
            font.family: row.kaiki.fontUI
            font.pixelSize: 11
            font.bold: row.on
        }

        Text {
            visible: !!row.event.breaks_dnd
            text: "sounds in Do Not Disturb"
            color: row.kaiki.accent2
            font.family: row.kaiki.fontUI
            font.pixelSize: 9
        }

        Text {
            visible: row.on !== !!row.event.default
            text: "default " + (row.event.default ? "on" : "off")
            color: row.kaiki.noteColor
            font.family: row.kaiki.fontUI
            font.pixelSize: 9
        }

        Text {
            Layout.fillWidth: true
            horizontalAlignment: Text.AlignRight
            textFormat: Text.PlainText
            text: row.origin
            color: row.originWarns ? row.kaiki.warn : row.kaiki.noteColor
            font.family: row.kaiki.fontUI
            font.pixelSize: 9
            elide: Text.ElideMiddle
        }

        Rectangle {
            Layout.preferredWidth: 22
            Layout.preferredHeight: 20
            radius: row.kaiki.corner(5)
            opacity: row.event.file ? 1 : 0.35
            color: play.containsMouse && row.event.file ? row.kaiki.accent1 : row.kaiki.bg1
            border.width: 1
            border.color: row.kaiki.borderIn

            Text {
                anchors.centerIn: parent
                text: "▶"
                color: play.containsMouse && row.event.file ? row.kaiki.accent1Fg : row.kaiki.fg1
                font.family: row.kaiki.fontUI
                font.pixelSize: 9
            }

            MouseArea {
                id: play
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: {
                    row.ListView.view.currentIndex = row.index;
                    row.ListView.view.forceActiveFocus();
                    row.previewed();
                }
            }
        }
    }
}
