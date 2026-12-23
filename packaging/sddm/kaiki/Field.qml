import QtQuick

// The input field of the login form, shaped like hyprlock's.
Rectangle {
    id: field

    required property var look
    property alias text: input.text
    property alias readOnly: input.readOnly
    property string placeholder: ""
    property bool secret: false
    property bool failed: false
    signal accepted
    signal edited

    function forceActiveFocus() {
        input.forceActiveFocus();
    }

    implicitWidth: 320 * look.scale
    implicitHeight: 46 * look.scale
    radius: Math.min(look.radius, height / 2)
    color: Qt.alpha(look.bg1, 0.9)
    border.width: (input.activeFocus ? 2 : 1) * look.borderWidth
    border.color: failed ? look.err : input.activeFocus ? look.accent1 : Qt.alpha(look.accent2, 0.5)

    TextInput {
        id: input
        anchors.fill: parent
        anchors.leftMargin: 16 * field.look.scale
        anchors.rightMargin: 16 * field.look.scale
        activeFocusOnTab: true
        horizontalAlignment: TextInput.AlignHCenter
        verticalAlignment: TextInput.AlignVCenter
        clip: true
        echoMode: field.secret ? TextInput.Password : TextInput.Normal
        passwordCharacter: "●"
        inputMethodHints: Qt.ImhNoPredictiveText | Qt.ImhNoAutoUppercase | (field.secret ? Qt.ImhSensitiveData : 0)
        color: field.look.fg0
        selectionColor: field.look.accent2
        font.family: field.look.fontUI
        font.pixelSize: 16 * field.look.scale
        Accessible.name: field.placeholder
        // The text is centered, so a cursor in an empty field would cut the placeholder.
        cursorDelegate: Rectangle {
            width: Math.max(1, field.look.scale)
            color: field.look.fg0
            visible: input.cursorVisible && input.text !== ""
        }
        onAccepted: field.accepted()
        onTextEdited: field.edited()
    }

    Text {
        anchors.centerIn: parent
        visible: input.text === ""
        text: field.placeholder
        color: field.look.fg1
        font.family: field.look.fontUI
        font.italic: true
        font.pixelSize: 15 * field.look.scale
    }
}
