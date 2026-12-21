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

    // One row per app, newest first, kept in place by syncModel; a pile whose
    // last card went folds away and then removes itself.
    ListModel {
        id: pileModel
    }

    function syncPiles() {
        center.syncApps(pileModel);
    }

    Connections {
        target: stacks.center
        function onRevisionChanged() { stacks.syncPiles(); }
    }

    Component.onCompleted: syncPiles()

    // Clear all: the cards slide out first, then the history is emptied.
    // Only what was there at the click goes: one arriving meanwhile stays.
    function leaveAll() {
        const ids = center.allIds();
        if (!shown || center.motion === "minimal") {
            center.removeMany(ids);
            return;
        }
        for (let i = 0; i < pileRep.count; i++) {
            const p = pileRep.itemAt(i);
            if (p) p.leaveAll();
        }
        clearAfterLeave.ids = ids;
        clearAfterLeave.restart();
    }

    Timer {
        id: clearAfterLeave
        property var ids: []
        interval: Math.max(1, stacks.center.ms(300))
        onTriggered: stacks.center.removeMany(ids)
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
                    NumberAnimation { id: slide; duration: stacks.center.ms(240); easing.type: Easing.OutCubic }
                }
            }

            Keys.onEscapePressed: stacks.center.setHub(false)

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 14
                spacing: 10

                NotificationHeader {
                    Layout.fillWidth: true
                    spacing: 8
                    center: stacks.center
                    kaiki: stacks.kaiki
                    title: "Notifications"
                    onClearRequested: stacks.leaveAll()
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
                            id: pileRep
                            model: pileModel

                            // One pile per app.
                            Item {
                                id: pile
                                required property string app
                                required property bool gone
                                readonly property int count: cardModel.count
                                readonly property bool open: stacks.fanned[app] === true || count === 1
                                readonly property var first: { stacks.center.revision; return count > 0 ? stacks.center.find(cardModel.get(0).nid) : null; }
                                property string label: ""
                                onFirstChanged: if (first) label = first.appName

                                width: pilesCol.width
                                // Eases to its new height; folds to nothing when gone.
                                implicitHeight: gone ? 0 : body.implicitHeight
                                opacity: gone ? 0 : 1
                                clip: true
                                Behavior on implicitHeight { NumberAnimation { duration: stacks.center.ms(260); easing.type: Easing.OutCubic } }
                                Behavior on opacity { NumberAnimation { duration: stacks.center.ms(200) } }

                                ListModel {
                                    id: cardModel
                                }

                                function syncCards() {
                                    stacks.center.syncModel(cardModel, stacks.center.idsOf(app), "nid", nid => ({ nid: nid }));
                                }

                                // Clears the whole pile, not just the cards in view:
                                // a collapsed pile shows only its top card.
                                property bool leaving: false
                                function leaveAll() {
                                    const ids = stacks.center.idsOf(app);
                                    if (stacks.center.motion === "minimal") {
                                        stacks.center.removeMany(ids);
                                        return;
                                    }
                                    leaving = true;
                                    for (let i = 0; i < fanRep.count; i++) {
                                        const c = fanRep.itemAt(i);
                                        if (c) c.burn();
                                    }
                                    if (topCard.visible) topCard.burn();
                                    pileClear.ids = ids;
                                    pileClear.restart();
                                }

                                Timer {
                                    id: pileClear
                                    property var ids: []
                                    interval: Math.max(1, stacks.center.ms(260))
                                    onTriggered: {
                                        stacks.center.removeMany(ids);
                                        pile.leaving = false;
                                        topCard.reveal();
                                    }
                                }

                                Connections {
                                    target: stacks.center
                                    function onRevisionChanged() { pile.syncCards(); }
                                }

                                Component.onCompleted: syncCards()

                                Timer {
                                    running: pile.gone
                                    interval: Math.max(1, stacks.center.ms(280))
                                    onTriggered: stacks.center.dropGone(pileModel, pile.app)
                                }

                                Column {
                                    id: body
                                    width: parent.width
                                    spacing: 6

                                    RowLayout {
                                        width: parent.width
                                        spacing: 8
                                        Text {
                                            text: pile.label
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
                                                text: pile.count
                                                color: stacks.kaiki.fg1
                                                font.family: stacks.kaiki.fontUI
                                                font.pixelSize: 9
                                            }
                                        }
                                        Item { Layout.fillWidth: true }
                                        Text {
                                            visible: pile.count > 1 && pile.open
                                            text: "collapse"
                                            color: stacks.kaiki.accent1
                                            font.family: stacks.kaiki.fontUI
                                            font.pixelSize: 10
                                            MouseArea {
                                                anchors.fill: parent
                                                cursorShape: Qt.PointingHandCursor
                                                onClicked: stacks.setFanned(pile.app, false)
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
                                                onClicked: pile.leaveAll()
                                            }
                                        }
                                    }

                                    // Fanned out: every card in a list. They drop out of
                                    // the pile one after another, and the rest close up
                                    // when one goes.
                                    Column {
                                        id: fan
                                        visible: pile.open
                                        width: parent.width
                                        spacing: 6

                                        add: Transition {
                                            id: fanIn
                                            SequentialAnimation {
                                                PauseAnimation { duration: stacks.center.ms(40) * fanIn.ViewTransition.index }
                                                ParallelAnimation {
                                                    NumberAnimation { property: "opacity"; from: 0; to: 1; duration: stacks.center.ms(200) }
                                                    NumberAnimation { property: "y"; from: 0; duration: stacks.center.ms(280); easing.type: Easing.OutCubic }
                                                }
                                            }
                                        }
                                        move: Transition {
                                            NumberAnimation { properties: "y"; duration: stacks.center.ms(260); easing.type: Easing.OutCubic }
                                        }

                                        Repeater {
                                            id: fanRep
                                            model: pile.open ? cardModel : null
                                            NotificationCard {
                                                id: fanCard
                                                required property int nid
                                                // Outlives its removal for the slide out, and
                                                // follows a replacement (same id).
                                                property var held: null
                                                function refresh() {
                                                    const e = stacks.center.find(nid);
                                                    if (e) held = e;
                                                }
                                                Component.onCompleted: refresh()
                                                Connections {
                                                    target: stacks.center
                                                    function onRevisionChanged() { fanCard.refresh(); }
                                                }
                                                width: fan.width
                                                kaiki: stacks.kaiki
                                                center: stacks.center
                                                entry: held || stacks.center.blankEntry(nid, pile.app)
                                                fresh: false
                                                onBurned: stacks.center.remove(nid)
                                                onClicked: stacks.center.activate(nid)
                                            }
                                        }
                                    }

                                    // Stacked: the newest card, with up to two more
                                    // peeking out beneath it.
                                    Item {
                                        visible: !pile.open && pile.count > 0
                                        width: parent.width
                                        height: visible ? topCard.implicitHeight + Math.min(pile.count - 1, 2) * 7 : 0

                                        Repeater {
                                            model: pile.open ? 0 : Math.min(pile.count - 1, 2)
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
                                            entry: pile.first || stacks.center.blankEntry(-1, pile.app)
                                            fresh: false
                                            onBurned: {
                                                // Clearing the pile removes it with the rest.
                                                if (pile.leaving) return;
                                                const nid = entry.nid;
                                                stacks.center.remove(nid);
                                                // The next card takes the top.
                                                reveal();
                                            }
                                            onClicked: stacks.center.activate(entry.nid)
                                        }
                                    }

                                    Text {
                                        visible: !pile.open && pile.count > 1
                                        anchors.horizontalCenter: parent.horizontalCenter
                                        text: "+" + (pile.count - 1) + " more · click to fan out"
                                        color: stacks.kaiki.muted
                                        font.family: stacks.kaiki.fontUI
                                        font.pixelSize: 10
                                        MouseArea {
                                            anchors.fill: parent
                                            anchors.margins: -4
                                            cursorShape: Qt.PointingHandCursor
                                            onClicked: stacks.setFanned(pile.app, true)
                                        }
                                    }
                                }
                            }
                        }

                        Column {
                            visible: { stacks.center.revision; return stacks.center.history.length === 0; }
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
