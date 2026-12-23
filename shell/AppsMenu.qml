import QtQuick
import QtQuick.Layouts
import Quickshell

// A tray item's menu drawn in the theme (QsMenuOpener reads the app's
// DBusMenu). A submenu opens in place, with a row to go back.
Rectangle {
    id: m

    required property var kaiki
    // The item's menu handle (SystemTrayItem.menu).
    property var menu: null
    // A long menu scrolls inside this height.
    property real maxHeight: 420
    signal done()

    // The submenus opened so far; the last one is shown.
    property var trail: []
    readonly property var current: trail.length > 0 ? trail[trail.length - 1] : menu

    implicitWidth: 220
    implicitHeight: Math.min(col.implicitHeight + 10, maxHeight)
    radius: Math.max(6, m.kaiki.uiRadius * 0.6)
    color: m.kaiki.bg1
    border.width: 1
    border.color: m.kaiki.borderIn

    onMenuChanged: trail = []

    QsMenuOpener {
        id: opener
        menu: m.current
        // A submenu the app rebuilt or dropped: start again from the top.
        onMenuChanged: if (menu === null && m.trail.length > 0) m.trail = []
    }

    Flickable {
        anchors { fill: parent; margins: 5 }
        contentHeight: col.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        ColumnLayout {
            id: col
            width: parent.width
            spacing: 1

            Item {
                visible: m.trail.length > 0
                Layout.fillWidth: true
                Layout.margins: 4
                implicitHeight: back.implicitHeight
                Row {
                    id: back
                    spacing: 6
                    Text { text: "‹"; color: m.kaiki.accent1; font.family: m.kaiki.fontUI; font.pixelSize: 13 }
                    Text { text: "back"; color: m.kaiki.muted; font.family: m.kaiki.fontUI; font.pixelSize: 11 }
                }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: m.trail = m.trail.slice(0, -1)
                }
            }

            Repeater {
                model: opener.children

                Item {
                    id: row
                    required property var modelData
                    Layout.fillWidth: true
                    implicitHeight: modelData.isSeparator ? 9 : 28

                    Rectangle {
                        visible: row.modelData.isSeparator
                        anchors.centerIn: parent
                        width: parent.width - 12
                        height: 1
                        color: m.kaiki.borderIn
                    }

                    Rectangle {
                        visible: !row.modelData.isSeparator
                        anchors.fill: parent
                        radius: 6
                        color: area.containsMouse && row.modelData.enabled ? m.kaiki.bg2 : "transparent"
                        Behavior on color { ColorAnimation { duration: m.kaiki.hoverMs } }

                        RowLayout {
                            anchors { fill: parent; leftMargin: 8; rightMargin: 8 }
                            spacing: 8
                            Text {
                                Layout.preferredWidth: 12
                                text: row.modelData.checkState !== Qt.Checked ? "" : (row.modelData.buttonType === QsMenuButtonType.RadioButton ? "●" : "✓")
                                color: m.kaiki.accent1
                                font.family: m.kaiki.fontUI
                                font.pixelSize: 11
                            }
                            Text {
                                Layout.fillWidth: true
                                textFormat: Text.PlainText
                                text: row.modelData.text.replace(/_([^_])/g, "$1")
                                color: row.modelData.enabled ? (area.containsMouse ? m.kaiki.fg0 : m.kaiki.fg1) : m.kaiki.muted
                                font.family: m.kaiki.fontUI
                                font.pixelSize: 12
                                elide: Text.ElideRight
                            }
                            Text {
                                visible: row.modelData.hasChildren
                                text: "›"
                                color: m.kaiki.muted
                                font.family: m.kaiki.fontUI
                                font.pixelSize: 13
                            }
                        }

                        MouseArea {
                            id: area
                            anchors.fill: parent
                            hoverEnabled: true
                            enabled: row.modelData.enabled
                            cursorShape: Qt.PointingHandCursor
                            onClicked: {
                                if (row.modelData.hasChildren) {
                                    m.trail = m.trail.concat([row.modelData]);
                                } else {
                                    row.modelData.triggered();
                                    m.done();
                                }
                            }
                        }
                    }
                }
            }

            Text {
                visible: opener.children.values.length === 0
                Layout.margins: 8
                text: "No menu"
                color: m.kaiki.muted
                font.family: m.kaiki.fontUI
                font.pixelSize: 11
            }
        }
    }
}
