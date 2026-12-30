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

    // Under the other layout this hub keeps no rows, so only one of the two
    // holds a view for every notification.
    readonly property bool current: center.layout === "stacks"
    readonly property bool shown: center.hubOpen && current
    onCurrentChanged: syncPiles()
    // Apps whose pile is fanned out.
    property var fanned: ({})

    // One row per app, newest first, kept in place by syncModel; a pile whose
    // last card went folds away and then removes itself.
    ListModel {
        id: pileModel
    }

    function syncPiles() {
        if (current) center.syncApps(pileModel);
        else if (!drawer.visible) pileModel.clear();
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
        id: drawer
        // It slides out with its rows. Later, since a window that starts to
        // slide is hidden for a moment first.
        onVisibleChanged: if (!visible) Qt.callLater(stacks.syncPiles)
        center: stacks.center
        kaiki: stacks.kaiki
        shown: stacks.shown
        title: "Notifications"
        onClearRequested: stacks.leaveAll()
        entryItem: ({ board: list, rules: rulesTab, system: systemTab })[stacks.center.tab]

        // Plain tabs: the piles, the rules and the system.
        Row {
            id: tabs
            anchors { top: parent.top; left: parent.left }
            spacing: 6
            Repeater {
                model: [{ tab: "board", label: "Notifications" }, { tab: "rules", label: "Rules" }, { tab: "system", label: stacks.center.problems ? "System · " + stacks.center.problems : "System" }]
                SettingButton {
                    required property var modelData
                    kaiki: stacks.kaiki
                    label: modelData.label
                    on: stacks.center.tab === modelData.tab
                    implicitHeight: 26
                    onClicked: stacks.center.tab = modelData.tab
                }
            }
        }

        NotificationSystem {
            id: systemTab
            visible: stacks.center.tab === "system"
            anchors { top: tabs.bottom; topMargin: 10; left: parent.left; right: parent.right; bottom: parent.bottom }
            center: stacks.center
            kaiki: stacks.kaiki
        }

        NotificationRules {
            id: rulesTab
            visible: stacks.center.tab === "rules"
            anchors { top: tabs.bottom; topMargin: 10; left: parent.left; right: parent.right; bottom: parent.bottom }
            center: stacks.center
            kaiki: stacks.kaiki
        }

        Flickable {
            id: list
            visible: stacks.center.tab === "board"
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
                        color: stacks.kaiki.noteColor
                        font.family: stacks.kaiki.fontUI
                        font.pixelSize: 11
                    }
                }
            }
        }
    }
}
