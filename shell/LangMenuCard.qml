import QtQuick
import QtQuick.Layouts

// The dropdown's card: rows, keys and theme styling. LangMenu.qml places it in a
// layer-shell window; keeping it separate lets it render outside one, too.
Rectangle {
    id: card

    required property var owner
    implicitHeight: column.implicitHeight + 16
    radius: card.owner.kaiki.uiRadius
    color: card.owner.kaiki.bg1
    border.width: card.owner.kaiki.uiBorderWidth
    border.color: Qt.tint(card.owner.kaiki.borderIn, Qt.rgba(card.owner.kaiki.accent1.r, card.owner.kaiki.accent1.g, card.owner.kaiki.accent1.b, 0.35))
    clip: true
    focus: true

    Keys.onPressed: function(ev) {
        if (ev.key === Qt.Key_Escape) {
            card.owner.hide();
        } else if (ev.key === Qt.Key_Up || ev.key === Qt.Key_K || (ev.key === Qt.Key_Tab && (ev.modifiers & Qt.ShiftModifier))) {
            card.owner.move(-1);
        } else if (ev.key === Qt.Key_Down || ev.key === Qt.Key_J || ev.key === Qt.Key_Tab) {
            card.owner.move(1);
        } else if (ev.key === Qt.Key_Home) {
            card.owner.selectedIdx = 0;
        } else if (ev.key === Qt.Key_End) {
            card.owner.selectedIdx = Math.max(0, card.owner.entries.length - 1);
        } else if (ev.key === Qt.Key_Return || ev.key === Qt.Key_Enter || ev.key === Qt.Key_Space) {
            card.owner.choose(card.owner.selectedIdx);
        } else if (ev.key >= Qt.Key_1 && ev.key <= Qt.Key_9) {
            card.owner.choose(ev.key - Qt.Key_1);
        } else {
            return;
        }
        ev.accepted = true;
    }

    ColumnLayout {
        id: column
        anchors.fill: parent
        anchors.margins: 8
        spacing: 4

        Text {
            visible: card.owner.errorText !== ""
            Layout.fillWidth: true
            Layout.margins: 6
            text: card.owner.errorText
            color: card.owner.kaiki.muted
            font.family: card.owner.kaiki.fontUI
            font.pixelSize: 12
            wrapMode: Text.Wrap
        }

        Repeater {
            model: card.owner.entries

            delegate: Rectangle {
                id: row
                required property var modelData
                required property int index
                readonly property bool selected: card.owner.selectedIdx === index

                Layout.fillWidth: true
                implicitHeight: card.owner.rowHeight
                radius: Math.max(4, Math.min(card.owner.kaiki.uiRadius, 10))
                color: selected ? card.owner.kaiki.bg2 : "transparent"
                Behavior on color { ColorAnimation { duration: card.owner.kaiki.ms(120) } }
                border.width: selected ? 1 : 0
                border.color: card.owner.kaiki.accent1

                RowLayout {
                    anchors.fill: parent
                    anchors.leftMargin: 8
                    anchors.rightMargin: 10
                    spacing: 10

                    Rectangle {
                        implicitWidth: 34
                        implicitHeight: 22
                        radius: Math.max(4, Math.min(card.owner.kaiki.uiRadius, 6))
                        color: row.modelData.active ? card.owner.kaiki.accent1 : card.owner.kaiki.bg0
                        Behavior on color { ColorAnimation { duration: card.owner.kaiki.ms(120) } }
                        border.width: 1
                        border.color: card.owner.kaiki.borderIn

                        Text {
                            anchors.centerIn: parent
                            text: row.modelData.label
                            color: row.modelData.active ? card.owner.kaiki.accent1Fg : card.owner.kaiki.fg1
                            Behavior on color { ColorAnimation { duration: card.owner.kaiki.ms(120) } }
                            font.family: card.owner.kaiki.fontUI
                            font.pixelSize: 11
                            font.bold: true
                        }
                    }

                    Text {
                        Layout.fillWidth: true
                        text: row.modelData.name
                        color: row.modelData.active ? card.owner.kaiki.fg0 : card.owner.kaiki.fg1
                        Behavior on color { ColorAnimation { duration: card.owner.kaiki.ms(120) } }
                        font.family: card.owner.kaiki.fontUI
                        font.pixelSize: 12
                        font.bold: row.modelData.active
                        elide: Text.ElideRight
                    }

                    Text {
                        text: row.index < 9 ? String(row.index + 1) : ""
                        color: card.owner.kaiki.muted
                        font.family: card.owner.kaiki.fontMono
                        font.pixelSize: 10
                    }
                }

                MouseArea {
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onEntered: card.owner.selectedIdx = row.index
                    onClicked: card.owner.choose(row.index)
                }
            }
        }
    }
}
