import QtQuick

// A line of text among the settings: "Deck        [ Mining        ]". It is one
// focus stop. Enter or a click starts the typing, Enter again keeps the text
// and Escape drops it.
SettingRow {
    id: field

    property string value: ""
    property string placeholder: ""
    property int maximumLength: 256
    readonly property bool typing: input.activeFocus

    signal edited(string text)

    function finish(keep) {
        var text = input.text;
        field.forceActiveFocus();
        input.text = Qt.binding(function() { return field.value; });
        if (keep && text !== field.value) field.edited(text);
    }

    Keys.onPressed: function(event) {
        if (field.typing || (event.key !== Qt.Key_Return && event.key !== Qt.Key_Enter && event.key !== Qt.Key_Space)) return;
        input.forceActiveFocus();
        input.selectAll();
        event.accepted = true;
    }

    Rectangle {
        width: Math.max(80, Math.min(240, field.controlRoom))
        height: 24
        radius: field.kaiki.corner(6)
        color: field.kaiki.bg1
        border.width: 1
        border.color: field.typing ? field.kaiki.accent1 : field.kaiki.borderIn

        TextInput {
            id: input
            anchors.fill: parent
            anchors.leftMargin: 8
            anchors.rightMargin: 8
            verticalAlignment: TextInput.AlignVCenter
            text: field.value
            maximumLength: field.maximumLength
            color: field.kaiki.fg0
            selectionColor: field.kaiki.accent1
            selectedTextColor: field.kaiki.accent1Fg
            font.family: field.kaiki.fontUI
            font.pixelSize: 11
            clip: true
            Keys.onShortcutOverride: function(event) { event.accepted = event.key === Qt.Key_Escape; }
            Keys.onEscapePressed: field.finish(false)
            Keys.onReturnPressed: field.finish(true)
            Keys.onEnterPressed: field.finish(true)
            // Left with the mouse: what was typed is not lost in silence.
            onActiveFocusChanged: if (!activeFocus && text !== field.value) field.finish(true)

            Text {
                anchors.fill: parent
                verticalAlignment: Text.AlignVCenter
                visible: input.text === "" && !input.activeFocus
                text: field.placeholder
                color: field.kaiki.noteColor
                font: input.font
                elide: Text.ElideRight
            }
        }
    }
}
