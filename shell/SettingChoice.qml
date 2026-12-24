import QtQuick

// One setting with a fixed set of values, shown as a row of buttons with the
// current value lit. Values are string ids: an option is `{ id, label }`, or
// the id itself, which is then written as words ("top-left" as "Top left").
// Options that do not fit one line go on to the next.
Flow {
    id: choice

    required property var kaiki
    property var options: []
    property string value: ""
    // A label in front of the buttons, for a setting that shares its line.
    property string caption: ""
    property bool dim: false
    // The field this setting writes, as the tab's `sources` name it; the
    // tab's hint then says where the value comes from.
    property string sourceKey: ""
    // The user changed this setting. Shown beside the caption; a setting
    // with a heading above it marks the heading instead.
    property bool overridden: false
    // 0 sizes a button to its label.
    property int chipWidth: 0
    property int chipHeight: 30
    property int chipRadius: 8
    property int chipPadding: 11
    property int textSize: 11

    signal picked(string id)

    function words(id) {
        var text = id.replace(/[-_]/g, " ");
        return text.charAt(0).toUpperCase() + text.slice(1);
    }

    spacing: 8

    Text {
        visible: choice.caption !== ""
        height: choice.chipHeight
        verticalAlignment: Text.AlignVCenter
        textFormat: Text.PlainText
        text: choice.caption
        color: choice.kaiki.fg1
        font.family: choice.kaiki.fontUI
        font.pixelSize: 12
    }

    Item {
        visible: choice.overridden && choice.caption !== ""
        width: 6
        height: choice.chipHeight
        SettingSourceDot {
            kaiki: choice.kaiki
            anchors.verticalCenter: parent.verticalCenter
        }
    }

    Repeater {
        model: choice.options
        delegate: SettingButton {
            id: chip
            required property var modelData
            readonly property bool labelled: typeof modelData === "object"
            readonly property string optionId: labelled ? modelData.id : String(modelData)

            kaiki: choice.kaiki
            label: labelled ? modelData.label : choice.words(optionId)
            on: choice.value === optionId
            dim: choice.dim
            bold: on
            textSize: choice.textSize
            padding: choice.chipPadding
            radius: choice.kaiki.corner(choice.chipRadius)
            implicitHeight: choice.chipHeight
            width: choice.chipWidth > 0 ? choice.chipWidth : implicitWidth
            onClicked: choice.picked(optionId)
        }
    }
}
