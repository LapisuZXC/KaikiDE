import QtQuick

// A setting that moves one step at a time through a range or a list:
// "−  8  +". Each end is a button and a focus stop, so the arrows reach both
// and Enter takes the step; the owner clamps and applies it. At an end of the
// range the button dims but stays a focus stop: a button that left the focus
// order under the keyboard would drop the focus ring.
Row {
    id: stepper

    required property var kaiki
    property string valueText: ""
    property bool canDecrease: true
    property bool canIncrease: true
    property bool dim: false
    property string decreaseLabel: "−"
    property string increaseLabel: "+"
    // Wide enough for the longest value, so the "+" does not move as it changes.
    property int valueWidth: 56

    signal stepped(int delta)

    spacing: 6

    SettingButton {
        kaiki: stepper.kaiki
        label: stepper.decreaseLabel
        width: 30
        textSize: 13
        dim: stepper.dim || !stepper.canDecrease
        onClicked: if (stepper.canDecrease) stepper.stepped(-1)
    }

    Text {
        width: stepper.valueWidth
        height: 30
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
        text: stepper.valueText
        color: stepper.kaiki.fg0
        opacity: stepper.dim ? 0.55 : 1
        font.family: stepper.kaiki.fontUI
        font.pixelSize: 12
        font.bold: true
        elide: Text.ElideRight
    }

    SettingButton {
        kaiki: stepper.kaiki
        label: stepper.increaseLabel
        width: 30
        textSize: 13
        dim: stepper.dim || !stepper.canIncrease
        onClicked: if (stepper.canIncrease) stepper.stepped(1)
    }
}
