import QtQuick

// A number setting of the settings hub: "Volume  [-]  60 %  [+]". It is one
// focus stop: Left and Right (or h and l) step the value, with Shift in steps
// of `bigStep`, and R asks for the default. Holding a key steps many times, so
// `moved` waits until the stepping pauses: one write per change, not per step.
Rectangle {
    id: stepper

    required property var kaiki
    property string title: ""
    property int value: 0
    property int from: 0
    property int to: 100
    property int step: 1
    property int bigStep: 5
    // What follows the number: " min", " %".
    property string suffix: ""
    // Text shown in place of a value, e.g. ({ 0: "off" }).
    property var valueNames: ({})
    // A function that writes a value its own way (milliseconds as "4 s"),
    // in place of the number and `suffix`.
    property var format: null
    // Shown as "default N" beside the value when the value differs from it;
    // below `from` there is no default to show.
    property int defaultValue: from - 1
    // The field the number writes, as the tab's `sources` name it, and
    // whether the user changed it: the title then carries the override dot.
    property string sourceKey: ""
    property bool overridden: false
    // SettingsSection collects the items that carry this as its focus stops.
    property bool settingFocusable: true
    // The value on screen: the steps not yet sent or not yet answered, else
    // `value`. An answer that never comes (an error) gives way to `value`.
    readonly property int shown: pending.running || settle.running ? pendingValue : value
    property int pendingValue: 0

    signal moved(int value)
    // R: the owner decides what a reset is (a default, a dropped override).
    signal resetRequested()

    function nudge(delta) {
        var next = Math.max(from, Math.min(to, shown + delta));
        if (next === shown) return;
        pendingValue = next;
        pending.restart();
    }

    function display(v) {
        var name = valueNames[v];
        if (name !== undefined) return name;
        return format ? format(v) : v + suffix;
    }

    implicitWidth: row.implicitWidth + 20
    implicitHeight: 32
    radius: 8
    color: kaiki.bg0
    border.width: 1
    border.color: kaiki.borderIn

    onValueChanged: settle.stop()
    // The hub is unloaded when it closes: a step still waiting goes out now.
    Component.onDestruction: if (pending.running && pendingValue !== value) stepper.moved(pendingValue)

    Timer {
        id: pending
        interval: 350
        onTriggered: {
            if (stepper.pendingValue === stepper.value) return;
            settle.restart();
            stepper.moved(stepper.pendingValue);
        }
    }
    Timer {
        id: settle
        interval: 1500
    }

    Keys.onPressed: function(event) {
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
        var by = (event.modifiers & Qt.ShiftModifier) ? bigStep : step;
        if (event.key === Qt.Key_Left || event.key === Qt.Key_H) {
            nudge(-by);
        } else if (event.key === Qt.Key_Right || event.key === Qt.Key_L) {
            nudge(by);
        } else if (event.key === Qt.Key_R) {
            pending.stop();
            settle.stop();
            stepper.resetRequested();
        } else {
            return;
        }
        event.accepted = true;
    }

    Row {
        id: row
        anchors.verticalCenter: parent.verticalCenter
        x: 10
        spacing: 8

        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: stepper.title
            color: stepper.kaiki.fg0
            font.family: stepper.kaiki.fontUI
            font.pixelSize: 11
            font.bold: true
        }

        SettingSourceDot {
            anchors.verticalCenter: parent.verticalCenter
            kaiki: stepper.kaiki
            visible: stepper.overridden
        }

        Repeater {
            model: [-1, 0, 1]
            delegate: Rectangle {
                id: part
                required property int modelData
                readonly property bool isValue: modelData === 0
                readonly property bool atEnd: modelData < 0 ? stepper.shown <= stepper.from : stepper.shown >= stepper.to

                anchors.verticalCenter: parent.verticalCenter
                width: isValue ? Math.max(58, partText.implicitWidth + 12) : 22
                height: 22
                radius: 6
                color: isValue ? "transparent" : (partMouse.containsMouse && !atEnd ? stepper.kaiki.bg2 : stepper.kaiki.bg1)
                border.width: isValue ? 0 : 1
                border.color: stepper.kaiki.borderIn
                opacity: !isValue && atEnd ? 0.4 : 1

                Text {
                    id: partText
                    anchors.centerIn: parent
                    text: part.isValue ? stepper.display(stepper.shown) : (part.modelData < 0 ? "−" : "+")
                    color: part.isValue ? stepper.kaiki.accent1 : stepper.kaiki.fg1
                    font.family: stepper.kaiki.fontUI
                    font.pixelSize: part.isValue ? 12 : 13
                    font.bold: true
                }

                MouseArea {
                    id: partMouse
                    anchors.fill: parent
                    enabled: !part.isValue
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: {
                        stepper.forceActiveFocus();
                        stepper.nudge(part.modelData * stepper.step);
                    }
                }
            }
        }

        Text {
            anchors.verticalCenter: parent.verticalCenter
            visible: stepper.defaultValue >= stepper.from && stepper.shown !== stepper.defaultValue
            text: "default " + stepper.display(stepper.defaultValue)
            color: stepper.kaiki.muted
            font.family: stepper.kaiki.fontUI
            font.pixelSize: 10
        }
    }

    SettingFocusRing {
        kaiki: stepper.kaiki
        visible: stepper.activeFocus
    }
}
