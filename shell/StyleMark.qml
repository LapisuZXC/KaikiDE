import QtQuick

// The small word in kanji beside a title in the Kaiki style; the plain style has none.
// It only repeats what the title beside it says, so a reader who does not
// know it, and a screen reader, miss nothing.
Text {
    id: mark

    required property var kaiki
    property string kanji: ""

    visible: kaiki.style === "kaiki" && kanji !== ""
    Accessible.ignored: true
    textFormat: Text.PlainText
    text: kanji
    color: kaiki.accent2
    font.family: kaiki.fontCJK
}
