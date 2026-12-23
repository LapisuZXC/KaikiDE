import QtQuick
import QtQuick.Layouts

// One app's pile in the plain hub. Collapsed, it shows the newest card with
// the next ones peeking out underneath; fanned out, every card in a list.
// It keeps its cards in place, eases to its new height and folds away when
// its last card goes.
Item {
    id: pile

    required property var center
    required property var kaiki
    required property string app
    required property bool gone
    // The hub's model, which a pile that folded away leaves.
    required property ListModel owner
    // Fanned out by the user ("+N more"); a single card always is.
    property bool fanned: false

    signal fanRequested(bool on)

    readonly property int count: cardModel.count
    readonly property bool open: pile.fanned || count === 1
    readonly property var first: { pile.center.revision; return count > 0 ? pile.center.find(cardModel.get(0).nid) : null; }
    property string label: ""
    onFirstChanged: if (first) label = first.appName

    // Eases to its new height; folds to nothing when gone.
    implicitHeight: gone ? 0 : body.implicitHeight
    opacity: gone ? 0 : 1
    clip: true
    Behavior on implicitHeight { NumberAnimation { duration: pile.center.ms(260); easing.type: Easing.OutCubic } }
    Behavior on opacity { NumberAnimation { duration: pile.center.ms(200) } }

    ListModel {
        id: cardModel
    }

    function syncCards() {
        pile.center.syncModel(cardModel, pile.center.idsOf(app), "nid", nid => ({ nid: nid }));
    }

    // Clears the whole pile, not just the cards in view:
    // a collapsed pile shows only its top card.
    property bool leaving: false
    function leaveAll() {
        const ids = pile.center.idsOf(app);
        if (pile.center.motion === "minimal") {
            pile.center.removeMany(ids);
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
        interval: Math.max(1, pile.center.ms(260))
        onTriggered: {
            pile.center.removeMany(ids);
            pile.leaving = false;
            topCard.reveal();
        }
    }

    Connections {
        target: pile.center
        function onRevisionChanged() { pile.syncCards(); }
    }

    Component.onCompleted: syncCards()

    Timer {
        running: pile.gone
        interval: Math.max(1, pile.center.ms(280))
        onTriggered: pile.center.dropGone(pile.owner, pile.app)
    }

    Column {
        id: body
        width: parent.width
        spacing: 6

        RowLayout {
            width: parent.width
            spacing: 8
            Text {
                textFormat: Text.PlainText
                text: pile.label
                color: pile.kaiki.fg0
                font.family: pile.kaiki.fontUI
                font.pixelSize: 11
                font.bold: true
            }
            Rectangle {
                implicitWidth: cnt.implicitWidth + 10
                implicitHeight: 16
                radius: 8
                color: pile.kaiki.bg2
                Text {
                    id: cnt
                    anchors.centerIn: parent
                    text: pile.count
                    color: pile.kaiki.fg1
                    font.family: pile.kaiki.fontUI
                    font.pixelSize: 9
                }
            }
            Item { Layout.fillWidth: true }
            Text {
                visible: pile.count > 1 && pile.open
                text: "collapse"
                color: pile.kaiki.accent1
                font.family: pile.kaiki.fontUI
                font.pixelSize: 10
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: pile.fanRequested(false)
                }
            }
            Text {
                text: "clear"
                color: clearAppHover.containsMouse ? pile.kaiki.err : pile.kaiki.accent1
                font.family: pile.kaiki.fontUI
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
                    PauseAnimation { duration: pile.center.ms(40) * fanIn.ViewTransition.index }
                    ParallelAnimation {
                        NumberAnimation { property: "opacity"; from: 0; to: 1; duration: pile.center.ms(200) }
                        NumberAnimation { property: "y"; from: 0; duration: pile.center.ms(280); easing.type: Easing.OutCubic }
                    }
                }
            }
            move: Transition {
                NumberAnimation { properties: "y"; duration: pile.center.ms(260); easing.type: Easing.OutCubic }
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
                        const e = pile.center.find(nid);
                        if (e) held = e;
                    }
                    Component.onCompleted: refresh()
                    Connections {
                        target: pile.center
                        function onRevisionChanged() { fanCard.refresh(); }
                        function onKept(nids) { if (nids.includes(fanCard.nid)) fanCard.reveal(); }
                    }
                    width: fan.width
                    kaiki: pile.kaiki
                    center: pile.center
                    entry: held || pile.center.blankEntry(nid, pile.app)
                    fresh: false
                    onBurned: pile.center.remove(nid)
                    onClicked: pile.center.activate(nid)
                }
            }
        }

        // Stacked: the newest card, with up to two more
        // peeking out beneath it.
        Item {
            visible: !pile.open && pile.count > 0
            width: parent.width
            height: visible ? topCard.implicitHeight + Math.max(0, Math.min(pile.count - 1, 2)) * 7 : 0

            Repeater {
                model: pile.open ? 0 : Math.max(0, Math.min(pile.count - 1, 2))
                Rectangle {
                    required property int index
                    x: (index + 1) * 8
                    width: pile.width - (index + 1) * 16
                    y: topCard.implicitHeight - 20 + (index + 1) * 7
                    height: 20
                    radius: pile.kaiki.uiLayout === "glass" ? pile.kaiki.uiRadius : 2
                    // A shade lighter than the board and edged like a
                    // card, so the pile reads in dark themes too.
                    color: pile.kaiki.bg2
                    opacity: 1 - index * 0.35
                    border.width: 1
                    border.color: Qt.tint(pile.kaiki.borderIn, Qt.rgba(pile.kaiki.accent1.r, pile.kaiki.accent1.g, pile.kaiki.accent1.b, 0.3))
                }
            }

            NotificationCard {
                id: topCard
                width: pile.width
                kaiki: pile.kaiki
                center: pile.center
                entry: pile.first || pile.center.blankEntry(-1, pile.app)
                fresh: false
                onBurned: {
                    // Clearing the pile removes it with the rest.
                    if (pile.leaving) return;
                    const nid = entry.nid;
                    pile.center.remove(nid);
                    // The next card takes the top.
                    reveal();
                }
                onClicked: pile.center.activate(entry.nid)
            }
        }

        Text {
            visible: !pile.open && pile.count > 1
            anchors.horizontalCenter: parent.horizontalCenter
            text: "+" + (pile.count - 1) + " more · click to fan out"
            color: pile.kaiki.muted
            font.family: pile.kaiki.fontUI
            font.pixelSize: 10
            MouseArea {
                anchors.fill: parent
                anchors.margins: -4
                cursorShape: Qt.PointingHandCursor
                onClicked: pile.fanRequested(true)
            }
        }
    }

}
