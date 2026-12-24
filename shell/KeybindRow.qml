import QtQuick

// One bind on the keybind board: the action at the left, the modifiers as quiet
// text and only the final key as a cap, at the right edge, so the keys that
// differ stand in one line. A long action wraps and is never cut.
Rectangle {
    id: row

    required property var kaiki
    // An entry of v1/keybinds.list.
    required property var entry
    property bool selected: false
    // The search does not match this bind; it stays in its place.
    property bool dim: false

    readonly property var finals: entry.final_caps || (entry.caps || []).slice(-1)
    readonly property string modifiers: (entry.caps || []).slice(0, -1).join(" ")
    // What makes the bind other than a plain press of a key.
    readonly property string tags: [entry.trigger === "hold" ? "hold" : (entry.trigger === "release" ? "on release" : ""),
        entry.also_bound ? "also bound" : ""].filter(function(s) { return s !== ""; }).join(" · ")

    signal clicked()

    implicitHeight: Math.max(28, texts.implicitHeight + 8, caps.implicitHeight + 6)
    radius: kaiki.corner(8)
    color: selected ? kaiki.bg2 : (mouse.containsMouse && !dim ? kaiki.bg0 : "transparent")
    border.width: selected ? 1 : 0
    border.color: kaiki.accent1
    opacity: dim && !selected ? 0.32 : 1

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        onClicked: row.clicked()
    }

    Column {
        id: texts
        anchors.left: parent.left
        anchors.right: mods.left
        anchors.leftMargin: 8
        anchors.rightMargin: 12
        anchors.verticalCenter: parent.verticalCenter

        Text {
            width: parent.width
            textFormat: Text.PlainText
            text: row.entry.action || ""
            color: row.kaiki.fg0
            font.family: row.kaiki.fontUI
            font.pixelSize: 12
            wrapMode: Text.Wrap
        }
        Text {
            width: parent.width
            visible: row.tags !== ""
            textFormat: Text.PlainText
            text: row.tags
            color: row.kaiki.noteColor
            font.family: row.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: Text.Wrap
        }
    }

    Text {
        id: mods
        anchors.right: caps.left
        anchors.rightMargin: text === "" ? 0 : 7
        anchors.verticalCenter: parent.verticalCenter
        textFormat: Text.PlainText
        text: row.modifiers
        color: row.kaiki.noteColor
        font.family: row.kaiki.fontUI
        font.pixelSize: 11
    }

    Row {
        id: caps
        anchors.right: parent.right
        anchors.rightMargin: 6
        anchors.verticalCenter: parent.verticalCenter
        spacing: 3

        Repeater {
            model: row.finals
            delegate: Rectangle {
                required property string modelData
                width: Math.max(22, capText.implicitWidth + 12)
                height: Math.max(20, capText.implicitHeight + 5)
                radius: row.kaiki.corner(5)
                color: row.selected ? row.kaiki.accent1 : row.kaiki.bg2
                border.width: 1
                border.color: row.selected ? row.kaiki.accent1 : row.kaiki.borderIn

                Text {
                    id: capText
                    anchors.centerIn: parent
                    textFormat: Text.PlainText
                    text: modelData
                    color: row.selected ? row.kaiki.accent1Fg : row.kaiki.fg0
                    font.family: row.kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: true
                }
            }
        }
    }
}
