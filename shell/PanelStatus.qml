import QtQuick

// The line at the foot of a panel: what just happened, or else its keys.
Text {
    id: line

    required property var kaiki
    property string hint: ""
    property string message: ""
    property bool isError: false

    function say(text, error) {
        message = text;
        isError = error === true;
    }

    textFormat: Text.PlainText
    text: message !== "" ? message : hint
    color: message !== "" && isError ? kaiki.err : kaiki.noteColor
    font.family: kaiki.fontUI
    font.pixelSize: 11
    // An error names a file or a theme after a fixed start: one line hid them.
    wrapMode: Text.Wrap
    maximumLineCount: 3
    elide: Text.ElideRight
}
