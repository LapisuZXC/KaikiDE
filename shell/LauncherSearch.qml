import QtQuick

// The line under the eyes: a greeting until something is typed, then the
// search box. The field has the keyboard all the time, so that typing works
// from anywhere and an input method finds a real text field.
Item {
    id: search

    required property var kaiki
    property real k: 1
    property string greeting: ""
    // Shown instead of the greeting, and above what is typed.
    property string problem: ""
    property int found: 0
    property color quietColor: kaiki.fg1
    readonly property alias text: input.text

    signal keyPressed(var event)
    // The text is another one, and not because of reset().
    signal edited()

    function clear() { input.clear(); }
    function reset() {
        resetting = true;
        input.clear();
        resetting = false;
    }
    function focusInput() { input.forceActiveFocus(); }

    property bool resetting: false
    onTextChanged: if (!resetting) edited()

    readonly property bool typing: input.text !== "" || input.inputMethodComposing

    width: 480 * k
    height: 56 * k

    Text {
        visible: text !== "" && (search.problem !== "" || !search.typing)
        anchors.horizontalCenter: parent.horizontalCenter
        y: search.typing ? -height - 8 * search.k : (parent.height - height) / 2
        width: Math.min(implicitWidth, 1100 * search.k)
        horizontalAlignment: Text.AlignHCenter
        wrapMode: Text.Wrap
        textFormat: Text.PlainText
        text: search.problem || search.greeting
        color: search.quietColor
        font.family: search.kaiki.fontUI
        font.pixelSize: Math.max(12, Math.round(19 * search.k))
    }

    Rectangle {
        anchors.fill: parent
        opacity: search.typing ? 1 : 0
        radius: search.kaiki.corner(8)
        color: search.kaiki.bg1
        border.width: 1
        border.color: search.kaiki.accent1

        TextInput {
            id: input
            anchors.left: parent.left
            anchors.right: count.left
            anchors.margins: 20 * search.k
            anchors.verticalCenter: parent.verticalCenter
            focus: true
            clip: true
            color: search.kaiki.fg0
            selectionColor: search.kaiki.accent1
            selectedTextColor: search.kaiki.accent1Fg
            font.family: search.kaiki.fontUI
            font.pixelSize: Math.max(13, Math.round(22 * search.k))

            // While an input method composes a word, the keys are its own.
            Keys.onPressed: function(event) {
                if (!input.inputMethodComposing) search.keyPressed(event);
            }
        }

        Text {
            id: count
            anchors.right: parent.right
            anchors.rightMargin: 20 * search.k
            anchors.verticalCenter: parent.verticalCenter
            textFormat: Text.PlainText
            text: search.found > 0 ? search.found : "nobody"
            color: search.kaiki.noteColor
            font.family: search.kaiki.fontUI
            font.pixelSize: Math.max(11, Math.round(17 * search.k))
        }
    }
}
