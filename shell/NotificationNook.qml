import QtQuick
import QtQuick.Layouts
import QtQuick.Shapes

// The talisman hub's side column: the tabs as ema plaques (Talismans, Rules, System), then the nook
// kept for the future mascot, where a dashed ghost already comments on the
// board.
ColumnLayout {
    id: nook

    required property var center
    required property var kaiki
    // The ghost bobs only while this hub is the one on screen.
    property bool live: false

    function mascotLine() {
        const crit = nook.center.history.filter(e => e.urgency === "critical" && !e.read).length;
        const u = nook.center.unread;
        if (nook.center.dnd) return "Shh… the spirits wait (DND).";
        if (crit) return crit + " cursed one" + (crit > 1 ? "s" : "") + ". Look!";
        if (u) return u + " new omen" + (u > 1 ? "s" : "") + " on the board.";
        return "Quiet night. Nothing stirs.";
    }

    Layout.preferredWidth: 128
    Layout.maximumWidth: 128
    Layout.fillWidth: false
    Layout.fillHeight: true
    spacing: 8

    // One ema plaque per tab; the one shown has the accent border.
    Repeater {
        model: [
            { tab: "board", kanji: "札", label: "Talismans" },
            { tab: "rules", kanji: "律", label: "Rules" },
            { tab: "system", kanji: "系", label: "System" }
        ]

        Rectangle {
            id: plaque
            required property var modelData
            readonly property bool current: nook.center.tab === modelData.tab
            Layout.fillWidth: true
            implicitHeight: 52
            radius: Math.max(3, nook.kaiki.uiRadius * 0.5)
            color: plaque.current ? nook.kaiki.bg1 : "transparent"
            border.width: 1
            border.color: plaque.current ? nook.kaiki.accent1 : nook.kaiki.borderIn
            RowLayout {
                anchors.fill: parent
                anchors.margins: 8
                spacing: 8
                Text {
                    text: plaque.modelData.kanji
                    color: plaque.current ? nook.kaiki.accent1 : nook.kaiki.muted
                    font.family: nook.kaiki.fontCJK
                    font.pixelSize: 20
                    font.bold: true
                }
                ColumnLayout {
                    spacing: 0
                    Text {
                        text: plaque.modelData.label
                        color: nook.kaiki.fg0
                        font.family: nook.kaiki.fontUI
                        font.pixelSize: 11
                    }
                    Text {
                        text: {
                            nook.center.revision;
                            if (plaque.modelData.tab === "rules") return Object.keys(nook.center.rules).length + " set";
                            if (plaque.modelData.tab === "system") return nook.center.problems ? nook.center.problems + " to look at" : "all quiet";
                            return nook.center.history.length;
                        }
                        color: nook.kaiki.muted
                        font.family: nook.kaiki.fontUI
                        font.pixelSize: 10
                    }
                }
            }
            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: nook.center.tab = plaque.modelData.tab
            }
        }
    }

    Item { Layout.fillHeight: true }

    // Reserved for the mascot sprite (128×160); a dashed
    // ghost stands in and already speaks.
    Rectangle {
        Layout.fillWidth: true
        implicitHeight: 210
        radius: Math.max(4, nook.kaiki.uiRadius * 0.6 + 4)
        color: "transparent"
        border.width: 1
        border.color: Qt.tint(nook.kaiki.borderIn, Qt.rgba(nook.kaiki.accent1.r, nook.kaiki.accent1.g, nook.kaiki.accent1.b, 0.4))

        Rectangle {
            anchors { top: parent.top; left: parent.left; right: parent.right; margins: 8 }
            implicitHeight: bubbleTxt.implicitHeight + 10
            radius: 10
            color: nook.kaiki.bg1
            border.width: 1
            border.color: nook.kaiki.borderIn
            Text {
                id: bubbleTxt
                anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter; margins: 6 }
                text: { nook.center.revision; nook.center.dnd; return nook.mascotLine(); }
                color: nook.kaiki.fg0
                font.family: nook.kaiki.fontUI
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
                running: nook.live && nook.center.motion !== "minimal"
                NumberAnimation { from: ghost.parent.height - 124; to: ghost.parent.height - 130; duration: nook.center.ms(2000); easing.type: Easing.InOutSine }
                NumberAnimation { from: ghost.parent.height - 130; to: ghost.parent.height - 124; duration: nook.center.ms(2000); easing.type: Easing.InOutSine }
            }

            ShapePath {
                strokeColor: nook.kaiki.accent1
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
                fillColor: nook.kaiki.accent1
                scale: Qt.size(0.7, 0.7)
                PathSvg { path: "M41 62a5 5 0 1 0 10 0a5 5 0 1 0 -10 0M69 62a5 5 0 1 0 10 0a5 5 0 1 0 -10 0" }
            }
            ShapePath {
                strokeColor: nook.kaiki.accent1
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
            color: nook.kaiki.muted
            font.family: nook.kaiki.fontUI
            font.pixelSize: 9
        }
    }

}
