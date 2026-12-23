import QtQuick

// An app's icon, or the first letter of its name when there is no icon.
Item {
    id: root

    required property var kaiki
    property string source
    property string label
    property int size: 24

    implicitWidth: size
    implicitHeight: size

    Image {
        id: image
        anchors.fill: parent
        source: root.source
        sourceSize: Qt.size(root.size, root.size)
    }

    Rectangle {
        anchors.fill: parent
        visible: root.source === "" || image.status === Image.Error
        radius: root.size / 5
        color: root.kaiki.bg2
        border.width: 1
        border.color: root.kaiki.borderIn

        Text {
            anchors.centerIn: parent
            text: root.label.charAt(0).toUpperCase()
            color: root.kaiki.fg0
            font.family: root.kaiki.fontUI
            font.pixelSize: root.size * 0.55
        }
    }
}
