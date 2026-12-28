import QtQuick
import QtQuick.Controls

// The text field of a panel. `claimsEscape` is for a field that has something
// to give up first, as an open question or a text half typed: Escape then goes
// to the field (`escaped`) and does not close the window.
TextField {
    id: field

    required property var kaiki
    property bool claimsEscape: false

    signal escaped()

    color: kaiki.fg0
    placeholderTextColor: kaiki.noteColor
    selectionColor: kaiki.accent1
    selectedTextColor: kaiki.accent1Fg
    font.family: kaiki.fontUI
    font.pixelSize: 12
    leftPadding: 10
    rightPadding: 10
    background: Rectangle {
        implicitHeight: 34
        radius: field.kaiki.corner(8)
        color: field.kaiki.bg0
        border.width: 1
        border.color: field.activeFocus ? field.kaiki.accent1 : field.kaiki.borderIn
    }

    // The window closes on an Escape shortcut, which wins over a key handler
    // unless the field claims the key.
    Keys.onShortcutOverride: function(event) { event.accepted = event.key === Qt.Key_Escape && field.claimsEscape; }
    Keys.onEscapePressed: function(event) {
        if (field.claimsEscape) field.escaped();
        else event.accepted = false;
    }
}
