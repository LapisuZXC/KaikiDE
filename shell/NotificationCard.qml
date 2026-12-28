import QtQuick
import QtQuick.Shapes

// One notification as a plain card, for the stacks layout and its popups. The
// theme's `ui.layout` sets its shape: rounded and translucent for glass,
// chamfered corners for shrine, an accent strip and a flat offset shadow for
// ledger. It slides in and fades out; no glitch, no fire.
Item {
    id: card

    required property var kaiki
    required property var center
    required property var entry
    property bool popup: false
    property bool fresh: true

    signal burned()
    signal clicked()

    readonly property bool critical: entry.urgency === "critical"
    readonly property string shape: kaiki.uiLayout === "shrine" ? "shrine" : (kaiki.uiLayout === "ledger" ? "ledger" : "glass")
    readonly property real cut: 11
    readonly property color edge: critical
        ? Qt.tint(kaiki.borderIn, Qt.rgba(kaiki.err.r, kaiki.err.g, kaiki.err.b, 0.7))
        : Qt.tint(kaiki.borderIn, Qt.rgba(kaiki.accent1.r, kaiki.accent1.g, kaiki.accent1.b, 0.4))
    readonly property color fill: shape === "glass" ? Qt.rgba(kaiki.bg1.r, kaiki.bg1.g, kaiki.bg1.b, 0.92) : kaiki.bg1
    property bool burning: false
    // Swipe state: how far the card has been dragged left.
    property real swipe: 0
    // Faded but visible while dragged; gone once let go to fly off.
    opacity: 1 + Math.max(burning ? -1 : -0.7, swipe / Math.max(1, width))

    // In the hub it is a focus stop; a popup never has the keyboard.
    readonly property bool settingFocusable: !popup && !burning
    readonly property bool dismissable: true
    readonly property string keysHint: body.keysHint
    Keys.onPressed: function(event) {
        if (activeFocus && body.handleKey(event)) event.accepted = true;
    }

    implicitWidth: 320
    implicitHeight: frame.height + (shape === "ledger" ? 2 : 0)

    function burn() {
        if (burning) return;
        burning = true;
        leave.start();
    }

    Component.onCompleted: if (fresh && center.motion !== "minimal") enter.start()

    // A card that is not a delegate (the top of a stacked pile) shows the next
    // entry after one left: undo the leave and slide in again.
    function reveal() {
        leave.stop();
        swipeOut.stop();
        springBack.stop();
        burning = false;
        swipe = 0;
        frame.opacity = 1;
        frame.x = 0;
        if (center.motion !== "minimal") enter.start();
    }

    ParallelAnimation {
        id: enter
        NumberAnimation { target: frame; property: "opacity"; from: 0; to: 1; duration: card.center.ms(220); easing.type: Easing.OutCubic }
        NumberAnimation { target: frame; property: "x"; from: 24; to: 0; duration: card.center.ms(260); easing.type: Easing.OutCubic }
    }

    ParallelAnimation {
        id: leave
        NumberAnimation { target: frame; property: "opacity"; to: 0; duration: card.center.ms(200); easing.type: Easing.InCubic }
        NumberAnimation { target: frame; property: "x"; to: 24; duration: card.center.ms(200); easing.type: Easing.InCubic }
        onFinished: card.burned()
    }

    // Swipe left to dismiss, as on a talisman: it flies off past a third of
    // the width or on a quick flick, and springs back otherwise.
    DragHandler {
        target: null
        xAxis.enabled: true
        yAxis.enabled: false
        enabled: !card.burning
        onTranslationChanged: {
            if (active) card.swipe = Math.min(12, translation.x);
        }
        onActiveChanged: {
            if (active) return;
            if (card.swipe < -card.width / 3 || centroid.velocity.x < -900) {
                card.burning = true;
                swipeOut.start();
            } else {
                springBack.start();
            }
        }
    }

    NumberAnimation { id: springBack; target: card; property: "swipe"; to: 0; duration: card.center.ms(260); easing.type: Easing.OutBack }
    NumberAnimation {
        id: swipeOut
        target: card; property: "swipe"; to: -card.width * 1.1; duration: card.center.ms(220); easing.type: Easing.OutCubic
        onFinished: card.burned()
    }

    Item {
        id: frame
        width: parent.width
        transform: Translate { x: card.swipe }
        height: Math.max(card.popup ? 64 : 72, body.implicitHeight + 22)

        // Ledger: a flat shadow offset down and right, like a card on paper.
        Rectangle {
            visible: card.shape === "ledger"
            x: 2; y: 2
            width: parent.width; height: parent.height
            color: card.kaiki.borderIn
        }

        Rectangle {
            visible: card.shape !== "shrine"
            anchors.fill: parent
            radius: card.shape === "glass" ? card.kaiki.uiRadius : Math.min(card.kaiki.uiRadius, 4)
            color: card.fill
            border.width: card.shape === "ledger" ? 0 : 1
            border.color: card.edge
        }

        // Shrine: the top-left and bottom-right corners cut off.
        Shape {
            visible: card.shape === "shrine"
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: card.fill
                strokeColor: card.edge
                strokeWidth: 1
                PathPolyline {
                    path: [
                        Qt.point(card.cut, 0.5), Qt.point(frame.width - 0.5, 0.5),
                        Qt.point(frame.width - 0.5, frame.height - card.cut), Qt.point(frame.width - card.cut, frame.height - 0.5),
                        Qt.point(0.5, frame.height - 0.5), Qt.point(0.5, card.cut), Qt.point(card.cut, 0.5)
                    ]
                }
            }
        }

        // The accent strip: ledger's mark on every card, red on a critical one
        // in any shape.
        Rectangle {
            visible: card.shape === "ledger" || card.critical
            width: card.shape === "ledger" ? 2 : 3
            anchors { left: parent.left; top: parent.top; bottom: parent.bottom; topMargin: card.shape === "shrine" ? card.cut : 0 }
            color: card.critical ? card.kaiki.err : card.kaiki.accent2
            radius: card.shape === "glass" ? 1.5 : 0
        }

        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            acceptedButtons: Qt.LeftButton | Qt.RightButton
            onClicked: mouse => {
                if (mouse.button === Qt.RightButton) card.burn();
                else card.clicked();
            }
        }

        NotificationBody {
            id: body
            anchors { left: parent.left; right: parent.right; top: parent.top; margins: 11; leftMargin: 13 }
            kaiki: card.kaiki
            center: card.center
            entry: card.entry
            compact: card.popup
            onDismissed: card.burn()
            onActivated: card.clicked()
            onReplyLeft: card.forceActiveFocus()
        }

        Rectangle {
            anchors.fill: parent
            color: "transparent"
            radius: card.shape === "glass" ? card.kaiki.uiRadius : 4
            SettingFocusRing {
                kaiki: card.kaiki
                visible: card.activeFocus
            }
        }
    }
}
