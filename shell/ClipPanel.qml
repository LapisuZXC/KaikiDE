import QtQuick
import QtQuick.Layouts
import QtQuick.Controls

ColumnLayout {
    id: panel
    property var kaiki: null
    property var shellRoot: null
    property var allItems: []
    property var filteredItems: []
    property int selectedIdx: 0
    // Small pictures by the entry they show; "" for one that is on its way or
    // that kaikid cannot draw. The list asks only for the rows it creates.
    property var thumbs: ({})
    // Wipe was clicked once and waits for the second click.
    property bool confirmWipe: false

    spacing: 10

    function loadClip() {
        if (!kaiki) return;
        kaiki.call("v1/clip.list", null, function(res, err) {
            // What is on screen stays until kaikid is back.
            if (err && !kaiki.connected) return;
            allItems = res || [];
            applyFilter();
        });
    }

    function loadThumb(entry) {
        const line = entry.raw_line;
        if (!kaiki || thumbs[line] !== undefined) return;
        thumbs[line] = "";
        kaiki.call("v1/clip.thumb", { raw_line: line }, function(res, err) {
            // The panel may be closed before its last pictures arrive.
            if (!panel) return;
            const next = Object.assign({}, panel.thumbs);
            // A lost connection says nothing about the picture: ask again later.
            if (err && !kaiki.connected) delete next[line];
            else next[line] = res ? res.data_uri : "";
            panel.thumbs = next;
        });
    }

    // "[[ binary data 38 KiB png 612x301 ]]" as a person would say it.
    function describe(entry) {
        if (!entry.is_image) return entry.preview || "";
        return (entry.dims || "").replace("x", "×") + " · " + (entry.format || "").toUpperCase() + " · " + (entry.size || "");
    }

    function applyFilter() {
        var q = searchField.text.trim().toLowerCase();
        if (!q) {
            filteredItems = allItems;
            selectedIdx = 0;
            return;
        }
        var out = [];
        for (var i = 0; i < allItems.length; i++) {
            var it = allItems[i];
            if ((it.preview || "").toLowerCase().indexOf(q) >= 0) out.push(it);
        }
        filteredItems = out;
        selectedIdx = 0;
    }

    function moveSelection(delta) {
        if (!filteredItems || filteredItems.length === 0) return;
        var len = filteredItems.length;
        selectedIdx = (selectedIdx + delta + len) % len;
        clipList.positionViewAtIndex(selectedIdx, ListView.Contain);
    }

    function copySelected() {
        if (!kaiki || !filteredItems || selectedIdx < 0 || selectedIdx >= filteredItems.length) return;
        kaiki.call("v1/clip.copy", { raw_line: filteredItems[selectedIdx].raw_line }, function(res, err) {
            // Nothing was copied: closing would say it was.
            if (err && !kaiki.connected) return;
            if (panel.shellRoot) panel.shellRoot.activePanel = "";
        });
    }

    // As in the theme panel: the rest of a double click falls into this pause
    // and is not taken for the second click.
    Timer {
        id: wipePause
        interval: Application.styleHints.mouseDoubleClickInterval
    }

    function askWipe() {
        if (!kaiki) return;
        if (!panel.confirmWipe) {
            panel.confirmWipe = true;
        } else if (!wipePause.running) {
            panel.confirmWipe = false;
            kaiki.call("v1/clip.wipe", null, function() { panel.loadClip(); });
            return;
        }
        wipePause.restart();
    }

    onKaikiChanged: {
        if (kaiki) loadClip();
    }

    Connections {
        target: panel.kaiki
        function onConnectedChanged() {
            if (panel.kaiki.connected) panel.loadClip();
        }
    }

    Component.onCompleted: searchField.forceActiveFocus()
    onActiveFocusChanged: {
        if (activeFocus) searchField.forceActiveFocus();
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        TextField {
            id: searchField
            Layout.fillWidth: true
            placeholderText: "Filter clipboard history... (↑↓ select · Enter copy)"
            placeholderTextColor: kaiki ? kaiki.noteColor : "#a4a4ae"
            color: kaiki ? kaiki.fg0 : "#ededf0"
            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
            font.pixelSize: 13
            background: Rectangle {
                radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
                color: kaiki ? kaiki.bg0 : "#09090b"
                border.width: 1
                border.color: searchField.activeFocus ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.borderIn : "#27272e")
            }
            onTextChanged: {
                panel.confirmWipe = false;
                panel.applyFilter();
            }
            // The window closes on an Escape shortcut, which wins over a key
            // handler: the open question claims the key first.
            Keys.onShortcutOverride: function(ev) { ev.accepted = ev.key === Qt.Key_Escape && panel.confirmWipe; }
            Keys.onUpPressed: function(ev) { panel.moveSelection(-1); ev.accepted = true; }
            Keys.onDownPressed: function(ev) { panel.moveSelection(1); ev.accepted = true; }
            Keys.onReturnPressed: function(ev) { panel.copySelected(); ev.accepted = true; }
            Keys.onEnterPressed: function(ev) { panel.copySelected(); ev.accepted = true; }
            Keys.onEscapePressed: function(ev) {
                if (panel.confirmWipe) panel.confirmWipe = false;
                else if (panel.shellRoot) panel.shellRoot.activePanel = "";
                ev.accepted = true;
            }
        }

        Rectangle {
            id: wipeButton
            readonly property bool hot: wipeM.containsMouse || panel.confirmWipe
            width: 82; height: 34; radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
            color: wipeButton.hot ? (kaiki ? kaiki.err : "#cf8c8c") : (kaiki ? kaiki.bg2 : "#19191e")
            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
            border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
            Text { anchors.centerIn: parent; text: panel.confirmWipe ? "Wipe all?" : "Wipe"; color: wipeButton.hot ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
            MouseArea {
                id: wipeM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                onClicked: panel.askWipe()
            }
        }
    }

    ListView {
        id: clipList
        Layout.fillWidth: true
        Layout.fillHeight: true
        clip: true
        spacing: 6
        model: panel.filteredItems

        delegate: Rectangle {
            required property var modelData
            required property int index
            property bool isFocused: panel.selectedIdx === index
            width: clipList.width
            height: modelData.is_image ? 76 : 42
            Component.onCompleted: if (modelData.is_image) panel.loadThumb(modelData)
            radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
            color: (rowM.containsMouse || isFocused) ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b")
            Behavior on color { enabled: !isFocused; ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
            border.width: isFocused ? 2 : 1
            border.color: (rowM.containsMouse || isFocused) ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.borderIn : "#27272e")
            Behavior on border.color { enabled: !isFocused; ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }

            RowLayout {
                anchors.fill: parent
                anchors.margins: 8
                spacing: 8

                Item {
                    visible: !!modelData.is_image
                    Layout.preferredWidth: 104
                    Layout.preferredHeight: 60

                    Text {
                        anchors.centerIn: parent
                        visible: thumb.status !== Image.Ready
                        text: "IMG"
                        color: kaiki ? kaiki.accent2 : "#8e9099"
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                        font.bold: true
                    }
                    Image {
                        id: thumb
                        anchors.fill: parent
                        source: panel.thumbs[modelData.raw_line] || ""
                        // A picture smaller than the box keeps its own size.
                        fillMode: sourceSize.width <= width && sourceSize.height <= height ? Image.Pad : Image.PreserveAspectFit
                        asynchronous: true
                        smooth: true
                        mipmap: true
                    }
                }

                Text {
                    textFormat: Text.PlainText
                    text: panel.describe(modelData)
                    color: kaiki ? kaiki.fg0 : "#ededf0"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 12
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                Rectangle {
                    width: 24; height: 24; radius: 5; z: 2
                    color: delClipM.containsMouse ? (kaiki ? kaiki.err : "#cf8c8c") : "transparent"
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    Text { anchors.centerIn: parent; text: "✕"; color: delClipM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.muted : "#666670"); font.pixelSize: 11; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                    MouseArea {
                        id: delClipM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                        onClicked: {
                            if (!kaiki) return;
                            kaiki.call("v1/clip.delete", { raw_line: modelData.raw_line }, function() { panel.loadClip(); });
                        }
                    }
                }
            }

            MouseArea {
                id: rowM
                anchors.fill: parent
                anchors.rightMargin: 36
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onEntered: panel.selectedIdx = index
                onClicked: {
                    panel.selectedIdx = index;
                    panel.copySelected();
                }
            }
        }
    }
}
