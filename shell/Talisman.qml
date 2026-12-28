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

    // In the hub it is a focus stop; a popup never has the keyboard.
    readonly property bool settingFocusable: !popup && !burning
    readonly property bool dismissable: true
    readonly property string keysHint: content.keysHint
    Keys.onPressed: function(event) {
        if (activeFocus && content.handleKey(event)) event.accepted = true;
    }

    implicitWidth: 300
    implicitHeight: card.implicitHeight + 10

    // The glitch and the burn are shaders (shaders/*.frag) over the slip's
    // layer: fx names the one running ("glitch", "burn" or "") and
    // fxProgress drives it from 0 to 1.
    property string fx: ""
    property real fxProgress: 0
    readonly property real seed: (entry.nid % 97) / 97
    property real lift: 0
    property bool burning: false
    // Swipe state: how far the slip has been dragged left.
    property real swipe: 0
    // While dragged it keeps a little colour so the slip stays visible; once
    // let go to fly off it fades out completely.
    opacity: 1 + Math.max(burning ? -1 : -0.7, swipe / Math.max(1, width))

    function burn() {
        if (burning) return;
        burning = true;
        // A slip may go while it still arrives (a short timeout, a quick ✕):
        // the arrival must not finish over the burn and reset it.
        glitch.stop();
        inkIn.stop();
        if (center.ink) inkOut.start();
        else fire.start();
    }

    // A swipe is a flick, not a burn: the slip flies off and fades, and is
    // gone as soon as it leaves, so the slips below close up at once instead
    // of waiting for a fire behind a fading copy.
    function flick() {
        if (burning) return;
        burning = true;
        glitch.stop();
        inkIn.stop();
        fx = "";
        inkState.blur = 0;
        flyOff.start();
    }

    // The dismissal it burned for failed: hang it back up.
    function reveal() {
        fire.stop();
        inkOut.stop();
        flyOff.stop();
        fx = "";
        fxProgress = 0;
        lift = 0;
        swipe = 0;
        inkState.blur = 0;
        body.opacity = 1;
        body.rotation = Qt.binding(() => slip.tilt + slip.swipe / 40);
        burning = false;
    }

    Component.onCompleted: {
        if (!fresh || center.motion === "minimal") return;
        if (center.ink) inkIn.start();
        else glitch.start();
    }

    SequentialAnimation {
        id: glitch
        PropertyAction { target: slip; property: "fx"; value: "glitch" }
        NumberAnimation { target: slip; property: "fxProgress"; from: 0; to: 1; duration: slip.center.ms(560) }
        PropertyAction { target: slip; property: "fx"; value: "" }
    }

    ParallelAnimation {
        id: fire
        SequentialAnimation {
            PropertyAction { target: slip; property: "fx"; value: "burn" }
            NumberAnimation { target: slip; property: "fxProgress"; from: 0; to: 1; duration: slip.center.ms(700); easing.type: Easing.InQuad }
        }
        SequentialAnimation {
            PauseAnimation { duration: slip.center.ms(250) }
            ParallelAnimation {
                NumberAnimation { target: slip; property: "lift"; to: -14; duration: slip.center.ms(450); easing.type: Easing.InQuad }
                NumberAnimation { target: body; property: "rotation"; to: slip.tilt - 4; duration: slip.center.ms(450); easing.type: Easing.InQuad }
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
        x: slip.swipe
        rotation: slip.tilt + slip.swipe / 40
        transformOrigin: Item.Top

        // Swipe left to dismiss: past a third of the width, or a quick flick,
        // the slip flies off and fades; short of that it springs back. A drag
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
                    slip.flick();
                } else {
                    springBack.start();
                }
            }
        }

        NumberAnimation { id: springBack; target: slip; property: "swipe"; to: 0; duration: slip.center.ms(260); easing.type: Easing.OutBack }
        NumberAnimation {
            id: flyOff
            target: slip; property: "swipe"; to: -slip.width * 1.1; duration: slip.center.ms(220); easing.type: Easing.OutCubic
            onFinished: slip.burned()
        }

        QtObject {
            id: inkState
            property real blur: 0
        }

        // The paper and its pin, with a transparent margin around them: the
        // effects draw into this item's layer, and a torn band, a ghost or
        // the pin above the slip must not be cut at the card's edge.
        Item {
            id: paper
            readonly property real pad: 36
            readonly property real padTop: 14
            x: -pad
            y: -padTop
            width: body.width + 2 * pad
            height: card.implicitHeight + padTop + pad

            layer.enabled: inkState.blur > 0 || slip.fx !== ""
            // Rotated (tilt, burn, swipe): sample smoothly so text stays clean.
            layer.smooth: true
            layer.effect: slip.fx !== "" ? shaderFx : inkFx

            Component {
                id: inkFx
                MultiEffect {
                    blurEnabled: true
                    blurMax: 24
                    blur: inkState.blur
                }
            }

            Component {
                id: shaderFx
                ShaderEffect {
                    property real progress: slip.fxProgress
                    property real seed: slip.seed
                    // Glitch: the red and accent ghosts. Burn: the ember and the scorch.
                    property color colorA: slip.fx === "burn" ? slip.kaiki.warn : slip.kaiki.err
                    property color colorB: slip.fx === "burn" ? Qt.darker(slip.kaiki.warn, 2.6) : slip.kaiki.accent1
                    // fx is "" for a moment while the effect item goes away.
                    fragmentShader: Qt.resolvedUrl("shaders/" + (slip.fx || "glitch") + ".frag.qsb")
                }
            }

            Rectangle {
                id: card
                x: paper.pad
                y: paper.padTop
                width: body.width
                implicitHeight: Math.max(slip.popup ? 92 : 112, content.implicitHeight + 20)
                height: implicitHeight
                radius: Math.max(2, slip.kaiki.uiRadius * 0.25)
                border.width: 1
                border.color: slip.edge
                gradient: Gradient {
                    GradientStop { position: 0; color: slip.paperTop }
                    GradientStop { position: 1; color: slip.paperBottom }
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
                    onActivated: slip.clicked()
                    onReplyLeft: slip.forceActiveFocus()
                }

                SettingFocusRing {
                    kaiki: slip.kaiki
                    visible: slip.activeFocus
                }
            }

            // The pin that ties the slip to its rope.
            Rectangle {
                visible: !slip.popup
                x: paper.pad + body.width / 2 - 1; y: paper.padTop - 9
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
                x: paper.pad + body.width / 2 - 4; y: paper.padTop - 8
                width: 8; height: 8; radius: 4
                color: slip.kaiki.accent2
            }
        }
    }
}
