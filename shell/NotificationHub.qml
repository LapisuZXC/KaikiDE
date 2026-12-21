import QtQuick
import QtQuick.Layouts
import QtQuick.Shapes
import Quickshell
import Quickshell.Wayland

// The notification hub (怪奇 · 御札): a drawer on the right where each app's
// notifications hang as talismans on its own rope. Burning a talisman dismisses
// it; "burn all" clears a rope. The side column keeps a nook for the future
// mascot, which already comments on the board.
Scope {
    id: hub

    required property var center
    required property var kaiki

    readonly property bool shown: center.hubOpen && center.layout !== "stacks"

    // One row per app, newest first, kept in place by syncModel: a rope that
    // stays keeps its talismans, and a rope whose last talisman burned is
    // marked gone, folds away and then removes itself.
    ListModel {
        id: ropeModel
    }

    function syncRopes() {
        center.syncApps(ropeModel);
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

    function mascotLine() {
        const crit = center.history.filter(e => e.urgency === "critical" && !e.read).length;
        const u = center.unread;
        if (center.dnd) return "Shh… the spirits wait (DND).";
        if (crit) return crit + " cursed one" + (crit > 1 ? "s" : "") + ". Look!";
        if (u) return u + " new omen" + (u > 1 ? "s" : "") + " on the board.";
        return "Quiet night. Nothing stirs.";
    }

    PanelWindow {
        id: win

        visible: hub.shown || slide.running
        color: "transparent"
        anchors { top: true; right: true; bottom: true }
        margins { top: 8; right: 10; bottom: 10 }
        implicitWidth: Math.min(740, (screen ? screen.width : 1280) - 40)
        exclusionMode: ExclusionMode.Normal
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "kaiki-notification-hub"
        WlrLayershell.keyboardFocus: hub.shown ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

        Rectangle {
            width: parent.width
            height: parent.height
            radius: hub.kaiki.uiRadius
            color: hub.kaiki.bg0
            border.width: hub.kaiki.uiBorderWidth
            border.color: Qt.tint(hub.kaiki.borderIn, Qt.rgba(hub.kaiki.accent1.r, hub.kaiki.accent1.g, hub.kaiki.accent1.b, 0.35))
            clip: true
            focus: hub.shown

            // Slide in from the right edge.
            transform: Translate {
                x: hub.shown ? 0 : win.implicitWidth + 20
                Behavior on x {
                    NumberAnimation { id: slide; duration: hub.center.ms(280); easing.type: Easing.OutCubic }
                }
            }

            Keys.onEscapePressed: hub.center.setHub(false)

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 14
                spacing: 10

                // Header: title, counts, Do Not Disturb, burn everything.
                NotificationHeader {
                    Layout.fillWidth: true
                    spacing: 10
                    center: hub.center
                    kaiki: hub.kaiki
                    title: "怪奇 · 御札"
                    titleFont: hub.kaiki.fontCJK
                    titleSize: 16
                    onClearRequested: hub.burnAll()
                }

                Rectangle {
                    Layout.fillWidth: true
                    height: 1
                    color: hub.kaiki.borderIn
                }

                RowLayout {
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    spacing: 12

                    // Side column: the tabs as ema plaques, then the mascot nook.
                    ColumnLayout {
                        Layout.preferredWidth: 128
                        Layout.maximumWidth: 128
                        Layout.fillWidth: false
                        Layout.fillHeight: true
                        spacing: 8

                        Rectangle {
                            Layout.fillWidth: true
                            implicitHeight: 52
                            radius: Math.max(3, hub.kaiki.uiRadius * 0.5)
                            color: hub.kaiki.bg1
                            border.width: 1
                            border.color: hub.kaiki.accent1
                            RowLayout {
                                anchors.fill: parent
                                anchors.margins: 8
                                spacing: 8
                                Text {
                                    text: "札"
                                    color: hub.kaiki.accent1
                                    font.family: hub.kaiki.fontCJK
                                    font.pixelSize: 20
                                    font.bold: true
                                }
                                ColumnLayout {
                                    spacing: 0
                                    Text {
                                        text: "Talismans"
                                        color: hub.kaiki.fg0
                                        font.family: hub.kaiki.fontUI
                                        font.pixelSize: 11
                                    }
                                    Text {
                                        text: { hub.center.revision; return hub.center.history.length; }
                                        color: hub.kaiki.muted
                                        font.family: hub.kaiki.fontUI
                                        font.pixelSize: 10
                                    }
                                }
                            }
                        }

                        Item { Layout.fillHeight: true }

                        // Reserved for the mascot sprite (128×160); a dashed
                        // ghost stands in and already speaks.
                        Rectangle {
                            Layout.fillWidth: true
                            implicitHeight: 210
                            radius: Math.max(4, hub.kaiki.uiRadius * 0.6 + 4)
                            color: "transparent"
                            border.width: 1
                            border.color: Qt.tint(hub.kaiki.borderIn, Qt.rgba(hub.kaiki.accent1.r, hub.kaiki.accent1.g, hub.kaiki.accent1.b, 0.4))

                            Rectangle {
                                anchors { top: parent.top; left: parent.left; right: parent.right; margins: 8 }
                                implicitHeight: bubbleTxt.implicitHeight + 10
                                radius: 10
                                color: hub.kaiki.bg1
                                border.width: 1
                                border.color: hub.kaiki.borderIn
                                Text {
                                    id: bubbleTxt
                                    anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter; margins: 6 }
                                    text: { hub.center.revision; hub.center.dnd; return hub.mascotLine(); }
                                    color: hub.kaiki.fg0
                                    font.family: hub.kaiki.fontUI
                                    font.pixelSize: 10
                                    wrapMode: Text.Wrap
                                    horizontalAlignment: Text.AlignHCenter
                                }
                            }

                            Shape {
                                id: ghost
                                width: 84; height: 98
                                anchors.horizontalCenter: parent.horizontalCenter
                                y: parent.height - height - 26
                                opacity: 0.55
                                preferredRendererType: Shape.CurveRenderer

                                SequentialAnimation on y {
                                    loops: Animation.Infinite
                                    // Only while this drawer is the one on screen.
                                    running: hub.shown && hub.center.motion !== "minimal"
                                    NumberAnimation { from: ghost.parent.height - 124; to: ghost.parent.height - 130; duration: hub.center.ms(2000); easing.type: Easing.InOutSine }
                                    NumberAnimation { from: ghost.parent.height - 130; to: ghost.parent.height - 124; duration: hub.center.ms(2000); easing.type: Easing.InOutSine }
                                }

                                ShapePath {
                                    strokeColor: hub.kaiki.accent1
                                    strokeWidth: 2
                                    strokeStyle: ShapePath.DashLine
                                    dashPattern: [2.5, 2]
                                    fillColor: "transparent"
                                    capStyle: ShapePath.RoundCap
                                    scale: Qt.size(0.7, 0.7)
                                    PathSvg { path: "M22 128V60a38 38 0 0 1 76 0v68l-12-10-13 10-13-10-13 10-13-10z" }
                                }
                                ShapePath {
                                    strokeColor: "transparent"
                                    fillColor: hub.kaiki.accent1
                                    scale: Qt.size(0.7, 0.7)
                                    PathSvg { path: "M41 62a5 5 0 1 0 10 0a5 5 0 1 0 -10 0M69 62a5 5 0 1 0 10 0a5 5 0 1 0 -10 0" }
                                }
                                ShapePath {
                                    strokeColor: hub.kaiki.accent1
                                    strokeWidth: 2
                                    fillColor: "transparent"
                                    capStyle: ShapePath.RoundCap
                                    scale: Qt.size(0.7, 0.7)
                                    PathSvg { path: "M50 82q10 7 20 0" }
                                }
                            }

                            Text {
                                anchors { bottom: parent.bottom; horizontalCenter: parent.horizontalCenter; bottomMargin: 6 }
                                text: "mascot spot"
                                color: hub.kaiki.muted
                                font.family: hub.kaiki.fontUI
                                font.pixelSize: 9
                            }
                        }
                    }

                    // The board.
                    Flickable {
                        id: board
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
                                Item {
                                    id: rope
                                    required property string app
                                    required property bool gone
                                    required property int index
                                    readonly property var first: { hub.center.revision; return slipModel.count > 0 ? hub.center.find(slipModel.get(0).nid) : null; }
                                    property string label: ""
                                    width: ropesCol.width
                                    // The rope eases to its new height when a talisman
                                    // comes or goes, and folds to nothing when it is gone.
                                    readonly property real fullHeight: ropeHead.y + ropeHead.implicitHeight + 10 + slips.implicitHeight + 12
                                    implicitHeight: gone ? 0 : fullHeight
                                    opacity: gone ? 0 : 1
                                    clip: gone
                                    Behavior on implicitHeight { NumberAnimation { duration: hub.center.ms(280); easing.type: Easing.OutCubic } }
                                    Behavior on opacity { NumberAnimation { duration: hub.center.ms(220) } }
                                    onFirstChanged: if (first) label = first.kanji + " " + first.appName

                                    // Its talismans, kept in place like the ropes.
                                    ListModel {
                                        id: slipModel
                                    }

                                    function syncSlips() {
                                        hub.center.syncModel(slipModel, hub.center.idsOf(app), "nid", nid => ({ nid: nid }));
                                    }

                                    function burnAll() {
                                        for (let i = 0; i < slipRep.count; i++) {
                                            const s = slipRep.itemAt(i);
                                            if (s) s.burn();
                                        }
                                    }

                                    Connections {
                                        target: hub.center
                                        function onRevisionChanged() { rope.syncSlips(); }
                                    }

                                    Component.onCompleted: syncSlips()

                                    // Folded away: leave the model.
                                    Timer {
                                        running: rope.gone
                                        interval: Math.max(1, hub.center.ms(300))
                                        onTriggered: hub.center.dropGone(ropeModel, rope.app)
                                    }

                                    Canvas {
                                        x: -4; y: 8
                                        width: parent.width + 8; height: 5
                                        // A light theme gets a straw rope, mixed from its own palette.
                                        property color c: hub.kaiki.themeVariant === "light" ? Qt.tint(hub.kaiki.borderIn, Qt.rgba(hub.kaiki.warn.r, hub.kaiki.warn.g, hub.kaiki.warn.b, 0.35)) : hub.kaiki.accent2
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
                                            opacity: hub.kaiki.themeVariant === "light" ? 0.95 : 0.55
                                            ShapePath {
                                                // White paper needs an edge on a light board.
                                                strokeColor: hub.kaiki.themeVariant === "light" ? Qt.rgba(hub.kaiki.fg0.r, hub.kaiki.fg0.g, hub.kaiki.fg0.b, 0.3) : "transparent"
                                                strokeWidth: 1
                                                fillColor: hub.kaiki.themeVariant === "light" ? hub.kaiki.accent1Fg : hub.kaiki.fg0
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
                                            text: rope.label
                                            color: hub.kaiki.fg0
                                            font.family: hub.kaiki.fontCJK
                                            font.pixelSize: 11
                                            font.bold: true
                                        }
                                        Rectangle {
                                            implicitWidth: cnt.implicitWidth + 10
                                            implicitHeight: 16
                                            radius: 8
                                            color: hub.kaiki.bg2
                                            Text {
                                                id: cnt
                                                anchors.centerIn: parent
                                                text: slipModel.count
                                                color: hub.kaiki.fg1
                                                font.family: hub.kaiki.fontUI
                                                font.pixelSize: 9
                                            }
                                        }
                                        Item { Layout.fillWidth: true }
                                        Text {
                                            text: "burn all"
                                            color: burnRopeHover.containsMouse ? hub.kaiki.err : hub.kaiki.accent1
                                            font.family: hub.kaiki.fontUI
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
                                            NumberAnimation { properties: "x,y"; duration: hub.center.ms(320); easing.type: Easing.OutCubic }
                                        }

                                        Repeater {
                                            id: slipRep
                                            model: slipModel

                                            Talisman {
                                                id: slipItem
                                                required property int nid
                                                required property int index
                                                // The entry object outlives its removal from the
                                                // history long enough for the burn to finish.
                                                // The entry outlives its removal from the history
                                                // long enough for the burn, and follows a
                                                // replacement (same id) while it is there.
                                                property var held: null
                                                function refresh() {
                                                    const e = hub.center.find(nid);
                                                    if (e) held = e;
                                                }
                                                Component.onCompleted: refresh()
                                                Connections {
                                                    target: hub.center
                                                    function onRevisionChanged() { slipItem.refresh(); }
                                                }
                                                width: (slips.width - 14) / 2
                                                kaiki: hub.kaiki
                                                center: hub.center
                                                entry: held || hub.center.blankEntry(nid, rope.app)
                                                // Only a talisman that arrives while the hub is open glitches in.
                                                fresh: hub.shown
                                                live: hub.shown
                                                tilt: hub.kaiki.themeVariant === "light" ? 0 : (((rope.index + index) % 3) - 1) * 0.9
                                                onBurned: hub.center.remove(nid)
                                                onClicked: hub.center.activate(nid)
                                            }
                                        }
                                    }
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
    }
}
