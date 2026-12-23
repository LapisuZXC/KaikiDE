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

    // Under the other layout this hub keeps no rows, so only one of the two
    // holds a view for every notification.
    readonly property bool current: center.layout !== "stacks"
    readonly property bool shown: center.hubOpen && current
    onCurrentChanged: syncRopes()

    // One row per app, newest first, kept in place by syncModel: a rope that
    // stays keeps its talismans, and a rope whose last talisman burned is
    // marked gone, folds away and then removes itself.
    ListModel {
        id: ropeModel
    }

    function syncRopes() {
        if (current) center.syncApps(ropeModel);
        else if (!drawer.visible) ropeModel.clear();
    }

    Connections {
        target: hub.center
        function onRevisionChanged() { hub.syncRopes(); }
    }

    Component.onCompleted: syncRopes()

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
                visible: hub.center.tab === "system"
                Layout.fillWidth: true
                Layout.preferredWidth: 400
                Layout.fillHeight: true
                center: hub.center
                kaiki: hub.kaiki
            }

            NotificationRules {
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
                            live: hub.shown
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
                            color: hub.kaiki.muted
                            font.family: hub.kaiki.fontUI
                            font.pixelSize: 11
                        }
                    }
                }
            }
        }
    }
}
