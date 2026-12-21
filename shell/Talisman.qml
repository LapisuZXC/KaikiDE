import QtQuick
import QtQuick.Controls
import QtQuick.Effects
import QtQuick.Layouts
import Quickshell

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
    property bool expanded: false
    property bool fresh: true

    signal burned()
    signal clicked()

    readonly property bool critical: entry.urgency === "critical"
    readonly property bool light: kaiki.themeVariant === "light"
    readonly property color paperTop: light ? Qt.lighter(kaiki.bg0, 1.06) : kaiki.bg2
    readonly property color paperBottom: light ? kaiki.bg1 : kaiki.bg1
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

    // The body as rich text. Markup from the sender is kept (the server says it
    // supports it); plain text is escaped, and bare URLs and absolute paths
    // become links, so they open on click.
    function bodyHtml(raw) {
        const hasTags = /<\/?[a-z][^>]*>/i.test(raw);
        let s = hasTags ? raw : raw.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
        if (!hasTags) {
            s = s.replace(/(https?:\/\/[^\s<]+)/g, '<a href="$1">$1</a>');
            s = s.replace(/(^|[\s(])(\/(?:[\w.\-@+]+\/)*[\w.\-@+]+)/g, '$1<a href="file://$2">$2</a>');
            s = s.replace(/\n/g, "<br>");
        }
        const link = slip.kaiki.accent1;
        return "<style>a { color: " + link + "; }</style>" + s;
    }

    function burn() {
        if (burning) return;
        burning = true;
        if (center.ink) inkOut.start();
        else fire.start();
    }

    Component.onCompleted: {
        if (!fresh) return;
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
        interval: 750 * 0.1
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
        PauseAnimation { duration: 90 }
        PropertyAction { target: body; property: "opacity"; value: 1 }
    }

    ParallelAnimation {
        id: fire
        NumberAnimation { target: slip; property: "scorch"; from: 0; to: 1; duration: 160; easing.type: Easing.InQuad }
        SequentialAnimation {
            PauseAnimation { duration: 120 }
            ParallelAnimation {
                NumberAnimation { target: slip; property: "cropBottom"; to: 1; duration: 530; easing.type: Easing.InQuad }
                NumberAnimation { target: slip; property: "lift"; to: -14; duration: 530; easing.type: Easing.InQuad }
                NumberAnimation { target: body; property: "rotation"; to: slip.tilt - 4; duration: 530; easing.type: Easing.InQuad }
                NumberAnimation { target: body; property: "opacity"; to: 0; duration: 530; easing.type: Easing.InQuad }
            }
        }
        onFinished: slip.burned()
    }

    ParallelAnimation {
        id: inkIn
        NumberAnimation { target: body; property: "opacity"; from: 0; to: 1; duration: 700; easing.type: Easing.OutCubic }
        NumberAnimation { target: inkState; property: "blur"; from: 1; to: 0; duration: 700; easing.type: Easing.OutCubic }
    }

    ParallelAnimation {
        id: inkOut
        NumberAnimation { target: body; property: "opacity"; to: 0; duration: 450; easing.type: Easing.InCubic }
        NumberAnimation { target: inkState; property: "blur"; to: 1; duration: 450; easing.type: Easing.InCubic }
        onFinished: slip.burned()
    }

    Item {
        id: body
        width: parent.width
        height: card.implicitHeight
        y: 10 + slip.lift
        x: slip.jolt
        rotation: slip.tilt
        transformOrigin: Item.Top

        layer.enabled: inkState.blur > 0
        layer.effect: MultiEffect {
            id: blurFx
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
                            running: !slip.entry.read && !slip.popup
                            loops: Animation.Infinite
                            NumberAnimation { to: 0.45; duration: 1400; easing.type: Easing.InOutSine }
                            NumberAnimation { to: 1; duration: 1400; easing.type: Easing.InOutSine }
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

                ColumnLayout {
                    id: content
                    anchors { left: side.right; right: parent.right; top: parent.top; margins: 10 }
                    spacing: 5

                    RowLayout {
                        Layout.fillWidth: true
                        spacing: 6

                        Image {
                            visible: status === Image.Ready
                            source: slip.entry.appIcon === "" ? "" : (slip.entry.appIcon.startsWith("/") || slip.entry.appIcon.includes("://") ? slip.entry.appIcon : Quickshell.iconPath(slip.entry.appIcon, true))
                            sourceSize: Qt.size(16, 16)
                            Layout.preferredWidth: 16
                            Layout.preferredHeight: 16
                        }
                        Text {
                            text: slip.entry.appName
                            color: slip.kaiki.fg1
                            font.family: slip.kaiki.fontUI
                            font.pixelSize: 10
                            elide: Text.ElideRight
                            Layout.fillWidth: true
                        }
                        Text {
                            text: Qt.formatTime(slip.entry.time, "hh:mm")
                            color: slip.kaiki.muted
                            font.family: slip.kaiki.fontUI
                            font.pixelSize: 10
                        }
                        Text {
                            text: "✕"
                            color: closeHover.containsMouse ? slip.kaiki.err : slip.kaiki.muted
                            font.pixelSize: 11
                            MouseArea {
                                id: closeHover
                                anchors.fill: parent
                                anchors.margins: -4
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: slip.burn()
                            }
                        }
                    }

                    Text {
                        text: slip.entry.summary
                        visible: text !== ""
                        color: slip.kaiki.fg0
                        font.family: slip.kaiki.fontUI
                        font.pixelSize: 12
                        font.bold: true
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }

                    // Long text: three lines until expanded, then all of it,
                    // selectable, with links and paths that open on click.
                    Item {
                        visible: slip.entry.body !== ""
                        Layout.fillWidth: true
                        implicitHeight: (slip.expanded && !slip.popup) ? bodyText.implicitHeight : Math.min(bodyText.implicitHeight, bodyText.font.pixelSize * 1.45 * 3)
                        clip: true

                        TextEdit {
                            id: bodyText
                            width: parent.width
                            readOnly: true
                            selectByMouse: !slip.popup
                            // Read-only text: selectable, but no caret.
                            cursorDelegate: Item {}
                            textFormat: TextEdit.RichText
                            text: slip.bodyHtml(slip.entry.body)
                            color: slip.kaiki.fg1
                            selectionColor: slip.kaiki.accent1
                            selectedTextColor: slip.kaiki.accent1Fg
                            font.family: slip.kaiki.fontUI
                            font.pixelSize: 11
                            wrapMode: TextEdit.Wrap
                            onLinkActivated: link => Qt.openUrlExternally(link)
                        }
                    }

                    RowLayout {
                        visible: !slip.popup && slip.entry.body !== "" && bodyText.implicitHeight > bodyText.font.pixelSize * 1.45 * 3 + 1
                        Layout.fillWidth: true
                        spacing: 10
                        Text {
                            text: slip.expanded ? "less" : "more"
                            color: slip.kaiki.accent1
                            font.family: slip.kaiki.fontUI
                            font.pixelSize: 10
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: slip.expanded = !slip.expanded
                            }
                        }
                        Text {
                            text: "copy"
                            color: slip.kaiki.accent1
                            font.family: slip.kaiki.fontUI
                            font.pixelSize: 10
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: Quickshell.clipboardText = (slip.entry.summary ? slip.entry.summary + "\n" : "") + bodyText.getText(0, bodyText.length)
                            }
                        }
                    }

                    Image {
                        visible: slip.entry.image !== "" && status === Image.Ready
                        source: slip.entry.image
                        fillMode: Image.PreserveAspectFit
                        asynchronous: true
                        Layout.fillWidth: true
                        Layout.maximumHeight: slip.popup ? 90 : 160
                        sourceSize.width: 480
                    }

                    // The sender's buttons; "default" is the click on the slip.
                    Flow {
                        Layout.fillWidth: true
                        spacing: 6
                        visible: actionsRep.count > 0
                        Repeater {
                            id: actionsRep
                            model: slip.entry.notif ? slip.entry.notif.actions.filter(a => a.identifier !== "default") : []
                            Rectangle {
                                required property var modelData
                                implicitWidth: actLabel.implicitWidth + 14
                                implicitHeight: 22
                                radius: 3
                                color: actHover.containsMouse ? slip.kaiki.accent1 : slip.kaiki.bg2
                                border.width: 1
                                border.color: slip.kaiki.borderIn
                                Text {
                                    id: actLabel
                                    anchors.centerIn: parent
                                    text: modelData.text
                                    color: actHover.containsMouse ? slip.kaiki.accent1Fg : slip.kaiki.fg0
                                    font.family: slip.kaiki.fontUI
                                    font.pixelSize: 10
                                }
                                MouseArea {
                                    id: actHover
                                    anchors.fill: parent
                                    hoverEnabled: true
                                    cursorShape: Qt.PointingHandCursor
                                    onClicked: slip.center.invokeAction(slip.entry.nid, modelData.identifier)
                                }
                            }
                        }
                    }

                    RowLayout {
                        visible: !slip.popup && slip.entry.notif !== null && slip.entry.notif.hasInlineReply
                        Layout.fillWidth: true
                        spacing: 6
                        TextField {
                            id: replyField
                            Layout.fillWidth: true
                            placeholderText: (slip.entry.notif && slip.entry.notif.inlineReplyPlaceholder) || ("Reply to " + slip.entry.appName + "…")
                            font.family: slip.kaiki.fontUI
                            font.pixelSize: 11
                            color: slip.kaiki.fg0
                            background: Rectangle {
                                radius: 3
                                color: slip.kaiki.bg0
                                border.width: 1
                                border.color: replyField.activeFocus ? slip.kaiki.accent1 : slip.kaiki.borderIn
                            }
                            onAccepted: if (text !== "") slip.center.reply(slip.entry.nid, text)
                        }
                    }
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
