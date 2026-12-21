import QtQuick
import QtQuick.Effects

// One notification as an ofuda talisman: a paper slip pinned to its app's rope,
// with the app's kanji down the side strip and an urgency seal. It glitches in
// and burns away; with `ink` (light themes, reduced motion) it bleeds in and
// out like ink instead.
Item {
    id: slip

    required property var kaiki
    required property var center
    required property var entry
    // A popup is compact and has no reply box; the hub's talisman expands.
    property bool popup: false
    property real tilt: 0
    property bool fresh: true
    // False while the slip's window is off screen, so its idle animation does
    // not keep ticking there (an Item in a hidden window still counts as visible).
    property bool live: true

    signal burned()
    signal clicked()

    readonly property bool critical: entry.urgency === "critical"
    // entry is a plain object: read it through the revision to follow changes.
    readonly property bool unread: { center.revision; return !entry.read; }
    readonly property bool light: kaiki.themeVariant === "light"
    readonly property color paperTop: light ? Qt.lighter(kaiki.bg0, 1.06) : kaiki.bg2
    readonly property color paperBottom: kaiki.bg1
    readonly property color edge: critical ? Qt.tint(kaiki.borderIn, Qt.rgba(kaiki.err.r, kaiki.err.g, kaiki.err.b, 0.6)) : kaiki.borderIn
    readonly property string seal: critical ? "急" : (entry.urgency === "low" ? "微" : "常")

    implicitWidth: 300
    implicitHeight: card.implicitHeight + 10

    // Glitch state: the visible band of the slip, a sideways jolt and the
    // chromatic ghosts behind it.
    property real cropTop: 0
    property real cropBottom: 0
    property real jolt: 0
    property bool ghosts: false
    // Burn state.
    property real scorch: 0
    property real lift: 0
    property bool burning: false
    // Swipe state: how far the slip has been dragged left.
    property real swipe: 0
    opacity: 1 + Math.max(-0.7, swipe / Math.max(1, width))

    function burn() {
        if (burning) return;
        burning = true;
        if (center.ink) inkOut.start();
        else fire.start();
    }

    Component.onCompleted: {
        if (!fresh || center.motion === "minimal") return;
        if (center.ink) inkIn.start();
        else glitch.start();
    }

    // The keyframes of the prototype's glitch: [time %, top %, bottom %, jolt px, ghosts].
    readonly property var glitchFrames: [
        [0, 0, 100, 0, false], [8, 12, 62, -7, true], [18, 58, 14, 6, true],
        [28, 0, 40, -3, true], [40, 34, 30, 4, false], [52, 0, 0, 0, false]
    ]
    property int frame: 0

    Timer {
        id: glitch
        interval: Math.max(1, slip.center.ms(75))
        repeat: true
        onTriggered: {
            if (slip.frame >= slip.glitchFrames.length) {
                stop();
                slip.frame = 0;
                flicker.start();
                return;
            }
            const f = slip.glitchFrames[slip.frame];
            slip.cropTop = f[1] / 100;
            slip.cropBottom = f[2] / 100;
            slip.jolt = f[3];
            slip.ghosts = f[4];
            slip.frame++;
        }
        function start() {
            slip.frame = 0;
            slip.cropBottom = 1;
            running = true;
        }
    }

    SequentialAnimation {
        id: flicker
        PropertyAction { target: body; property: "opacity"; value: 0.6 }
        PauseAnimation { duration: slip.center.ms(90) }
        PropertyAction { target: body; property: "opacity"; value: 1 }
    }

    ParallelAnimation {
        id: fire
        NumberAnimation { target: slip; property: "scorch"; from: 0; to: 1; duration: slip.center.ms(160); easing.type: Easing.InQuad }
        SequentialAnimation {
            PauseAnimation { duration: slip.center.ms(120) }
            ParallelAnimation {
                NumberAnimation { target: slip; property: "cropBottom"; to: 1; duration: slip.center.ms(530); easing.type: Easing.InQuad }
                NumberAnimation { target: slip; property: "lift"; to: -14; duration: slip.center.ms(530); easing.type: Easing.InQuad }
                NumberAnimation { target: body; property: "rotation"; to: slip.tilt - 4; duration: slip.center.ms(530); easing.type: Easing.InQuad }
                NumberAnimation { target: body; property: "opacity"; to: 0; duration: slip.center.ms(530); easing.type: Easing.InQuad }
            }
        }
        onFinished: slip.burned()
    }

    ParallelAnimation {
        id: inkIn
        NumberAnimation { target: body; property: "opacity"; from: 0; to: 1; duration: slip.center.ms(700); easing.type: Easing.OutCubic }
        NumberAnimation { target: inkState; property: "blur"; from: 1; to: 0; duration: slip.center.ms(700); easing.type: Easing.OutCubic }
    }

    ParallelAnimation {
        id: inkOut
        NumberAnimation { target: body; property: "opacity"; to: 0; duration: slip.center.ms(450); easing.type: Easing.InCubic }
        NumberAnimation { target: inkState; property: "blur"; to: 1; duration: slip.center.ms(450); easing.type: Easing.InCubic }
        onFinished: slip.burned()
    }

    Item {
        id: body
        width: parent.width
        height: card.implicitHeight
        y: 10 + slip.lift
        x: slip.jolt + slip.swipe
        rotation: slip.tilt + slip.swipe / 40
        transformOrigin: Item.Top

        // Swipe left to dismiss: past a third of the width, or a quick flick,
        // the slip flies off and burns; short of that it springs back. A drag
        // that starts on the body text selects text instead.
        DragHandler {
            target: null
            xAxis.enabled: true
            yAxis.enabled: false
            enabled: !slip.burning
            onTranslationChanged: {
                if (active) slip.swipe = Math.min(12, translation.x);
            }
            onActiveChanged: {
                if (active) return;
                if (slip.swipe < -slip.width / 3 || centroid.velocity.x < -900) {
                    flyOff.start();
                    slip.burn();
                } else {
                    springBack.start();
                }
            }
        }

        NumberAnimation { id: springBack; target: slip; property: "swipe"; to: 0; duration: slip.center.ms(260); easing.type: Easing.OutBack }
        NumberAnimation { id: flyOff; target: slip; property: "swipe"; to: -slip.width * 1.1; duration: slip.center.ms(320); easing.type: Easing.OutCubic }

        layer.enabled: inkState.blur > 0
        layer.effect: MultiEffect {
            blurEnabled: true
            blurMax: 24
            blur: inkState.blur
        }

        QtObject {
            id: inkState
            property real blur: 0
        }

        // Chromatic ghosts while the glitch tears the slip.
        Rectangle {
            visible: slip.ghosts
            x: 3; y: viewport.y; width: parent.width; height: viewport.height
            color: "transparent"
            border.width: 2
            border.color: Qt.rgba(slip.kaiki.err.r, slip.kaiki.err.g, slip.kaiki.err.b, 0.8)
        }
        Rectangle {
            visible: slip.ghosts
            x: -3; y: viewport.y; width: parent.width; height: viewport.height
            color: "transparent"
            border.width: 2
            border.color: Qt.rgba(slip.kaiki.accent1.r, slip.kaiki.accent1.g, slip.kaiki.accent1.b, 0.8)
        }

        // The visible band: the glitch and the burn crop the slip from the top
        // and the bottom.
        Item {
            id: viewport
            clip: true
            y: card.implicitHeight * slip.cropTop
            width: parent.width
            height: Math.max(0, card.implicitHeight * (1 - slip.cropTop - slip.cropBottom))

            Rectangle {
                id: card
                y: -viewport.y
                width: viewport.width
                implicitHeight: Math.max(slip.popup ? 92 : 112, content.implicitHeight + 20)
                height: implicitHeight
                radius: Math.max(2, slip.kaiki.uiRadius * 0.25)
                border.width: 1
                border.color: slip.edge
                gradient: Gradient {
                    GradientStop { position: 0; color: slip.paperTop }
                    GradientStop { position: 1; color: slip.paperBottom }
                }

                // Fire: the paper browns before it goes.
                Rectangle {
                    anchors.fill: parent
                    radius: parent.radius
                    color: slip.kaiki.warn
                    opacity: slip.scorch * 0.55
                }

                // Side strip: the app's kanji, read top to bottom, and the seal.
                Rectangle {
                    id: side
                    width: 30
                    anchors { top: parent.top; bottom: parent.bottom; left: parent.left; margins: 1 }
                    color: Qt.rgba(slip.kaiki.accent1.r, slip.kaiki.accent1.g, slip.kaiki.accent1.b, slip.light ? 0 : 0.05)

                    Rectangle {
                        anchors { right: parent.right; top: parent.top; bottom: parent.bottom }
                        width: 1
                        color: slip.kaiki.borderIn
                    }

                    Column {
                        anchors { top: parent.top; horizontalCenter: parent.horizontalCenter; topMargin: 8 }
                        spacing: 0
                        Repeater {
                            model: (slip.entry.kanji + (slip.critical ? "祟" : "")).split("")
                            Text {
                                required property string modelData
                                text: modelData
                                font.family: slip.kaiki.fontCJK
                                font.pixelSize: 17
                                font.bold: true
                                color: slip.critical ? slip.kaiki.err : (slip.light ? slip.kaiki.fg0 : slip.kaiki.accent1)
                                style: slip.light ? Text.Normal : Text.Raised
                                styleColor: Qt.rgba(slip.kaiki.accent1.r, slip.kaiki.accent1.g, slip.kaiki.accent1.b, slip.kaiki.uiGlowIntensity)
                            }
                        }
                    }

                    Rectangle {
                        id: sealBox
                        width: 20; height: 20
                        radius: 3
                        rotation: -6
                        anchors { bottom: parent.bottom; horizontalCenter: parent.horizontalCenter; bottomMargin: 8 }
                        color: slip.critical ? slip.kaiki.err : (slip.light ? slip.kaiki.accent2 : "transparent")
                        border.width: 1.5
                        border.color: slip.critical ? slip.kaiki.err : (slip.light ? slip.kaiki.accent2 : slip.kaiki.accent1)

                        Text {
                            anchors.centerIn: parent
                            text: slip.seal
                            font.family: slip.kaiki.fontCJK
                            font.pixelSize: 11
                            font.bold: true
                            color: (slip.critical || slip.light) ? slip.kaiki.bg0 : slip.kaiki.accent1
                        }

                        // An unread seal glows until the hub has been seen.
                        SequentialAnimation on opacity {
                            running: slip.live && slip.unread && !slip.popup && slip.center.motion !== "minimal"
                            loops: Animation.Infinite
                            NumberAnimation { to: 0.45; duration: slip.center.ms(1400); easing.type: Easing.InOutSine }
                            NumberAnimation { to: 1; duration: slip.center.ms(1400); easing.type: Easing.InOutSine }
                            onRunningChanged: if (!running) sealBox.opacity = 1
                        }
                    }
                }

                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    acceptedButtons: Qt.LeftButton | Qt.RightButton
                    onClicked: mouse => {
                        if (mouse.button === Qt.RightButton) slip.burn();
                        else slip.clicked();
                    }
                }

                NotificationBody {
                    id: content
                    anchors { left: side.right; right: parent.right; top: parent.top; margins: 10 }
                    kaiki: slip.kaiki
                    center: slip.center
                    entry: slip.entry
                    compact: slip.popup
                    onDismissed: slip.burn()
                }
            }
        }

        // The pin that ties the slip to its rope.
        Rectangle {
            visible: !slip.popup
            x: parent.width / 2 - 1; y: -9
            width: 2; height: 10
            color: slip.kaiki.accent2
            opacity: 0.8
            Rectangle {
                x: -3; y: -4
                width: 8; height: 8; radius: 4
                color: slip.kaiki.accent2
            }
        }
        Rectangle {
            visible: slip.popup
            x: parent.width / 2 - 4; y: -8
            width: 8; height: 8; radius: 4
            color: slip.kaiki.accent2
        }
    }
}
