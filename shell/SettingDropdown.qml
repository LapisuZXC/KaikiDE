import QtQuick

// A setting picked from a list too long for a row of buttons, each option
// with pictures: "Cursor  [arrow] Bibata-Modern-Ice ▾". It is one focus stop:
// Enter, Space or a click opens the list over the section, where the arrows
// (or j and k) move, Enter picks and Esc closes with nothing changed. Moving
// over a row never applies it.
Rectangle {
    id: dropdown

    required property var kaiki
    // The list is drawn over this item, not inside the pane that scrolls and
    // clips the row: the section.
    required property Item popupHost
    property string title: ""
    // [{ id, label, images: [url, ...], note }]; `images` and `note` may be absent.
    property var options: []
    property string value: ""
    // Marked in the list, and named beside the value when the value differs;
    // "" for none.
    property string defaultValue: ""
    // The field the setting writes, as the tab's `sources` name it, and
    // whether the user changed it: the title then carries the override dot.
    property string sourceKey: ""
    property bool overridden: false
    // SettingsSection collects the items that carry this as its focus stops.
    property bool settingFocusable: true
    readonly property bool open: popup.visible
    readonly property var current: optionOf(value)
    // Every row keeps room for as many pictures as the richest option has,
    // so the names line up.
    readonly property int imageSlots: options.reduce(function(n, o) { return Math.max(n, (o.images || []).length); }, 0)
    property int popupWidth: 380
    property int rowHeight: 36

    signal picked(string id)

    function indexOf(id) {
        for (var i = 0; i < options.length; i++) {
            if (options[i].id === id) return i;
        }
        return -1;
    }

    function optionOf(id) {
        var i = indexOf(id);
        return i >= 0 ? options[i] : null;
    }

    function show() {
        if (!enabled || options.length === 0) return;
        var host = popupHost, margin = 6, gap = 4;
        var at = dropdown.mapToItem(host, 0, 0);
        var full = Math.min(options.length, 9) * rowHeight + 10;
        var below = at.y + dropdown.height + gap;
        var roomBelow = host.height - margin - below, roomAbove = at.y - gap - margin;
        // Whole below the row, else whole above it, else on the side with
        // more room and as tall as that room: the list scrolls, and the row
        // cut at its edge says so.
        var down = full <= roomBelow || (full > roomAbove && roomBelow >= roomAbove);
        var h = Math.min(full, down ? roomBelow : roomAbove);
        var w = Math.min(popupWidth, host.width - 2 * margin);
        card.width = w;
        card.height = h;
        card.x = Math.max(margin, Math.min(at.x, host.width - margin - w));
        card.y = down ? below : at.y - gap - h;
        list.currentIndex = Math.max(0, indexOf(value));
        list.positionViewAtIndex(list.currentIndex, ListView.Center);
        popup.visible = true;
        popup.forceActiveFocus();
    }

    // The keyboard goes back to the row, unless the list closed because
    // something else took it (another section, another window).
    function close(refocus) {
        if (!popup.visible) return;
        popup.visible = false;
        if (refocus) dropdown.forceActiveFocus();
    }

    function pick(index) {
        var option = options[index];
        close(true);
        if (option && option.id !== value) dropdown.picked(option.id);
    }

    implicitWidth: row.implicitWidth + 20
    implicitHeight: 32
    radius: 8
    color: kaiki.bg0
    border.width: 1
    border.color: kaiki.borderIn

    onVisibleChanged: if (!visible) close(false)
    onEnabledChanged: if (!enabled) close(false)

    Keys.onPressed: function(event) {
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            show();
            event.accepted = true;
        }
    }

    MouseArea {
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: {
            dropdown.forceActiveFocus();
            dropdown.show();
        }
        onContainsMouseChanged: box.hovered = containsMouse
    }

    Row {
        id: row
        anchors.verticalCenter: parent.verticalCenter
        x: 10
        spacing: 8

        Text {
            anchors.verticalCenter: parent.verticalCenter
            textFormat: Text.PlainText
            text: dropdown.title
            color: dropdown.kaiki.fg0
            font.family: dropdown.kaiki.fontUI
            font.pixelSize: 11
            font.bold: true
        }

        SettingSourceDot {
            anchors.verticalCenter: parent.verticalCenter
            kaiki: dropdown.kaiki
            visible: dropdown.overridden
        }

        Rectangle {
            id: box
            property bool hovered: false

            anchors.verticalCenter: parent.verticalCenter
            width: boxRow.implicitWidth + 16
            height: 24
            radius: 6
            color: hovered || dropdown.open ? dropdown.kaiki.bg2 : dropdown.kaiki.bg1
            Behavior on color { ColorAnimation { duration: dropdown.kaiki.hoverMs } }
            border.width: 1
            border.color: dropdown.kaiki.borderIn

            Row {
                id: boxRow
                anchors.centerIn: parent
                spacing: 6

                Repeater {
                    // The first picture names the option; the list shows them all.
                    model: dropdown.current && dropdown.current.images ? dropdown.current.images.slice(0, 1) : []
                    delegate: Image {
                        required property string modelData
                        anchors.verticalCenter: parent.verticalCenter
                        width: 18
                        height: 18
                        source: modelData
                        fillMode: Image.PreserveAspectFit
                        asynchronous: true
                        mipmap: true
                    }
                }
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    // A value the list does not have is still what is set.
                    textFormat: Text.PlainText
                    text: dropdown.current ? dropdown.current.label : dropdown.value
                    color: dropdown.kaiki.accent1
                    font.family: dropdown.kaiki.fontUI
                    font.pixelSize: 12
                    font.bold: true
                }
                Text {
                    anchors.verticalCenter: parent.verticalCenter
                    text: "▾"
                    color: dropdown.kaiki.fg1
                    font.family: dropdown.kaiki.fontUI
                    font.pixelSize: 12
                }
            }
        }

        Text {
            anchors.verticalCenter: parent.verticalCenter
            visible: dropdown.defaultValue !== "" && dropdown.value !== dropdown.defaultValue
            textFormat: Text.PlainText
            text: "default " + dropdown.defaultValue
            color: dropdown.kaiki.muted
            font.family: dropdown.kaiki.fontUI
            font.pixelSize: 10
        }
    }

    SettingFocusRing {
        kaiki: dropdown.kaiki
        visible: dropdown.activeFocus
    }

    // The open list. It has the keyboard while it shows and uses every key,
    // so the section's arrows and the hub's Tab and digits wait until it closes.
    FocusScope {
        id: popup

        parent: dropdown.popupHost
        anchors.fill: parent
        z: 100
        visible: false

        onActiveFocusChanged: if (!activeFocus) dropdown.close(false)

        // The window closes on an Escape shortcut, which wins over a key
        // handler: the list claims the key first.
        Keys.onShortcutOverride: function(event) {
            event.accepted = event.key === Qt.Key_Escape;
        }
        Keys.onPressed: function(event) {
            event.accepted = true;
            if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
            var last = list.count - 1;
            switch (event.key) {
            case Qt.Key_Up: case Qt.Key_K: list.currentIndex = Math.max(0, list.currentIndex - 1); break;
            case Qt.Key_Down: case Qt.Key_J: list.currentIndex = Math.min(last, list.currentIndex + 1); break;
            case Qt.Key_PageUp: list.currentIndex = Math.max(0, list.currentIndex - 5); break;
            case Qt.Key_PageDown: list.currentIndex = Math.min(last, list.currentIndex + 5); break;
            case Qt.Key_Home: list.currentIndex = 0; break;
            case Qt.Key_End: list.currentIndex = last; break;
            case Qt.Key_Return: case Qt.Key_Enter: case Qt.Key_Space: dropdown.pick(list.currentIndex); break;
            case Qt.Key_Escape: dropdown.close(true); break;
            }
        }

        // A click beside the list closes it, and the wheel does not scroll
        // the pane away from under it.
        MouseArea {
            anchors.fill: parent
            acceptedButtons: Qt.AllButtons
            hoverEnabled: true
            onClicked: dropdown.close(true)
            onWheel: function(wheel) { wheel.accepted = true; }
        }

        Rectangle {
            id: card

            radius: Math.max(6, Math.min(dropdown.kaiki.uiRadius, 10))
            color: dropdown.kaiki.bg1
            border.width: 1
            border.color: dropdown.kaiki.accent1

            // Clicks between the rows are not clicks beside the list.
            MouseArea { anchors.fill: parent }

            ListView {
                id: list

                anchors.fill: parent
                anchors.margins: 5
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                highlightMoveDuration: 0
                model: dropdown.options

                delegate: Rectangle {
                    id: option

                    required property var modelData
                    required property int index
                    readonly property bool isCurrent: ListView.isCurrentItem
                    readonly property bool isValue: modelData.id === dropdown.value
                    readonly property string note: [modelData.note || "", modelData.id === dropdown.defaultValue ? "default" : ""].filter(function(s) { return s !== ""; }).join(" · ")

                    width: list.width
                    height: dropdown.rowHeight
                    radius: 6
                    color: isCurrent ? dropdown.kaiki.bg2 : "transparent"

                    Text {
                        id: mark
                        anchors.verticalCenter: parent.verticalCenter
                        x: 8
                        width: 10
                        text: option.isValue ? "●" : ""
                        color: dropdown.kaiki.accent1
                        font.family: dropdown.kaiki.fontUI
                        font.pixelSize: 10
                    }

                    Row {
                        id: images
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.left: mark.right
                        anchors.leftMargin: 6
                        width: dropdown.imageSlots * 30
                        spacing: 6

                        Repeater {
                            model: option.modelData.images || []
                            delegate: Image {
                                required property string modelData
                                width: 24
                                height: 24
                                source: modelData
                                fillMode: Image.PreserveAspectFit
                                asynchronous: true
                                mipmap: true
                            }
                        }
                    }

                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.left: images.right
                        anchors.leftMargin: dropdown.imageSlots > 0 ? 6 : 0
                        anchors.right: noteText.left
                        anchors.rightMargin: 8
                        textFormat: Text.PlainText
                        text: option.modelData.label
                        color: option.isValue ? dropdown.kaiki.accent1 : (option.isCurrent ? dropdown.kaiki.fg0 : dropdown.kaiki.fg1)
                        font.family: dropdown.kaiki.fontUI
                        font.pixelSize: 12
                        font.bold: option.isValue
                        elide: Text.ElideRight
                    }

                    Text {
                        id: noteText
                        anchors.verticalCenter: parent.verticalCenter
                        anchors.right: parent.right
                        anchors.rightMargin: 10
                        textFormat: Text.PlainText
                        text: option.note
                        color: dropdown.kaiki.muted
                        font.family: dropdown.kaiki.fontUI
                        font.pixelSize: 10
                    }

                    SettingFocusRing {
                        kaiki: dropdown.kaiki
                        visible: option.isCurrent
                    }

                    MouseArea {
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        // The pointer selects a row when it moves, not when
                        // the list scrolls a row under it.
                        onPositionChanged: list.currentIndex = option.index
                        onClicked: dropdown.pick(option.index)
                    }
                }
            }
        }
    }
}
