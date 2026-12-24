import QtQuick

// The line every single-value setting is drawn on: the title at the left, the
// control at the right edge, so the controls of a section stand in one column
// and the title's side takes all that comes and goes (the override dot, a
// note, the default). SettingStepper, SettingToggle and SettingDropdown are
// this row with their own control in `control`.
Rectangle {
    id: line

    required property var kaiki
    property string title: ""
    // What follows the title in small text: the default, or why the setting
    // does nothing now.
    property string note: ""
    // The field the row writes, as the tab's `sources` name it, and whether
    // the user changed it: the title then carries the override dot.
    property string sourceKey: ""
    property bool overridden: false
    // SettingsSection collects the items that carry this as its focus stops.
    property bool settingFocusable: true
    // The eye does not cross an empty pane to get from a title to its value.
    readonly property int maxRowWidth: 520
    default property alias control: slot.data
    // What the title and its dot leave for the control.
    readonly property real controlRoom: width - 2 * edge - titleText.implicitWidth - (dot.visible ? 14 : 0) - 16
    readonly property int edge: 10

    implicitWidth: parent ? Math.min(maxRowWidth, parent.width) : maxRowWidth
    implicitHeight: Math.max(32, titleText.implicitHeight + 12)
    radius: kaiki.corner(8)
    color: kaiki.bg0
    border.width: 1
    border.color: kaiki.borderIn

    Row {
        id: labels
        anchors.verticalCenter: parent.verticalCenter
        x: line.edge
        spacing: 8

        Text {
            id: titleText
            textFormat: Text.PlainText
            text: line.title
            color: line.kaiki.fg0
            font.family: line.kaiki.fontUI
            font.pixelSize: 12
        }
        SettingSourceDot {
            id: dot
            anchors.verticalCenter: titleText.verticalCenter
            kaiki: line.kaiki
            visible: line.overridden
        }
        Text {
            anchors.baseline: titleText.baseline
            visible: line.note !== "" && width > 24
            width: Math.min(implicitWidth, line.controlRoom - slot.width)
            elide: Text.ElideMiddle
            textFormat: Text.PlainText
            text: line.note
            color: line.kaiki.noteColor
            font.family: line.kaiki.fontUI
            font.pixelSize: 11
        }
    }

    Item {
        id: slot
        anchors.right: parent.right
        anchors.rightMargin: line.edge
        anchors.verticalCenter: parent.verticalCenter
        width: childrenRect.width
        height: childrenRect.height
    }

    SettingFocusRing {
        kaiki: line.kaiki
        visible: line.activeFocus
        z: 1
    }
}
