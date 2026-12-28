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

    // The row the keyboard or the mouse is on; -1 for none.
    property int at: -1

    function usable(i) {
        const entry = opener.children.values[i];
        return !!entry && !entry.isSeparator && entry.enabled;
    }

    // The next usable row that way, going round at the ends.
    function move(by) {
        const n = opener.children.values.length;
        let i = at < 0 && by < 0 ? n : at;
        for (let tries = 0; tries < n; tries++) {
            i = (i + by + n) % n;
            if (!usable(i)) continue;
            at = i;
            const row = rows.itemAt(i);
            if (row.y < pane.contentY) pane.contentY = row.y;
            else if (row.y + row.height > pane.contentY + pane.height) pane.contentY = row.y + row.height - pane.height;
            return;
        }
    }

    function pick(i) {
        if (!usable(i)) return;
        const entry = opener.children.values[i];
        if (entry.hasChildren) {
            trail = trail.concat([entry]);
        } else {
            entry.triggered();
            done();
        }
    }

    function leaveSubmenu() {
        trail = trail.slice(0, -1);
    }

    onCurrentChanged: at = -1

    // Escape is the owner's: it closes the whole menu.
    Keys.onPressed: function(event) {
        switch (kaiki.shortcutKey(event)) {
        case Qt.Key_Up:
        case Qt.Key_K: move(-1); break;
        case Qt.Key_Down:
        case Qt.Key_J: move(1); break;
        case Qt.Key_Right:
        case Qt.Key_L: if (at >= 0 && opener.children.values[at].hasChildren) pick(at); break;
        case Qt.Key_Left:
        case Qt.Key_H:
        case Qt.Key_Backspace: if (trail.length > 0) leaveSubmenu(); break;
        case Qt.Key_Return:
        case Qt.Key_Enter:
        case Qt.Key_Space: if (!event.isAutoRepeat) pick(at); break;
        default: return;
        }
        event.accepted = true;
    }

    // The submenus opened so far; the last one is shown.
    property var trail: []
    readonly property var current: trail.length > 0 ? trail[trail.length - 1] : menu

    implicitWidth: 220
    implicitHeight: Math.min(col.implicitHeight + 10, maxHeight)
    radius: m.kaiki.corner(8)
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
        id: pane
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
                    Text { text: "back"; color: m.kaiki.noteColor; font.family: m.kaiki.fontUI; font.pixelSize: 11 }
                }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: m.leaveSubmenu()
                }
            }

            Repeater {
                id: rows
                model: opener.children

                Item {
                    id: row
                    required property var modelData
                    required property int index
                    readonly property bool lit: m.at === index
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
                        radius: m.kaiki.corner(6)
                        color: row.lit ? m.kaiki.bg2 : "transparent"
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
                                color: row.modelData.enabled ? (row.lit ? m.kaiki.fg0 : m.kaiki.fg1) : m.kaiki.noteColor
                                font.family: m.kaiki.fontUI
                                font.pixelSize: 12
                                elide: Text.ElideRight
                            }
                            Text {
                                visible: row.modelData.hasChildren
                                text: "›"
                                color: m.kaiki.noteColor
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
                            onEntered: m.at = row.index
                            onClicked: m.pick(row.index)
                        }
                    }
                }
            }

            Text {
                visible: opener.children.values.length === 0
                Layout.margins: 8
                text: "No menu"
                color: m.kaiki.noteColor
                font.family: m.kaiki.fontUI
                font.pixelSize: 11
            }
        }
    }
}
