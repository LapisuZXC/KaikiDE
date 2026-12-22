import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland

// Volume and brightness OSD. `kaiki osd <kind> <action>` applies the key press
// and hands the resulting level over `qs ipc call osd level`, so this file only
// draws it: no polling, no audio or backlight logic here.
Scope {
    id: osd

    required property var kaiki

    property string kind: "volume"
    property int percent: 0
    property bool muted: false
    property bool shown: false

    readonly property int holdMs: 1500
    readonly property int fadeMs: kaiki.ms(180)
    readonly property real fill: Math.max(0, Math.min(1, percent / 100))
    readonly property color levelColor: muted ? kaiki.muted : kaiki.accent1

    function glyph() {
        if (kind === "brightness") {
            // nf-md-brightness_5 / 6 / 7, the glyphs Waybar's backlight cell used.
            return String.fromCodePoint(percent < 34 ? 0xF00DE : (percent < 67 ? 0xF00DF : 0xF00E0));
        }
        if (muted) {
            return String.fromCodePoint(0xF075F); // nf-md-volume_mute
        }
        // nf-md-volume_low / medium / high
        return String.fromCodePoint(percent < 34 ? 0xF057F : (percent < 67 ? 0xF0580 : 0xF057E));
    }

    IpcHandler {
        target: "osd"

        // Not "show": `qs ipc call osd show ...` parses "show" as qs's own subcommand.
        function level(kind: string, percent: int, muted: bool): void {
            osd.kind = kind === "brightness" ? "brightness" : "volume";
            osd.percent = Math.max(0, percent);
            osd.muted = muted && osd.kind === "volume";
            osd.shown = true;
            hideTimer.restart();
        }
    }

    Timer {
        id: hideTimer
        interval: osd.holdMs
        onTriggered: osd.shown = false
    }

    PanelWindow {
        id: win

        // Stay mapped until the fade-out ends, then unmap so the OSD costs nothing idle.
        visible: osd.shown || pill.opacity > 0
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.namespace: "kaiki-osd"
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
        mask: Region {}

        // Anchored to the bottom edge only, so the compositor centers it horizontally.
        anchors.bottom: true
        margins.bottom: 96

        implicitWidth: 300
        implicitHeight: 52

        Rectangle {
            id: pill
            anchors.fill: parent
            radius: Math.min(osd.kaiki.uiRadius, height / 2)
            color: osd.kaiki.bg1
            border.width: osd.kaiki.uiBorderWidth
            border.color: Qt.tint(osd.kaiki.borderIn, Qt.rgba(osd.kaiki.accent1.r, osd.kaiki.accent1.g, osd.kaiki.accent1.b, 0.35))
            opacity: osd.shown ? 1 : 0
            // It grows a little as it appears and shrinks as it goes: a scale,
            // not a slide, so it never leaves its window and gets cut.
            scale: osd.shown ? 1 : 0.94
            Behavior on scale { NumberAnimation { duration: osd.fadeMs; easing.type: Easing.OutCubic } }

            Behavior on opacity {
                NumberAnimation { duration: osd.fadeMs; easing.type: Easing.OutCubic }
            }

            Text {
                id: icon
                anchors.left: parent.left
                anchors.leftMargin: 18
                anchors.verticalCenter: parent.verticalCenter
                width: 24
                horizontalAlignment: Text.AlignHCenter
                text: osd.glyph()
                color: osd.muted ? osd.kaiki.err : osd.kaiki.accent1
                font.family: osd.kaiki.fontUI
                font.pixelSize: 20
            }

            Rectangle {
                id: track
                anchors.left: icon.right
                anchors.leftMargin: 14
                anchors.right: label.left
                anchors.rightMargin: 14
                anchors.verticalCenter: parent.verticalCenter
                height: 6
                radius: 3
                color: osd.kaiki.bg2

                Rectangle {
                    width: track.width * osd.fill
                    height: parent.height
                    radius: parent.radius
                    color: osd.levelColor

                    Behavior on width {
                        NumberAnimation { duration: osd.kaiki.ms(120); easing.type: Easing.OutCubic }
                    }
                }
            }

            Text {
                id: label
                anchors.right: parent.right
                anchors.rightMargin: 18
                anchors.verticalCenter: parent.verticalCenter
                width: 52
                horizontalAlignment: Text.AlignRight
                text: osd.muted ? "MUTED" : osd.percent + "%"
                color: osd.muted ? osd.kaiki.err : osd.kaiki.fg0
                font.family: osd.kaiki.fontUI
                font.pixelSize: osd.muted ? 11 : 14
                font.bold: true
            }
        }
    }
}
