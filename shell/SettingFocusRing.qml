import QtQuick

// The keyboard focus mark of the settings hub, drawn inside its parent so a
// clipped list or a scrolled pane cannot cut it. The owner sets `visible`.
Rectangle {
    required property var kaiki
    // The parent is filled with the accent, so the ring takes its text colour.
    property bool onAccent: false

    anchors.fill: parent
    anchors.margins: 2
    z: 1
    radius: Math.max(0, (parent.radius || 0) - 2)
    color: "transparent"
    border.width: 2
    border.color: onAccent ? kaiki.accent1Fg : kaiki.accent1
}
