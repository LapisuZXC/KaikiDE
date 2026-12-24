import QtQuick
import QtQuick.Layouts
import QtQuick.Shapes

// One app's rope on the talisman board: a twisted cord with shide streamers,
// the app's name and count, and its talismans hung below. It keeps its
// talismans in place like the board keeps its ropes, eases to its new height
// when one comes or goes, and folds away when the last one goes.
Item {
    id: rope

    required property var center
    required property var kaiki
    required property string app
    required property bool gone
    required property int index
    // The board's model, which a rope that folded away leaves.
    required property ListModel owner
    // Whether the hub is on screen: new talismans glitch in, seals pulse.
    property bool live: false
    // How many talismans may hang here by now, see the hub's room.
    property real limit: Infinity
    onLimitChanged: syncSlips()

    readonly property var first: { rope.center.revision; return slipModel.count > 0 ? rope.center.find(slipModel.get(0).nid) : null; }
    property string label: ""
    // The rope eases to its new height when a talisman
    // comes or goes, and folds to nothing when it is gone.
    readonly property real fullHeight: ropeHead.y + ropeHead.implicitHeight + 10 + slips.implicitHeight + 12
    implicitHeight: gone ? 0 : fullHeight
    opacity: gone ? 0 : 1
    // Nothing hangs here yet while the board fills.
    visible: gone || limit > 0
    clip: gone
    Behavior on implicitHeight { NumberAnimation { duration: rope.center.ms(280); easing.type: Easing.OutCubic } }
    Behavior on opacity { NumberAnimation { duration: rope.center.ms(220) } }
    onFirstChanged: if (first) label = first.kanji + " " + first.appName

    // Its talismans, kept in place like the ropes.
    ListModel {
        id: slipModel
    }

    function syncSlips() {
        rope.center.syncModel(slipModel, rope.center.idsOf(app).slice(0, limit), "nid", nid => ({ nid: nid }));
    }

    function burnAll() {
        for (let i = 0; i < slipRep.count; i++) {
            const s = slipRep.itemAt(i);
            if (s) s.burn();
        }
    }

    Connections {
        target: rope.center
        function onRevisionChanged() { rope.syncSlips(); }
    }

    Component.onCompleted: syncSlips()

    // Folded away: leave the model.
    Timer {
        running: rope.gone
        interval: Math.max(1, rope.center.ms(300))
        onTriggered: rope.center.dropGone(rope.owner, rope.app)
    }

    Canvas {
        x: -4; y: 8
        width: parent.width + 8; height: 5
        // A light theme gets a straw rope, mixed from its own palette.
        property color c: rope.kaiki.themeVariant === "light" ? Qt.tint(rope.kaiki.borderIn, Qt.rgba(rope.kaiki.warn.r, rope.kaiki.warn.g, rope.kaiki.warn.b, 0.35)) : rope.kaiki.accent2
        onCChanged: requestPaint()
        onWidthChanged: requestPaint()
        onPaint: {
            const ctx = getContext("2d");
            ctx.clearRect(0, 0, width, height);
            ctx.globalAlpha = 0.75;
            ctx.fillStyle = Qt.rgba(c.r, c.g, c.b, 0.45);
            ctx.fillRect(0, 0, width, height);
            ctx.fillStyle = c;
            for (let x = -10; x < width + 10; x += 9) {
                ctx.beginPath();
                ctx.moveTo(x, height);
                ctx.lineTo(x + 5, height);
                ctx.lineTo(x + 7.3, 0);
                ctx.lineTo(x + 2.3, 0);
                ctx.closePath();
                ctx.fill();
            }
        }
    }

    // Shide: the zigzag paper streamers hung from the rope.
    Repeater {
        model: [0.08, 0.52, 0.92]
        Shape {
            required property real modelData
            x: rope.width * modelData
            y: 12
            width: 10; height: 16
            opacity: rope.kaiki.themeVariant === "light" ? 0.95 : 0.55
            ShapePath {
                // White paper needs an edge on a light board.
                strokeColor: rope.kaiki.themeVariant === "light" ? Qt.rgba(rope.kaiki.fg0.r, rope.kaiki.fg0.g, rope.kaiki.fg0.b, 0.3) : "transparent"
                strokeWidth: 1
                fillColor: rope.kaiki.themeVariant === "light" ? rope.kaiki.accent1Fg : rope.kaiki.fg0
                PathPolyline {
                    path: [Qt.point(0, 0), Qt.point(10, 0), Qt.point(10, 4.8), Qt.point(4, 4.8), Qt.point(4, 9.6), Qt.point(10, 9.6), Qt.point(10, 16), Qt.point(0, 16), Qt.point(0, 11.2), Qt.point(6, 11.2), Qt.point(6, 6.4), Qt.point(0, 6.4), Qt.point(0, 0)]
                }
            }
        }
    }

    RowLayout {
        id: ropeHead
        y: 32
        width: parent.width
        spacing: 8
        Text {
            textFormat: Text.PlainText
            text: rope.label
            color: rope.kaiki.fg0
            font.family: rope.kaiki.fontCJK
            font.pixelSize: 11
            font.bold: true
        }
        Rectangle {
            implicitWidth: cnt.implicitWidth + 10
            implicitHeight: 16
            radius: 8
            color: rope.kaiki.bg2
            Text {
                id: cnt
                anchors.centerIn: parent
                text: { rope.center.revision; return rope.center.idsOf(rope.app).length; }
                color: rope.kaiki.fg1
                font.family: rope.kaiki.fontUI
                font.pixelSize: 9
            }
        }
        Item { Layout.fillWidth: true }
        Text {
            text: "burn all"
            color: burnRopeHover.containsMouse ? rope.kaiki.err : rope.kaiki.accent1
            font.family: rope.kaiki.fontUI
            font.pixelSize: 10
            MouseArea {
                id: burnRopeHover
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: rope.burnAll()
            }
        }
    }

    Flow {
        id: slips
        y: ropeHead.y + ropeHead.implicitHeight + 10
        width: parent.width
        spacing: 14

        // The talismans left behind slide into the gap.
        move: Transition {
            NumberAnimation { properties: "x,y"; duration: rope.center.ms(320); easing.type: Easing.OutCubic }
        }

        Repeater {
            id: slipRep
            model: slipModel

            Talisman {
                id: slipItem
                required property int nid
                required property int index
                // The entry outlives its removal from the history
                // long enough for the burn, and follows a
                // replacement (same id) while it is there.
                property var held: null
                function refresh() {
                    const e = rope.center.find(nid);
                    if (e) held = e;
                }
                Component.onCompleted: refresh()
                Connections {
                    target: rope.center
                    function onRevisionChanged() { slipItem.refresh(); }
                    function onKept(nids) { if (nids.includes(slipItem.nid)) slipItem.reveal(); }
                }
                width: (slips.width - 14) / 2
                kaiki: rope.kaiki
                center: rope.center
                entry: held || rope.center.blankEntry(nid, rope.app)
                // Only a talisman that arrives while the hub is open glitches in.
                fresh: rope.live
                live: rope.live
                tilt: rope.kaiki.themeVariant === "light" ? 0 : (((rope.index + index) % 3) - 1) * 0.9
                onBurned: rope.center.remove(nid)
                onClicked: rope.center.activate(nid)
            }
        }
    }

}
