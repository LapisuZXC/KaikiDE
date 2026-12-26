import QtQuick
import QtQuick.Layouts

// What KaikiDE draws around a panel: the card with the title, the theme's name
// and the close button. The shell's window and the one of a plugin share it.
Rectangle {
    id: card

    required property var kaiki
    property string title: ""
    // A Japanese word in front of the title, for the kaiki look.
    property string mark: ""
    default property alias content: column.data

    signal moveRequested()
    signal closeRequested()

    radius: card.kaiki.uiRadius
    color: card.kaiki.bg1
    border.width: card.kaiki.uiBorderWidth
    border.color: Qt.tint(card.kaiki.borderIn, Qt.rgba(card.kaiki.accent1.r, card.kaiki.accent1.g, card.kaiki.accent1.b, 0.35))
    clip: true

    ColumnLayout {
        id: column
        anchors.fill: parent
        // Clear of a wide border and of the corner's curve, which
        // cuts 0.3 of the radius off a square corner.
        anchors.margins: Math.max(16, Math.ceil(card.kaiki.uiBorderWidth + 0.3 * card.kaiki.uiRadius) + 4)
        spacing: 12

        Item {
            Layout.fillWidth: true
            implicitHeight: headerRow.implicitHeight

            MouseArea {
                anchors.fill: parent
                acceptedButtons: Qt.LeftButton
                cursorShape: Qt.SizeAllCursor
                onPressed: card.moveRequested()
            }

            RowLayout {
                id: headerRow
                anchors.fill: parent
                spacing: 10

                StyleMark {
                    kaiki: card.kaiki
                    word: card.mark
                    font.pixelSize: 18
                }

                Text {
                    textFormat: Text.PlainText
                    text: card.title
                    color: card.kaiki.fg0
                    font.family: card.kaiki.fontUI
                    font.pixelSize: 16
                    font.bold: true
                    Layout.fillWidth: true
                }

                Rectangle {
                    visible: card.kaiki.themeShort !== ""
                    color: card.kaiki.bg2
                    border.width: 1
                    border.color: card.kaiki.borderIn
                    radius: card.kaiki.corner(8)
                    implicitWidth: themeBadgeTxt.implicitWidth + 16
                    implicitHeight: 26

                    Text {
                        id: themeBadgeTxt
                        anchors.centerIn: parent
                        textFormat: Text.PlainText
                        text: (card.kaiki.themeGlyph ? card.kaiki.themeGlyph + " " : "") + card.kaiki.themeLabel
                        color: card.kaiki.accent1
                        font.family: card.kaiki.fontUI
                        font.pixelSize: 11
                        font.bold: true
                    }
                }

                Rectangle {
                    width: 28
                    height: 28
                    radius: card.kaiki.corner(8)
                    color: closeMouse.containsMouse ? card.kaiki.err : card.kaiki.bg2
                    Behavior on color { ColorAnimation { duration: card.kaiki.hoverMs } }
                    border.width: 1
                    border.color: card.kaiki.borderIn

                    Text {
                        anchors.centerIn: parent
                        text: "✕"
                        color: closeMouse.containsMouse ? card.kaiki.accent1Fg : card.kaiki.fg1
                        Behavior on color { ColorAnimation { duration: card.kaiki.hoverMs } }
                        font.pixelSize: 13
                        font.bold: true
                    }

                    MouseArea {
                        id: closeMouse
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: card.closeRequested()
                    }
                }
            }
        }

        Rectangle {
            Layout.fillWidth: true
            height: 1
            color: card.kaiki.borderIn
        }
    }
}
