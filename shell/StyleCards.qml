import QtQuick

// The style of the shell, each option with a small drawing of what it changes:
// a talisman on its pin, or a stack of plain cards. The drawings use only the
// theme's own colours and fonts, so they are true for any theme.
Row {
    id: cards

    required property var kaiki
    property var options: []
    property string value: ""
    // The field this setting writes, as the tab's `sources` name it.
    property string sourceKey: ""

    signal picked(string id)

    function words(id) {
        return id.charAt(0).toUpperCase() + id.slice(1);
    }

    spacing: 8

    // Two lines of writing on a slip or a card.
    component Lines: Column {
        spacing: 4
        Rectangle { width: 38; height: 3; radius: cards.kaiki.corner(1); color: cards.kaiki.fg0 }
        Rectangle { width: 26; height: 3; radius: cards.kaiki.corner(1); color: cards.kaiki.muted }
    }

    component Slip: Item {
        Rectangle {
            id: paper
            anchors.fill: parent
            anchors.topMargin: 3
            color: cards.kaiki.bg2
            border.width: 1
            border.color: cards.kaiki.borderIn

            Rectangle {
                id: strip
                x: 1
                y: 1
                width: 20
                height: parent.height - 2
                color: cards.kaiki.bg0
                Text {
                    anchors.centerIn: parent
                    textFormat: Text.PlainText
                    text: "札"
                    color: cards.kaiki.accent2
                    font.family: cards.kaiki.fontCJK
                    font.pixelSize: 13
                }
            }
            Lines { x: 29; anchors.verticalCenter: parent.verticalCenter }
        }
        // The pin.
        Rectangle {
            anchors.horizontalCenter: parent.horizontalCenter
            width: 6
            height: 6
            radius: 3
            color: cards.kaiki.accent2
        }
    }

    component Stack: Item {
        Repeater {
            model: 3
            delegate: Rectangle {
                required property int index
                // The last one is the front card; those behind show an edge.
                x: 5 * (2 - index)
                y: 4 * index
                width: parent.width - 2 * x
                height: parent.height - 8
                radius: cards.kaiki.corner(5)
                color: cards.kaiki.bg2
                border.width: 1
                border.color: cards.kaiki.borderIn
            }
        }
        Lines { x: 10; y: 8 + (parent.height - 8 - height) / 2 }
    }

    Repeater {
        model: cards.options
        delegate: Rectangle {
            id: card
            required property string modelData
            property bool settingFocusable: true
            readonly property bool on: cards.value === modelData

            width: 116
            height: 72
            radius: cards.kaiki.corner(8)
            color: on ? cards.kaiki.accent1 : (mouse.containsMouse ? cards.kaiki.bg2 : cards.kaiki.bg0)
            Behavior on color { ColorAnimation { duration: cards.kaiki.hoverMs } }
            border.width: 1
            border.color: cards.kaiki.borderIn

            Accessible.role: Accessible.RadioButton
            Accessible.name: cards.words(modelData)
            Accessible.checked: on

            Keys.onPressed: function(event) {
                if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                    cards.picked(modelData);
                    event.accepted = true;
                }
            }

            Rectangle {
                x: 5
                y: 5
                width: parent.width - 10
                height: 44
                radius: cards.kaiki.corner(4)
                color: cards.kaiki.bg1

                Loader {
                    anchors.centerIn: parent
                    width: 78
                    height: 32
                    sourceComponent: card.modelData === "kaiki" ? slip : stack
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 49 + (parent.height - 49 - height) / 2
                textFormat: Text.PlainText
                text: cards.words(card.modelData)
                color: card.on ? cards.kaiki.accent1Fg : cards.kaiki.fg0
                font.family: cards.kaiki.fontUI
                font.pixelSize: 11
                font.bold: card.on
            }

            SettingFocusRing {
                kaiki: cards.kaiki
                visible: card.activeFocus
                onAccent: card.on
            }

            MouseArea {
                id: mouse
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: cards.picked(card.modelData)
            }
        }
    }

    Component { id: slip; Slip {} }
    Component { id: stack; Stack {} }
}
