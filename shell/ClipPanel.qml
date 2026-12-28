import QtQuick
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var kaiki
    required property var shellRoot
    property var allItems: []
    property var filteredItems: []
    property int selectedIdx: 0
    // The history was read once: an empty list then means there is none.
    property bool loaded: false
    // Small pictures by the entry they show; "" for one that is on its way or
    // that kaikid cannot draw. The list asks only for the rows it creates.
    property var thumbs: ({})
    // Wipe was clicked once and waits for the second click.
    property bool confirmWipe: false

    spacing: 10

    function loadClip() {
        kaiki.call("v1/clip.list", null, function(res, err) {
            if (err) {
                // What is on screen stays until kaikid is back.
                if (kaiki.connected) status.say("The history cannot be read: " + err.message, true);
                return;
            }
            allItems = res || [];
            loaded = true;
            // The rows are the same list read again: the keyboard stays put.
            applyFilter(selectedIdx);
        });
    }

    function loadThumb(entry) {
        const line = entry.raw_line;
        if (thumbs[line] !== undefined) return;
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

    // Shows what the field asks for, with the selection on `index` or on the
    // last row before it.
    function applyFilter(index) {
        const q = searchField.text.trim().toLowerCase();
        filteredItems = q === "" ? allItems : allItems.filter(function(it) {
            return (it.preview || "").toLowerCase().indexOf(q) >= 0;
        });
        select(Math.max(0, Math.min(index, filteredItems.length - 1)));
    }

    function select(index) {
        selectedIdx = index;
        clipList.positionViewAtIndex(index, ListView.Contain);
    }

    function moveSelection(delta) {
        const len = filteredItems.length;
        if (len > 0) select((selectedIdx + delta + len) % len);
    }

    // A page stops at the ends, where a step goes round.
    function movePage(direction) {
        const page = Math.max(1, Math.floor(clipList.height / 48) - 1);
        select(Math.max(0, Math.min(selectedIdx + direction * page, filteredItems.length - 1)));
    }

    function copySelected() {
        const entry = filteredItems[selectedIdx];
        if (!entry) return;
        kaiki.call("v1/clip.copy", { raw_line: entry.raw_line }, function(res, err) {
            // Nothing was copied: closing would say it was.
            if (err) status.say("Not copied: " + err.message, true);
            else panel.shellRoot.activePanel = "";
        });
    }

    function deleteEntry(entry) {
        if (!entry) return;
        kaiki.call("v1/clip.delete", { raw_line: entry.raw_line }, function(res, err) {
            status.say(err ? "Not deleted: " + err.message : "", true);
            panel.loadClip();
        });
    }

    // As in the theme panel: the rest of a double click falls into this pause
    // and is not taken for the second click.
    Timer {
        id: wipePause
        interval: Application.styleHints.mouseDoubleClickInterval
    }

    function askWipe() {
        if (!panel.confirmWipe) {
            panel.confirmWipe = true;
        } else if (!wipePause.running) {
            panel.confirmWipe = false;
            kaiki.call("v1/clip.wipe", null, function(res, err) {
                status.say(err ? "Not wiped: " + err.message : "", true);
                panel.loadClip();
            });
            searchField.forceActiveFocus();
            return;
        }
        wipePause.restart();
    }

    Connections {
        target: panel.kaiki
        function onConnectedChanged() {
            if (panel.kaiki.connected) panel.loadClip();
        }
    }

    Component.onCompleted: {
        searchField.forceActiveFocus();
        loadClip();
    }
    onActiveFocusChanged: {
        if (activeFocus) searchField.forceActiveFocus();
    }

    // The open question claims Escape before the window closes on it, whether
    // the field or the button has the keyboard.
    Keys.onShortcutOverride: function(event) { event.accepted = event.key === Qt.Key_Escape && panel.confirmWipe; }
    Keys.onEscapePressed: panel.confirmWipe = false

    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        PanelField {
            id: searchField
            Layout.fillWidth: true
            kaiki: panel.kaiki
            placeholderText: "Filter clipboard history"
            onTextChanged: {
                panel.confirmWipe = false;
                panel.applyFilter(0);
            }
            Keys.onPressed: function(event) {
                switch (event.key) {
                case Qt.Key_Up: panel.moveSelection(-1); break;
                case Qt.Key_Down: panel.moveSelection(1); break;
                case Qt.Key_PageUp: panel.movePage(-1); break;
                case Qt.Key_PageDown: panel.movePage(1); break;
                case Qt.Key_Return:
                case Qt.Key_Enter: panel.copySelected(); break;
                case Qt.Key_Delete:
                    // Delete alone edits the text.
                    if (!(event.modifiers & Qt.ShiftModifier)) return;
                    if (!event.isAutoRepeat) panel.deleteEntry(panel.filteredItems[panel.selectedIdx]);
                    break;
                default: return;
                }
                event.accepted = true;
            }
        }

        SettingButton {
            kaiki: panel.kaiki
            Layout.preferredWidth: 88
            Layout.preferredHeight: searchField.implicitHeight
            activeFocusOnTab: true
            danger: true
            asking: panel.confirmWipe
            label: panel.confirmWipe ? "Wipe all?" : "Wipe"
            onClicked: panel.askWipe()
            // Left with the question open: the next press asks anew.
            onActiveFocusChanged: if (!activeFocus) panel.confirmWipe = false
        }
    }

    ListView {
        id: clipList
        Layout.fillWidth: true
        Layout.fillHeight: true
        clip: true
        spacing: 6
        model: panel.filteredItems

        SettingScrollMark {
            id: mark
            kaiki: panel.kaiki
            pane: clipList
        }

        Text {
            anchors.centerIn: parent
            visible: panel.loaded && clipList.count === 0
            text: panel.allItems.length === 0 ? "Nothing has been copied yet" : "Nothing matches"
            color: panel.kaiki.noteColor
            font.family: panel.kaiki.fontUI
            font.pixelSize: 12
        }

        delegate: PanelRow {
            id: entry
            required property var modelData
            required property int index
            kaiki: panel.kaiki
            current: panel.selectedIdx === index
            width: clipList.width - (mark.visible ? 8 : 0)
            height: modelData.is_image ? 76 : 42
            Component.onCompleted: if (modelData.is_image) panel.loadThumb(modelData)
            onEntered: panel.selectedIdx = index
            onClicked: {
                panel.selectedIdx = index;
                panel.copySelected();
            }

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 12
                anchors.rightMargin: 10
                spacing: 8

                Item {
                    visible: !!entry.modelData.is_image
                    Layout.preferredWidth: 104
                    Layout.preferredHeight: 60

                    Text {
                        anchors.centerIn: parent
                        visible: thumb.status !== Image.Ready
                        text: "IMG"
                        color: panel.kaiki.accent2
                        font.family: panel.kaiki.fontUI
                        font.pixelSize: 11
                        font.bold: true
                    }
                    Image {
                        id: thumb
                        anchors.fill: parent
                        source: panel.thumbs[entry.modelData.raw_line] || ""
                        // A picture smaller than the box keeps its own size.
                        fillMode: sourceSize.width <= width && sourceSize.height <= height ? Image.Pad : Image.PreserveAspectFit
                        asynchronous: true
                        smooth: true
                        mipmap: true
                    }
                }

                Text {
                    textFormat: Text.PlainText
                    text: panel.describe(entry.modelData)
                    color: panel.kaiki.fg0
                    font.family: panel.kaiki.fontUI
                    font.pixelSize: 12
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                PanelCross {
                    kaiki: panel.kaiki
                    onClicked: panel.deleteEntry(entry.modelData)
                }
            }
        }
    }

    PanelStatus {
        id: status
        Layout.fillWidth: true
        kaiki: panel.kaiki
        hint: panel.confirmWipe ? "Press Wipe again to empty the whole history · Esc cancel"
                                : "↑↓ select · Enter copy · Shift+Del delete · Tab to Wipe · Esc close"
    }
}
