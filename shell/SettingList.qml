import QtQuick

// A list in the settings hub. To SettingsSection it is one focus stop: the
// arrows (or j and k) move its current row, Enter picks the row, and at the
// first or last row the key is left for the section, which moves the focus on.
FocusScope {
    id: box

    required property var kaiki
    property alias model: list.model
    property alias delegate: list.delegate
    property alias count: list.count
    property alias currentIndex: list.currentIndex
    property alias spacing: list.spacing
    // Shown in place of the rows when there are none.
    property string emptyText: ""
    property bool settingFocusable: list.count > 0

    // Both carry the row's `modelData`.
    signal activated(var row)
    signal removeRequested(var row)

    function showRow(index) {
        list.currentIndex = Math.max(0, Math.min(index, list.count - 1));
        list.positionViewAtIndex(list.currentIndex, ListView.Contain);
    }

    // Scrolls the row to the top of the list, for a row that has just
    // grown what follows it.
    function showRowAtTop(index) {
        showRow(index);
        list.positionViewAtIndex(list.currentIndex, ListView.Beginning);
    }

    Rectangle {
        anchors.fill: parent
        radius: Math.max(4, Math.min(box.kaiki.uiRadius, 10))
        color: box.kaiki.bg0
        border.width: 1
        border.color: box.activeFocus ? box.kaiki.accent1 : box.kaiki.borderIn
        clip: true

        ListView {
            id: list
            anchors.fill: parent
            anchors.margins: 4
            focus: true
            spacing: 3
            // A first row may carry a title above it, and after the rows
            // change the view can rest a few pixels into it.
            onCurrentIndexChanged: if (currentIndex === 0) positionViewAtBeginning()

            Keys.onPressed: function(event) {
                if (event.key === Qt.Key_J && currentIndex < count - 1) {
                    incrementCurrentIndex();
                } else if (event.key === Qt.Key_K && currentIndex > 0) {
                    decrementCurrentIndex();
                } else if (currentItem && (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space)) {
                    box.activated(currentItem.modelData);
                } else if (currentItem && event.key === Qt.Key_Delete) {
                    box.removeRequested(currentItem.modelData);
                } else {
                    return;
                }
                event.accepted = true;
            }
        }

        Text {
            anchors.centerIn: parent
            visible: list.count === 0
            width: parent.width - 24
            wrapMode: Text.Wrap
            horizontalAlignment: Text.AlignHCenter
            textFormat: Text.PlainText
            text: box.emptyText
            color: box.kaiki.muted
            font.family: box.kaiki.fontUI
            font.pixelSize: 11
        }
    }
}
