import QtQuick

// A small keyboard-reachable button: Enter, Space or a click activates it, and
// Left and Right step it when it stands for a choice.
Rectangle {
    id: chip

    required property var look
    property string text: ""
    property string hint: ""
    signal activated
    signal stepped(int by)

    activeFocusOnTab: visible && enabled
    implicitWidth: label.implicitWidth + 24 * look.scale
    implicitHeight: 30 * look.scale
    radius: Math.min(look.radius, height / 2)
    color: Qt.alpha(look.bg1, area.containsMouse || activeFocus ? 0.95 : 0.6)
    border.width: activeFocus ? 2 * look.scale : look.borderWidth
    border.color: activeFocus ? look.accent1 : Qt.alpha(look.accent2, 0.35)

    Accessible.role: Accessible.Button
    Accessible.name: hint !== "" ? hint + ": " + text : text
    Accessible.onPressAction: chip.activated()

    Keys.onReturnPressed: activated()
    Keys.onEnterPressed: activated()
    Keys.onSpacePressed: activated()
    Keys.onLeftPressed: stepped(-1)
    Keys.onRightPressed: stepped(1)

    Text {
        id: label
        anchors.centerIn: parent
        text: chip.text
        color: chip.activeFocus ? chip.look.fg0 : chip.look.fg1
        font.family: chip.look.fontUI
        font.pixelSize: 13 * chip.look.scale
    }

    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: chip.activated()
    }
}
