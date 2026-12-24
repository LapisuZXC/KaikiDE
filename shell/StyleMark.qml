import QtQuick

// The Japanese word beside a title in the Kaiki style; the plain style has none.
// It only repeats what the title beside it says, so a reader who does not
// know it, and a screen reader, miss nothing.
Text {
    id: mark

    required property var kaiki
    property string word: ""
    // False where the layout has no room for the word.
    property bool room: true

    visible: kaiki.style === "kaiki" && word !== "" && room
    Accessible.ignored: true
    textFormat: Text.PlainText
    text: word
    color: kaiki.accent2
    font.family: kaiki.fontCJK
    // Kana set solid look thin beside the monospace Latin; a pixel of air
    // lets them and dense kanji read as one word.
    font.letterSpacing: 1
}
