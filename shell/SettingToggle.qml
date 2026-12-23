import QtQuick

// An on/off setting of the settings hub: "Blur: ON".
SettingButton {
    id: toggle

    property string title: ""
    property bool checked: false
    // Why the switch does nothing right now, e.g. "off in minimal".
    property string note: ""

    signal toggled(bool checked)

    label: title + ": " + (checked ? "ON" : "OFF") + (note !== "" ? " (" + note + ")" : "")
    on: checked
    dim: note !== ""
    padding: 12
    implicitHeight: 32
    onClicked: toggled(!checked)
}
