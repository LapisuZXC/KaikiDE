import QtQuick

// The title of a setting in the settings hub, with an optional note beside
// it: what the setting covers, or why it does not apply.
Row {
    id: heading

    required property var kaiki
    property string title: ""
    property string note: ""
    // The note is a warning, not a description.
    property bool warn: false
    // The user changed this setting: the title carries the override dot.
    property bool overridden: false

    spacing: 8

    Text {
        id: titleText
        textFormat: Text.PlainText
        text: heading.title
        color: heading.kaiki.fg0
        font.family: heading.kaiki.fontUI
        font.pixelSize: 12
        font.bold: true
    }

    SettingSourceDot {
        kaiki: heading.kaiki
        visible: heading.overridden
        anchors.verticalCenter: titleText.verticalCenter
    }

    Text {
        visible: heading.note !== ""
        anchors.baseline: titleText.baseline
        textFormat: Text.PlainText
        text: heading.note
        color: heading.warn ? heading.kaiki.warn : heading.kaiki.noteColor
        font.family: heading.kaiki.fontUI
        font.pixelSize: 10
    }
}
