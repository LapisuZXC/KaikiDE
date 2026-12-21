import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Wayland

// The drawer both hub layouts slide in from the right edge: the frame, the
// shared header, a divider, then the layout's own content. One copy, so the
// two layouts open, close and look alike.
PanelWindow {
    id: win

    required property var center
    required property var kaiki
    property bool shown: false
    property int maxWidth: 430
    property int slideMs: 240
    property string title: ""
    property string titleFont: kaiki.fontUI
    property int titleSize: 15
    property int headerSpacing: 8

    signal clearRequested()

    // The layout's content fills what the header leaves.
    default property alias content: body.data

    visible: shown || slide.running
    color: "transparent"
    anchors { top: true; right: true; bottom: true }
    margins { top: 8; right: 10; bottom: 10 }
    implicitWidth: Math.min(maxWidth, (screen ? screen.width : 1280) - 40)
    exclusionMode: ExclusionMode.Normal
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.namespace: "kaiki-notification-hub"
    WlrLayershell.keyboardFocus: shown ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None

    Rectangle {
        width: parent.width
        height: parent.height
        radius: win.kaiki.uiRadius
        color: win.kaiki.bg0
        border.width: win.kaiki.uiBorderWidth
        border.color: Qt.tint(win.kaiki.borderIn, Qt.rgba(win.kaiki.accent1.r, win.kaiki.accent1.g, win.kaiki.accent1.b, 0.35))
        clip: true
        focus: win.shown

        // Slide in from the right edge.
        transform: Translate {
            x: win.shown ? 0 : win.implicitWidth + 20
            Behavior on x {
                NumberAnimation { id: slide; duration: win.center.ms(win.slideMs); easing.type: Easing.OutCubic }
            }
        }

        Keys.onEscapePressed: win.center.setHub(false)

        ColumnLayout {
            anchors.fill: parent
            anchors.margins: 14
            spacing: 10

            NotificationHeader {
                Layout.fillWidth: true
                spacing: win.headerSpacing
                center: win.center
                kaiki: win.kaiki
                title: win.title
                titleFont: win.titleFont
                titleSize: win.titleSize
                onClearRequested: win.clearRequested()
            }

            Rectangle {
                Layout.fillWidth: true
                height: 1
                color: win.kaiki.borderIn
            }

            Item {
                id: body
                Layout.fillWidth: true
                Layout.fillHeight: true
            }
        }
    }
}
