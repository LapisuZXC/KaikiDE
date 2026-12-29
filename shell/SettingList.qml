import QtQuick

// A list in the settings hub. To SettingsSection it is one focus stop: the
// arrows (or j and k) move its current row, Enter picks the row, and at the
// first or last row the key is left for the section, which moves the focus on.
FocusScope {
    id: box

    required property var kaiki
    property var model
    property alias delegate: list.delegate
    property alias count: list.count
    property alias currentIndex: list.currentIndex
    property alias spacing: list.spacing
    // Shown in place of the rows when there are none.
    property string emptyText: ""
    property bool settingFocusable: list.count > 0

    // Both carry the row's `modelData`. A row is removed for good, so
    // removeRequested waits for a second ask on the same row, and removeAsked
    // tells the section to say so.
    signal activated(var row)
    signal removeAsked(var row)
    signal removeRequested(var row)
    // A new model is in and the row restored: an owner that wants another row
    // current moves there now.
    signal rowsRead()

    // The row the first ask was for, or -1.
    property int removeArmed: -1
    property double removeArmedAt: 0

    // Delete and a row's own cross both come here. The second half of a double
    // click does not confirm the first. The row asked about becomes the current
    // one: a cross takes no focus of its own, and the Delete that is to confirm
    // it would otherwise act on another row or section.
    function askRemove(index, row) {
        list.currentIndex = index;
        list.forceActiveFocus();
        if (removeArmed === index) {
            if (Date.now() - removeArmedAt < Qt.styleHints.mouseDoubleClickInterval) return;
            removeArmed = -1;
            removeRequested(row);
            return;
        }
        removeArmed = index;
        removeArmedAt = Date.now();
        disarm.restart();
        removeAsked(row);
    }

    Timer {
        id: disarm
        interval: 5000
        onTriggered: box.removeArmed = -1
    }

    // A new model puts a ListView back on its first row. The rows are the same
    // list read again, so the keyboard stays where it was: a second Delete
    // must not land on a file at the other end of the list.
    onModelChanged: {
        var row = list.currentIndex;
        removeArmed = -1;
        list.model = model;
        showRow(row);
        rowsRead();
    }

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
        radius: box.kaiki.corner(10)
        color: box.kaiki.bg0
        border.width: 1
        border.color: box.activeFocus ? box.kaiki.accent1 : box.kaiki.borderIn

        // Rows scrolled halfway out end short of the frame and its corners. The
        // sides stay open: the scroll mark sits beside the rows.
        Item {
            anchors.fill: parent
            anchors.topMargin: 4
            anchors.bottomMargin: 4
            clip: true

            ListView {
                id: list
                anchors.fill: parent
                anchors.leftMargin: 4
                anchors.rightMargin: 4
                focus: true
                spacing: 3
                // A first row may carry a title above it, and after the rows
                // change the view can rest a few pixels into it.
                onCurrentIndexChanged: {
                    if (currentIndex !== box.removeArmed) box.removeArmed = -1;
                    if (currentIndex === 0) positionViewAtBeginning();
                }

                Keys.onPressed: function(event) {
                    var key = box.kaiki.shortcutKey(event);
                    if (key === Qt.Key_J && currentIndex < count - 1) {
                        incrementCurrentIndex();
                    } else if (key === Qt.Key_K && currentIndex > 0) {
                        decrementCurrentIndex();
                    } else if (currentItem && (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space)) {
                        // A held key would switch the row back and forth.
                        if (!event.isAutoRepeat) box.activated(currentItem.modelData);
                    } else if (currentItem && event.key === Qt.Key_Delete) {
                        if (!event.isAutoRepeat) box.askRemove(currentIndex, currentItem.modelData);
                    } else {
                        return;
                    }
                    event.accepted = true;
                }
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
            color: box.kaiki.noteColor
            font.family: box.kaiki.fontUI
            font.pixelSize: 11
        }
    }
}
