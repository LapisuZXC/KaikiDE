import QtQuick

// One setting on one line of the settings hub: its name, its control, and a
// note about its value. The section finds the row the keyboard focus is in
// by `settingRow` and asks it to reset with `R`.
Row {
    id: row

    required property var kaiki
    property string label: ""
    property string note: ""
    // The note is a warning, not a description.
    property bool warn: false
    property int labelWidth: 130
    readonly property bool settingRow: true
    default property alias control: slot.data

    // `R` on the row: return this one setting to its default.
    signal resetRequested()

    spacing: 10

    Text {
        width: row.labelWidth
        height: slot.height
        verticalAlignment: Text.AlignVCenter
        text: row.label
        color: row.kaiki.fg0
        font.family: row.kaiki.fontUI
        font.pixelSize: 12
        font.bold: true
        elide: Text.ElideRight
    }

    Row {
        id: slot
        spacing: 8
    }

    Text {
        visible: row.note !== ""
        height: slot.height
        verticalAlignment: Text.AlignVCenter
        text: row.note
        color: row.warn ? row.kaiki.warn : row.kaiki.muted
        font.family: row.kaiki.fontUI
        font.pixelSize: 10
    }
}
