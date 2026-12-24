import QtQuick

// The sign that a pane or a list of the settings hub goes on: a thin mark at
// its right edge, there only while the content overflows. It is drawn over the
// pane and takes no room and no clicks. SettingsSection adds one to each pane.
Rectangle {
    id: mark

    required property var kaiki
    required property Flickable pane

    anchors.right: parent ? parent.right : undefined
    // Beside the rows of a list that leaves room around them.
    anchors.rightMargin: pane.clip ? 0 : -3.5
    z: 2
    visible: pane.contentHeight > pane.height + 1
    width: 3
    height: Math.max(24, pane.height * pane.visibleArea.heightRatio)
    // How far the pane is scrolled, over the room the mark has to move in.
    y: {
        var room = pane.contentHeight - pane.height;
        var at = room > 0 ? (pane.contentY - pane.originY) / room : 0;
        return Math.max(0, Math.min(1, at)) * (pane.height - height);
    }
    radius: kaiki.corner(1.5)
    color: kaiki.noteColor
}
