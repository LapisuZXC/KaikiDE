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
        center.syncModel(ropeModel, center.appOrder(), "app",
            app => ({ app: app, gone: false }),
            (i, row) => { if (!row.gone) ropeModel.setProperty(i, "gone", true); });
        // An app that came back before its rope finished folding.
        for (let i = 0; i < ropeModel.count; i++) {
            const row = ropeModel.get(i);
            if (row.gone && center.appOrder().includes(row.app)) ropeModel.setProperty(i, "gone", false);
        }
    }

    Connections {
        target: hub.center
        function onRevisionChanged() { hub.syncRopes(); }
    }

    Component.onCompleted: syncRopes()

    // Clear all, with the fire: every talisman on the board burns, then the
    // history is emptied (also of anything the board did not show).
    function burnAll() {
        if (!shown || center.motion === "minimal") {
            center.clearAll();
            return;
        }
        for (let i = 0; i < ropeRep.count; i++) {
            const r = ropeRep.itemAt(i);
            if (r) r.burnAll();
        }
        clearAfterBurn.restart();
    }

    Timer {
        id: clearAfterBurn
        interval: Math.max(1, hub.center.ms(900))
        onTriggered: hub.center.clearAll()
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
            id: panel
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
                    NumberAnimation { id: slide; duration: 280; easing.type: Easing.OutCubic }
                }
            }

            Keys.onEscapePressed: hub.center.setHub(false)

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 14
                spacing: 10

                // Header: title, counts, Do Not Disturb, burn everything.
                RowLayout {
                    Layout.fillWidth: true
                    spacing: 10

                    ColumnLayout {
                        spacing: 1
                        Layout.fillWidth: true
                        Text {
                            text: "怪奇 · 御札"
                            color: hub.kaiki.fg0
                            font.family: hub.kaiki.fontCJK
                            font.pixelSize: 16
                            font.bold: true
                        }
                        Text {
                            text: { hub.center.revision; return hub.center.history.length + " in history · " + hub.center.unread + " unread"; }
                            color: hub.kaiki.muted
                            font.family: hub.kaiki.fontUI
                            font.pixelSize: 10
                        }
                    }

                    Rectangle {
                        implicitWidth: dndRow.implicitWidth + 16
                        implicitHeight: 26
                        radius: 13
                        color: hub.center.dnd ? hub.kaiki.accent1 : hub.kaiki.bg2
                        border.width: 1
                        border.color: hub.kaiki.borderIn
                        Row {
                            id: dndRow
                            anchors.centerIn: parent
                            spacing: 6
                            Text {
                                text: hub.center.dnd ? "󰂛" : "󰂚"
                                color: hub.center.dnd ? hub.kaiki.accent1Fg : hub.kaiki.fg1
                                font.family: hub.kaiki.fontUI
                                font.pixelSize: 12
                            }
                            Text {
                                text: "DND"
                                color: hub.center.dnd ? hub.kaiki.accent1Fg : hub.kaiki.fg1
                                font.family: hub.kaiki.fontUI
                                font.pixelSize: 11
                                font.bold: true
                            }
                        }
                        MouseArea {
                            anchors.fill: parent
                            cursorShape: Qt.PointingHandCursor
                            onClicked: {
                                hub.center.dnd = !hub.center.dnd;
                                hub.center.signalBar();
                            }
                        }
                    }

                    Rectangle {
                        implicitWidth: burnAllTxt.implicitWidth + 18
                        implicitHeight: 26
                        radius: Math.max(4, Math.min(hub.kaiki.uiRadius, 8))
                        opacity: hub.center.history.length > 0 ? 1 : 0.4
                        color: burnAllHover.containsMouse && hub.center.history.length > 0 ? hub.kaiki.err : hub.kaiki.bg2
                        border.width: 1
                        border.color: hub.kaiki.borderIn
                        Text {
                            id: burnAllTxt
                            anchors.centerIn: parent
                            text: "Clear all"
                            color: burnAllHover.containsMouse && hub.center.history.length > 0 ? hub.kaiki.accent1Fg : hub.kaiki.fg1
                            font.family: hub.kaiki.fontUI
                            font.pixelSize: 11
                            font.bold: true
                        }
                        MouseArea {
                            id: burnAllHover
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: hub.burnAll()
                        }
                    }

                    Rectangle {
                        width: 26; height: 26
                        radius: Math.max(4, Math.min(hub.kaiki.uiRadius, 8))
                        color: closeHover.containsMouse ? hub.kaiki.err : hub.kaiki.bg2
                        border.width: 1
                        border.color: hub.kaiki.borderIn
                        Text {
                            anchors.centerIn: parent
                            text: "✕"
                            color: closeHover.containsMouse ? hub.kaiki.accent1Fg : hub.kaiki.fg1
                            font.pixelSize: 12
                            font.bold: true
                        }
                        MouseArea {
                            id: closeHover
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: hub.center.setHub(false)
                        }
                    }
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
                                id: bubble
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
                                    running: hub.center.hubOpen
                                    NumberAnimation { from: ghost.parent.height - 124; to: ghost.parent.height - 130; duration: 2000; easing.type: Easing.InOutSine }
                                    NumberAnimation { from: ghost.parent.height - 130; to: ghost.parent.height - 124; duration: 2000; easing.type: Easing.InOutSine }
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
                                        onTriggered: {
                                            for (let i = 0; i < ropeModel.count; i++) {
                                                if (ropeModel.get(i).app === rope.app && ropeModel.get(i).gone) {
                                                    ropeModel.remove(i);
                                                    return;
                                                }
                                            }
                                        }
                                    }

                                    Canvas {
                                        id: cord
                                        x: -4; y: 8
                                        width: parent.width + 8; height: 5
                                        property color c: hub.kaiki.themeVariant === "light" ? "#9a8b6c" : hub.kaiki.accent2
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
                                                strokeColor: hub.kaiki.themeVariant === "light" ? Qt.rgba(0, 0, 0, 0.3) : "transparent"
                                                strokeWidth: 1
                                                fillColor: hub.kaiki.themeVariant === "light" ? "#ffffff" : hub.kaiki.fg0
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
                                                property var held: null
                                                Component.onCompleted: held = hub.center.find(nid)
                                                width: (slips.width - 14) / 2
                                                kaiki: hub.kaiki
                                                center: hub.center
                                                entry: held || ({ nid: nid, app: rope.app, appName: "", appIcon: "", kanji: "札", summary: "", body: "", image: "", urgency: "normal", time: new Date(), read: true, notif: null })
                                                // Only a talisman that arrives while the hub is open glitches in.
                                                fresh: hub.shown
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
