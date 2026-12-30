import QtQuick

// The settings hub's one button: a section, a choice, a switch or an action.
// SettingsSection moves the keyboard focus onto it with the arrows; Enter or
// Space then do what a click does.
Rectangle {
    id: btn

    required property var kaiki
    property string label: ""
    // Filled with the accent: the selected choice, a switch that is on.
    property bool on: false
    // The setting does nothing right now (another engine, a lower intensity).
    property bool dim: false
    // It takes something away for good: lit in the error colour under the
    // mouse, and with `asking` while it waits for the second press.
    property bool danger: false
    property bool asking: false
    readonly property bool alarmed: danger && (asking || hovered)
    property color fill: kaiki.bg0
    property color textColor: kaiki.fg0
    property int textSize: 11
    property bool bold: true
    property int padding: 11
    // The label starts at the left edge: a button in a column of them.
    property bool alignLeft: false
    // The field the button writes, as the tab's `sources` name it, and
    // whether the user changed it: the button then carries the override dot.
    property string sourceKey: ""
    property bool overridden: false
    // SettingsSection collects the items that carry this as its focus stops.
    property bool settingFocusable: true
    readonly property bool hovered: mouse.containsMouse

    signal clicked()

    implicitWidth: text.implicitWidth + 2 * padding
    implicitHeight: 30
    radius: kaiki.corner(8)
    opacity: dim ? 0.55 : 1
    color: alarmed ? kaiki.err : on ? kaiki.accent1 : (hovered ? kaiki.bg2 : fill)
    Behavior on color { ColorAnimation { duration: btn.kaiki.hoverMs } }
    border.width: 1
    border.color: kaiki.borderIn

    Keys.onPressed: function(event) {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            // A key held down must not answer its own question.
            if (!btn.danger || !event.isAutoRepeat) btn.clicked();
            event.accepted = true;
        }
    }

    Text {
        id: text
        anchors.verticalCenter: parent.verticalCenter
        x: btn.alignLeft ? btn.padding : (btn.width - width) / 2
        textFormat: Text.PlainText
        text: btn.label
        color: btn.alarmed ? btn.kaiki.errFg : btn.on ? btn.kaiki.accent1Fg : btn.textColor
        Behavior on color { ColorAnimation { duration: btn.kaiki.hoverMs } }
        font.family: btn.kaiki.fontUI
        font.pixelSize: btn.textSize
        font.bold: btn.bold
    }

    SettingSourceDot {
        kaiki: btn.kaiki
        visible: btn.overridden
        onAccent: btn.on
        anchors.top: parent.top
        anchors.right: parent.right
        anchors.margins: 5
    }

    SettingFocusRing {
        kaiki: btn.kaiki
        visible: btn.activeFocus
        onAccent: btn.on || btn.alarmed
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: btn.clicked()
    }
}
