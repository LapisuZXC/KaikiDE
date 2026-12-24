import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

// Settings hub tab: the active theme's wallpapers, with import by dialog or drop.
SettingsSection {
    id: tab

    sectionId: "wallpapers"
    title: "Wallpapers"
    hint: "←↑↓→/hjkl move · Enter apply · I import · [ ] previous, next"

    property var wallpapers: []
    property int selectedIdx: 0
    // The path of the wallpaper in use, "" when the theme has none yet.
    property string current: ""
    // The selection starts on the wallpaper in use, each time the section shows.
    property bool selectCurrent: true
    readonly property int columns: 3

    function loadWallpapers() {
        kaiki.call("v1/assets.list", {}, function(res) {
            if (!tab || !res || !res.items) return;
            // The selection stays on its picture, wherever the new list has it.
            var picked = wallpapers[selectedIdx];
            var keep = !selectCurrent && picked ? picked.path : (res.current || "");
            var at = res.items.findIndex(function(w) { return w.path === keep; });
            tab.current = res.current || "";
            wallpapers = res.items;
            selectedIdx = Math.max(0, at);
            selectCurrent = false;
            wpGrid.positionViewAtIndex(selectedIdx, GridView.Contain);
        });
    }

    function importFileUrls(urls) {
        var paths = localPaths(urls);
        if (paths.length === 0) return;
        tab.statusMessage("Importing " + paths.length + " file(s)...", false);
        kaiki.call("v1/assets.import", { paths: paths }, function(res, err) {
            if (err) {
                tab.statusMessage("Import failed: " + err.message, true);
                return;
            }
            var okCount = (res && res.imported) ? res.imported.length : 0;
            var failCount = (res && res.failed) ? res.failed.length : 0;
            var msg = "Imported " + okCount + " wallpaper(s)";
            if (failCount > 0) msg += " · " + failCount + " failed";
            tab.statusMessage(msg, okCount === 0 && failCount > 0);
            tab.loadWallpapers();
        });
    }

    function applySelectedWallpaper() {
        if (selectedIdx < 0 || selectedIdx >= wallpapers.length) return;
        var item = wallpapers[selectedIdx];
        kaiki.call("v1/theme.set_wallpaper", { path: item.path }, function(res, err) {
            if (err) tab.statusMessage("Wallpaper error: " + err.message, true);
            else {
                tab.current = item.path;
                tab.statusMessage("Wallpaper set: " + item.name, false);
            }
        });
    }

    function cycleWallpaper(dir) {
        kaiki.call("v1/theme.wallpaper", { direction: dir }, function(res, err) {
            if (err) tab.statusMessage("Wallpaper error: " + err.message, true);
            else {
                if (res) tab.current = res.path;
                tab.statusMessage("Wallpaper: " + (res ? res.name : ""), false);
            }
        });
    }

    function moveGridSelection(delta) {
        var len = wallpapers.length;
        if (len === 0) return;
        selectedIdx = (selectedIdx + delta + len) % len;
        wpGrid.positionViewAtIndex(selectedIdx, GridView.Contain);
    }

    // The grid is the whole tab's focus: the arrows move its selection, and
    // the three buttons above it have their own keys.
    function handleKey(event) {
        switch (event.key) {
        case Qt.Key_Left: case Qt.Key_H: moveGridSelection(-1); break;
        case Qt.Key_Right: case Qt.Key_L: moveGridSelection(1); break;
        case Qt.Key_Up: case Qt.Key_K: moveGridSelection(-columns); break;
        case Qt.Key_Down: case Qt.Key_J: moveGridSelection(columns); break;
        case Qt.Key_Return: case Qt.Key_Enter: case Qt.Key_Space: applySelectedWallpaper(); break;
        case Qt.Key_I: wallpaperFileDialog.open(); break;
        case Qt.Key_BracketLeft: cycleWallpaper("prev"); break;
        case Qt.Key_BracketRight: cycleWallpaper("next"); break;
        default: return false;
        }
        return true;
    }

    // kaikid hashes every picture for the list, so it is read only while the
    // section shows.
    onVisibleChanged: {
        if (!visible) return;
        selectCurrent = true;
        loadWallpapers();
    }
    Component.onCompleted: if (visible) loadWallpapers()

    Connections {
        target: tab.kaiki
        function onEventReceived(topic, eventType) {
            if (!tab.visible) return;
            // A radius, a cursor or a font changes no wallpaper.
            if (topic === "theme" && (eventType === "ui_updated" || eventType === "fonts_updated")) return;
            // Another theme has its own wallpaper in use.
            if (topic === "theme" && eventType === "switched") tab.selectCurrent = true;
            if (topic === "theme" || topic === "assets") tab.loadWallpapers();
        }
        function onConnectedChanged() {
            if (tab.visible && tab.kaiki.connected) tab.loadWallpapers();
        }
    }

    FileDialog {
        id: wallpaperFileDialog
        title: "Import Wallpapers"
        fileMode: FileDialog.OpenFiles
        nameFilters: ["Images (*.png *.jpg *.jpeg *.webp)", "All files (*)"]
        onAccepted: tab.importFileUrls(selectedFiles)
    }

    DropArea {
        id: dropArea
        anchors.fill: parent
        z: 5
        onEntered: function(drag) { drag.accept(Qt.CopyAction); }
        onDropped: function(drop) {
            if (drop.hasUrls) tab.importFileUrls(drop.urls);
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 10

        Rectangle {
            Layout.fillWidth: true
            height: 38
            radius: kaiki.corner(10)
            color: dropArea.containsDrag ? kaiki.bg2 : kaiki.bg0
            border.width: dropArea.containsDrag ? 2 : 1
            border.color: dropArea.containsDrag ? kaiki.accent1 : kaiki.borderIn

            RowLayout {
                anchors.fill: parent
                anchors.margins: 8
                spacing: 6

                Text {
                    text: dropArea.containsDrag
                        ? "Release image files to import into active theme"
                        : "Drop images here or click + Import · " + tab.wallpapers.length + " available"
                    color: dropArea.containsDrag ? kaiki.accent1 : kaiki.fg1
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: dropArea.containsDrag
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                SettingButton {
                    kaiki: tab.kaiki
                    label: "+ Import"
                    implicitHeight: 24
                    padding: 9
                    radius: kaiki.corner(6)
                    fill: kaiki.bg2
                    on: hovered
                    textColor: kaiki.accent1
                    border.color: kaiki.accent1
                    onClicked: wallpaperFileDialog.open()
                }

                Repeater {
                    model: [
                        { label: "← Prev", dir: "prev" },
                        { label: "Next →", dir: "next" }
                    ]
                    delegate: SettingButton {
                        required property var modelData
                        kaiki: tab.kaiki
                        label: modelData.label
                        implicitWidth: 74
                        implicitHeight: 24
                        radius: kaiki.corner(6)
                        fill: kaiki.bg2
                        on: hovered
                        border.width: 0
                        onClicked: tab.cycleWallpaper(modelData.dir)
                    }
                }
            }
        }

        GridView {
            id: wpGrid
            Layout.fillWidth: true
            Layout.fillHeight: true
            clip: true
            cellWidth: Math.floor(width / tab.columns)
            cellHeight: 142
            model: tab.wallpapers

            delegate: Item {
                required property var modelData
                required property int index
                property bool isFocused: tab.selectedIdx === index
                readonly property bool inUse: modelData.path === tab.current
                width: wpGrid.cellWidth - 6
                height: wpGrid.cellHeight - 6

                Rectangle {
                    id: tile
                    anchors.fill: parent
                    radius: kaiki.corner(12)
                    color: kaiki.bg2

                    // Inset by what the rounded corner needs, so the picture
                    // stays inside the frame at any radius.
                    Image {
                        id: picture
                        anchors.fill: parent
                        anchors.margins: Math.max(3, Math.ceil(tile.radius * 0.3) + 1)
                        anchors.bottomMargin: 24
                        source: kaiki.fileUrl(modelData.path)
                        fillMode: Image.PreserveAspectCrop
                        asynchronous: true
                        sourceSize.width: 320
                        clip: true
                    }

                    // Selected and in use are two things: the frame follows
                    // the keyboard, this stays on the desktop's wallpaper.
                    Rectangle {
                        visible: inUse
                        anchors.left: picture.left
                        anchors.top: picture.top
                        anchors.margins: 6
                        width: inUseText.implicitWidth + 12
                        height: inUseText.implicitHeight + 6
                        radius: kaiki.corner(5)
                        color: kaiki.accent1

                        Text {
                            id: inUseText
                            anchors.centerIn: parent
                            text: "In use"
                            color: kaiki.accent1Fg
                            font.family: kaiki.fontUI
                            font.pixelSize: 11
                            font.bold: true
                        }
                    }

                    Item {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.bottom: parent.bottom
                        height: 24

                        Text {
                            id: sizeText
                            anchors.right: parent.right
                            anchors.rightMargin: 8
                            height: parent.height
                            verticalAlignment: Text.AlignVCenter
                            text: modelData.width + "×" + modelData.height
                            color: kaiki.noteColor
                            font.family: kaiki.fontUI
                            font.pixelSize: 11
                        }
                        Text {
                            anchors.left: parent.left
                            anchors.leftMargin: 8
                            anchors.right: sizeText.left
                            anchors.rightMargin: 8
                            height: parent.height
                            verticalAlignment: Text.AlignVCenter
                            textFormat: Text.PlainText
                            text: modelData.name
                            color: isFocused ? kaiki.accent1 : kaiki.fg1
                            Behavior on color { enabled: !isFocused; ColorAnimation { duration: kaiki.hoverMs } }
                            font.family: kaiki.fontUI
                            font.pixelSize: 11
                            font.bold: isFocused
                            elide: Text.ElideMiddle
                        }
                    }

                    // The frame is drawn last, over the picture, with a dark
                    // or light line inside it that parts it from any image.
                    Rectangle {
                        anchors.fill: parent
                        radius: tile.radius
                        color: "transparent"
                        border.width: isFocused ? 3 : 1
                        border.color: isFocused ? kaiki.accent1 : (wpMouse.containsMouse ? kaiki.fg1 : kaiki.borderIn)

                        Rectangle {
                            visible: isFocused
                            anchors.fill: parent
                            anchors.margins: 3
                            radius: Math.max(0, tile.radius - 3)
                            color: "transparent"
                            border.width: 1
                            border.color: kaiki.bg0
                        }
                    }

                    MouseArea {
                        id: wpMouse
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: {
                            tab.selectedIdx = index;
                            tab.applySelectedWallpaper();
                        }
                    }
                }
            }
        }
    }

    Rectangle {
        visible: dropArea.containsDrag
        anchors.fill: parent
        z: 6
        radius: kaiki.corner(12)
        color: Qt.rgba(0, 0, 0, 0.25)
        border.width: 2
        border.color: kaiki.accent1
    }
}
