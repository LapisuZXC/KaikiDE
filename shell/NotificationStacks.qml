import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Wayland

// The plain hub: a narrow drawer with one pile of cards per app. A pile shows
// its newest card with the next ones peeking out underneath; a click on
// "+N more" fans it out into a list and "collapse" stacks it again. Same state
// as the talisman board, so the history, the counter and Do Not Disturb match.
Scope {
    id: stacks

    required property var center
    required property var kaiki

    readonly property bool shown: center.hubOpen && center.layout === "stacks"
    // Apps whose pile is fanned out.
    property var fanned: ({})

    readonly property var piles: {
        center.revision;
        const order = [];
        const byApp = {};
        for (const e of center.history) {
            if (!byApp[e.app]) {
                byApp[e.app] = [];
                order.push(e.app);
            }
            byApp[e.app].push(e);
        }
        return order.map(app => ({ app: app, entries: byApp[app] }));
    }

    function setFanned(app, on) {
        const next = Object.assign({}, fanned);
        if (on) next[app] = true;
        else delete next[app];
        fanned = next;
    }

    PanelWindow {
        id: win

        visible: stacks.shown || slide.running
        color: "transparent"
        anchors { top: true; right: true; bottom: true }
        margins { top: 8; right: 10; bottom: 10 }
        implicitWidth: 430
        exclusionMode: ExclusionMode.Normal
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "kaiki-notification-hub"
        WlrLayershell.keyboardFocus: stacks.shown ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

        Rectangle {
            id: panel
            width: parent.width
            height: parent.height
            radius: stacks.kaiki.uiRadius
            color: stacks.kaiki.bg0
            border.width: stacks.kaiki.uiBorderWidth
            border.color: Qt.tint(stacks.kaiki.borderIn, Qt.rgba(stacks.kaiki.accent1.r, stacks.kaiki.accent1.g, stacks.kaiki.accent1.b, 0.35))
            clip: true
            focus: stacks.shown

            transform: Translate {
                x: stacks.shown ? 0 : win.implicitWidth + 20
                Behavior on x {
                    NumberAnimation { id: slide; duration: 240; easing.type: Easing.OutCubic }
                }
            }

            Keys.onEscapePressed: stacks.center.setHub(false)

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 14
                spacing: 10

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 8

                    ColumnLayout {
                        spacing: 1
                        Layout.fillWidth: true
                        Text {
                            text: "Notifications"
                            color: stacks.kaiki.fg0
                            font.family: stacks.kaiki.fontUI
                            font.pixelSize: 15
                            font.bold: true
                        }
                        Text {
                            text: { stacks.center.revision; return stacks.center.history.length + " in history · " + stacks.center.unread + " unread"; }
                            color: stacks.kaiki.muted
                            font.family: stacks.kaiki.fontUI
                            font.pixelSize: 10
                        }
                    }

                    Rectangle {
                        implicitWidth: dndRow.implicitWidth + 16
                        implicitHeight: 26
                        radius: 13
                        color: stacks.center.dnd ? stacks.kaiki.accent1 : stacks.kaiki.bg2
                        border.width: 1
                        border.color: stacks.kaiki.borderIn
                        Row {
                            id: dndRow
                            anchors.centerIn: parent
                            spacing: 6
                            Text {
                                text: stacks.center.dnd ? "󰂛" : "󰂚"
                                color: stacks.center.dnd ? stacks.kaiki.accent1Fg : stacks.kaiki.fg1
                                font.family: stacks.kaiki.fontUI
                                font.pixelSize: 12
                            }
                            Text {
                                text: "DND"
                                color: stacks.center.dnd ? stacks.kaiki.accent1Fg : stacks.kaiki.fg1
                                font.family: stacks.kaiki.fontUI
                                font.pixelSize: 11
                                font.bold: true
                            }
                        }
                        MouseArea {
                            anchors.fill: parent
                            cursorShape: Qt.PointingHandCursor
                            onClicked: {
                                stacks.center.dnd = !stacks.center.dnd;
                                stacks.center.signalBar();
                            }
                        }
                    }

                    Rectangle {
                        implicitWidth: clearTxt.implicitWidth + 18
                        implicitHeight: 26
                        radius: Math.max(4, Math.min(stacks.kaiki.uiRadius, 8))
                        opacity: stacks.center.history.length > 0 ? 1 : 0.4
                        color: clearHover.containsMouse && stacks.center.history.length > 0 ? stacks.kaiki.err : stacks.kaiki.bg2
                        border.width: 1
                        border.color: stacks.kaiki.borderIn
                        Text {
                            id: clearTxt
                            anchors.centerIn: parent
                            text: "Clear all"
                            color: clearHover.containsMouse && stacks.center.history.length > 0 ? stacks.kaiki.accent1Fg : stacks.kaiki.fg1
                            font.family: stacks.kaiki.fontUI
                            font.pixelSize: 11
                            font.bold: true
                        }
                        MouseArea {
                            id: clearHover
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: stacks.center.clearAll()
                        }
                    }

                    Rectangle {
                        width: 26; height: 26
                        radius: Math.max(4, Math.min(stacks.kaiki.uiRadius, 8))
                        color: closeHover.containsMouse ? stacks.kaiki.err : stacks.kaiki.bg2
                        border.width: 1
                        border.color: stacks.kaiki.borderIn
                        Text {
                            anchors.centerIn: parent
                            text: "✕"
                            color: closeHover.containsMouse ? stacks.kaiki.accent1Fg : stacks.kaiki.fg1
                            font.pixelSize: 12
                            font.bold: true
                        }
                        MouseArea {
                            id: closeHover
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: stacks.center.setHub(false)
                        }
                    }
                }

                Rectangle {
                    Layout.fillWidth: true
                    height: 1
                    color: stacks.kaiki.borderIn
                }

                Flickable {
                    id: list
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    contentHeight: pilesCol.implicitHeight + 16
                    clip: true
                    boundsBehavior: Flickable.StopAtBounds

                    Column {
                        id: pilesCol
                        width: list.width
                        spacing: 14

                        Repeater {
                            model: stacks.piles

                            // One pile per app.
                            Column {
                                id: pile
                                required property var modelData
                                readonly property var entries: modelData.entries
                                readonly property bool open: stacks.fanned[modelData.app] === true || entries.length === 1
                                width: pilesCol.width
                                spacing: 6

                                RowLayout {
                                    width: parent.width
                                    spacing: 8
                                    Text {
                                        text: pile.entries[0].appName
                                        color: stacks.kaiki.fg0
                                        font.family: stacks.kaiki.fontUI
                                        font.pixelSize: 11
                                        font.bold: true
                                    }
                                    Rectangle {
                                        implicitWidth: cnt.implicitWidth + 10
                                        implicitHeight: 16
                                        radius: 8
                                        color: stacks.kaiki.bg2
                                        Text {
                                            id: cnt
                                            anchors.centerIn: parent
                                            text: pile.entries.length
                                            color: stacks.kaiki.fg1
                                            font.family: stacks.kaiki.fontUI
                                            font.pixelSize: 9
                                        }
                                    }
                                    Item { Layout.fillWidth: true }
                                    Text {
                                        visible: pile.entries.length > 1 && pile.open
                                        text: "collapse"
                                        color: stacks.kaiki.accent1
                                        font.family: stacks.kaiki.fontUI
                                        font.pixelSize: 10
                                        MouseArea {
                                            anchors.fill: parent
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: stacks.setFanned(pile.modelData.app, false)
                                        }
                                    }
                                    Text {
                                        text: "clear"
                                        color: clearAppHover.containsMouse ? stacks.kaiki.err : stacks.kaiki.accent1
                                        font.family: stacks.kaiki.fontUI
                                        font.pixelSize: 10
                                        MouseArea {
                                            id: clearAppHover
                                            anchors.fill: parent
                                            hoverEnabled: true
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: stacks.center.removeApp(pile.modelData.app)
                                        }
                                    }
                                }

                                // Fanned out: every card in a list.
                                Repeater {
                                    model: pile.open ? pile.entries : []
                                    NotificationCard {
                                        required property var modelData
                                        width: pile.width
                                        kaiki: stacks.kaiki
                                        center: stacks.center
                                        entry: modelData
                                        fresh: stacks.shown && (Date.now() - modelData.time.getTime()) < 1500
                                        onBurned: stacks.center.remove(modelData.nid)
                                        onClicked: stacks.center.activate(modelData.nid)
                                    }
                                }

                                // Stacked: the newest card, with up to two more
                                // peeking out beneath it.
                                Item {
                                    visible: !pile.open
                                    width: pile.width
                                    height: visible ? topCard.implicitHeight + Math.min(pile.entries.length - 1, 2) * 7 : 0

                                    Repeater {
                                        model: pile.open ? 0 : Math.min(pile.entries.length - 1, 2)
                                        Rectangle {
                                            required property int index
                                            x: (index + 1) * 8
                                            width: pile.width - (index + 1) * 16
                                            y: topCard.implicitHeight - 20 + (index + 1) * 7
                                            height: 20
                                            radius: stacks.kaiki.uiLayout === "glass" ? stacks.kaiki.uiRadius : 2
                                            // A shade lighter than the board and edged like a
                                            // card, so the pile reads in dark themes too.
                                            color: stacks.kaiki.bg2
                                            opacity: 1 - index * 0.35
                                            border.width: 1
                                            border.color: Qt.tint(stacks.kaiki.borderIn, Qt.rgba(stacks.kaiki.accent1.r, stacks.kaiki.accent1.g, stacks.kaiki.accent1.b, 0.3))
                                        }
                                    }

                                    NotificationCard {
                                        id: topCard
                                        width: pile.width
                                        kaiki: stacks.kaiki
                                        center: stacks.center
                                        entry: pile.entries[0]
                                        fresh: false
                                        onBurned: stacks.center.remove(pile.entries[0].nid)
                                        onClicked: stacks.center.activate(pile.entries[0].nid)
                                    }
                                }

                                Text {
                                    visible: !pile.open
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: "+" + (pile.entries.length - 1) + " more · click to fan out"
                                    color: stacks.kaiki.muted
                                    font.family: stacks.kaiki.fontUI
                                    font.pixelSize: 10
                                    MouseArea {
                                        anchors.fill: parent
                                        anchors.margins: -4
                                        cursorShape: Qt.PointingHandCursor
                                        onClicked: stacks.setFanned(pile.modelData.app, true)
                                    }
                                }
                            }
                        }

                        Column {
                            visible: stacks.piles.length === 0
                            width: pilesCol.width
                            topPadding: 80
                            spacing: 6
                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: "󰂚"
                                color: stacks.kaiki.muted
                                font.family: stacks.kaiki.fontUI
                                font.pixelSize: 34
                            }
                            Text {
                                anchors.horizontalCenter: parent.horizontalCenter
                                text: "No notifications. All quiet."
                                color: stacks.kaiki.muted
                                font.family: stacks.kaiki.fontUI
                                font.pixelSize: 11
                            }
                        }
                    }
                }
            }
        }
    }
}
