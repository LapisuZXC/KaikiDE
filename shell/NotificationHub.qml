import QtQuick
import QtQuick.Layouts
import Quickshell

// The notification hub (怪奇 · 御札): a drawer on the right where each app's
// notifications hang as talismans on its own rope. Burning a talisman dismisses
// it; "burn all" clears a rope. The side column keeps a nook for the future
// mascot, which already comments on the board.
Scope {
    id: hub

    required property var center
    required property var kaiki

    readonly property bool current: center.layout !== "stacks"
    readonly property bool shown: center.hubOpen && current
    // The rows are up: what comes now is new, and may glitch in.
    readonly property bool live: shown && !isFinite(room)
    onShownChanged: syncRopes()

    // One row per app, newest first, kept in place by syncModel: a rope that
    // stays keeps its talismans, and a rope whose last talisman burned is
    // marked gone, folds away and then removes itself.
    ListModel {
        id: ropeModel
    }

    // Rows exist only while the drawer shows them: a full history is 200
    // talismans, some 70 MB, and each of them would follow every change.
    function syncRopes() {
        if (shown || drawer.visible) {
            limits = shareRoom();
            center.syncApps(ropeModel);
        } else {
            ropeModel.clear();
            room = firstScreen;
        }
    }

    // Building 200 talismans at once would hold the shell up for 0.4 s. The
    // first screenful comes with the drawer, the rest below it in small steps
    // once the drawer stands still.
    readonly property int firstScreen: 20
    property real room: firstScreen
    onRoomChanged: syncRopes()
    // How many of its talismans each app may hang up by now.
    property var limits: ({})

    function shareRoom() {
        const out = {};
        let left = room;
        for (const app of center.appOrder()) {
            out[app] = Math.max(0, left);
            left -= center.idsOf(app).length;
        }
        return out;
    }

    Timer {
        running: hub.shown && isFinite(hub.room)
        repeat: true
        interval: hub.room === hub.firstScreen ? drawer.slideMs + 40 : 16
        onTriggered: hub.room = hub.room < hub.center.history.length ? hub.room + 4 : Infinity
    }

    Connections {
        target: hub.center
        function onRevisionChanged() { hub.syncRopes(); }
    }

    // Clear all, with the fire: every talisman on the board burns, then the
    // history is emptied (also of anything the board did not show).
    // Only what was there at the click goes: one arriving during the fire stays.
    function burnAll() {
        const ids = center.allIds();
        if (!shown || center.motion === "minimal") {
            center.removeMany(ids);
            return;
        }
        for (let i = 0; i < ropeRep.count; i++) {
            const r = ropeRep.itemAt(i);
            if (r) r.burnAll();
        }
        clearAfterBurn.ids = ids;
        clearAfterBurn.restart();
    }

    Timer {
        id: clearAfterBurn
        property var ids: []
        interval: Math.max(1, hub.center.ms(900))
        onTriggered: hub.center.removeMany(ids)
    }

    NotificationDrawer {
        id: drawer
        // It slides out with its rows. Later, since a window that starts to
        // slide is hidden for a moment first.
        onVisibleChanged: if (!visible) Qt.callLater(hub.syncRopes)
        center: hub.center
        kaiki: hub.kaiki
        shown: hub.shown
        maxWidth: 740
        slideMs: 280
        title: "怪奇 · 御札"
        titleFont: hub.kaiki.fontCJK
        titleSize: 16
        headerSpacing: 10
        onClearRequested: hub.burnAll()
        entryItem: ({ board: board, rules: rulesTab, system: systemTab })[hub.center.tab]

        RowLayout {
            anchors.fill: parent
            spacing: 12

            NotificationNook {
                Layout.preferredWidth: 128
                Layout.maximumWidth: 128
                Layout.fillWidth: false
                Layout.fillHeight: true
                center: hub.center
                kaiki: hub.kaiki
                live: hub.shown
            }

            NotificationSystem {
                id: systemTab
                visible: hub.center.tab === "system"
                Layout.fillWidth: true
                Layout.preferredWidth: 400
                Layout.fillHeight: true
                center: hub.center
                kaiki: hub.kaiki
            }

            NotificationRules {
                id: rulesTab
                visible: hub.center.tab === "rules"
                Layout.fillWidth: true
                Layout.preferredWidth: 400
                Layout.fillHeight: true
                center: hub.center
                kaiki: hub.kaiki
            }

            // The board.
            Flickable {
                id: board
                visible: hub.center.tab === "board"
                Layout.fillWidth: true
                Layout.preferredWidth: 400
                Layout.fillHeight: true
                contentHeight: ropesCol.implicitHeight + 20
                clip: true
                boundsBehavior: Flickable.StopAtBounds

                Column {
                    id: ropesCol
                    width: board.width - 6
                    spacing: 6

                    Repeater {
                        id: ropeRep
                        model: ropeModel

                        // One rope per app.
                        NotificationRope {
                            width: ropesCol.width
                            center: hub.center
                            kaiki: hub.kaiki
                            owner: ropeModel
                            limit: hub.limits[app] || 0
                            live: hub.live
                        }
                    }
                    // Nothing on the board.
                    Column {
                        visible: { hub.center.revision; return hub.center.history.length === 0; }
                        width: ropesCol.width
                        topPadding: 80
                        spacing: 6
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: "静"
                            color: hub.kaiki.muted
                            font.family: hub.kaiki.fontCJK
                            font.pixelSize: 40
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: "The board is clean. Nothing haunts you."
                            color: hub.kaiki.noteColor
                            font.family: hub.kaiki.fontUI
                            font.pixelSize: 11
                        }
                    }
                }
            }
        }
    }
}
