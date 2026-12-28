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
            // The texts fill the line, or the buttons would not reach its end.
            Layout.fillWidth: true
            elide: Text.ElideRight
        }
        Text {
            text: { header.center.revision; return header.center.history.length + " in history · " + header.center.unread + " unread"; }
            color: header.kaiki.noteColor
            font.family: header.kaiki.fontUI
            font.pixelSize: 11
            Layout.fillWidth: true
            elide: Text.ElideRight
        }
    }

    SettingButton {
        kaiki: header.kaiki
        implicitHeight: 26
        label: header.center.dnd ? "󰂛 DND" : "󰂚 DND"
        on: header.center.dnd
        onClicked: header.center.setDnd(!header.center.dnd)
    }

    // The settings hub's Notifications section: layout, popup times, history.
    SettingButton {
        kaiki: header.kaiki
        implicitHeight: 26
        padding: 7
        textSize: 13
        label: "󰒓"
        onClicked: header.center.openSettings()
    }

    SettingButton {
        kaiki: header.kaiki
        implicitHeight: 26
        label: "Clear all"
        // history changes in place: read it through the revision.
        dim: { header.center.revision; return header.center.history.length === 0; }
        danger: !dim
        onClicked: if (!dim) header.clearRequested()
    }

    SettingButton {
        kaiki: header.kaiki
        implicitHeight: 26
        padding: 8
        label: "✕"
        danger: true
        onClicked: header.center.setHub(false)
    }
}
