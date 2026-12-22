import QtQuick
import Quickshell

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

    NotificationDrawer {
        center: stacks.center
        kaiki: stacks.kaiki
        shown: stacks.shown
        title: "Notifications"
        onClearRequested: stacks.leaveAll()

        // Two plain tabs: the piles and the rules.
        Row {
            id: tabs
            anchors { top: parent.top; left: parent.left }
            spacing: 6
            Repeater {
                model: [{ tab: "board", label: "Notifications" }, { tab: "rules", label: "Rules" }]
                Rectangle {
                    id: tabChip
                    required property var modelData
                    readonly property bool current: stacks.center.tab === modelData.tab
                    implicitWidth: tabText.implicitWidth + 18
                    implicitHeight: 24
                    radius: 12
                    color: tabChip.current ? stacks.kaiki.accent1 : stacks.kaiki.bg2
                    border.width: 1
                    border.color: stacks.kaiki.borderIn
                    Text {
                        id: tabText
                        anchors.centerIn: parent
                        text: tabChip.modelData.label
                        color: tabChip.current ? stacks.kaiki.accent1Fg : stacks.kaiki.fg1
                        font.family: stacks.kaiki.fontUI
                        font.pixelSize: 11
                    }
                    MouseArea {
                        anchors.fill: parent
                        cursorShape: Qt.PointingHandCursor
                        onClicked: stacks.center.tab = tabChip.modelData.tab
                    }
                }
            }
        }

        NotificationRules {
            visible: stacks.center.tab === "rules"
            anchors { top: tabs.bottom; topMargin: 10; left: parent.left; right: parent.right; bottom: parent.bottom }
            center: stacks.center
            kaiki: stacks.kaiki
        }

        Flickable {
            id: list
            visible: stacks.center.tab !== "rules"
            anchors { top: tabs.bottom; topMargin: 10; left: parent.left; right: parent.right; bottom: parent.bottom }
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
                    NotificationPile {
                        width: pilesCol.width
                        center: stacks.center
                        kaiki: stacks.kaiki
                        owner: pileModel
                        fanned: stacks.fanned[app] === true
                        onFanRequested: on => stacks.setFanned(app, on)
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
