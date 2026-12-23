import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

// Settings hub tab: the active theme's wallpapers, with import by dialog or drop.
SettingsSection {
    id: tab

    sectionId: "wallpapers"
    title: "Wallpapers"
    hint: "←↑↓→/hjkl · Enter · I import · [ ] cycle"

    property var wallpapers: []
    property int selectedIdx: 0
    readonly property int columns: 3

    function loadWallpapers() {
        kaiki.call("v1/assets.list", {}, function(res) {
            if (res && res.items) {
                wallpapers = res.items;
                if (selectedIdx >= wallpapers.length) selectedIdx = 0;
            }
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
            else tab.statusMessage("Wallpaper set: " + item.name, false);
        });
    }

    function cycleWallpaper(dir) {
        kaiki.call("v1/theme.wallpaper", { direction: dir }, function(res, err) {
            if (err) tab.statusMessage("Wallpaper error: " + err.message, true);
            else tab.statusMessage("Wallpaper: " + (res ? res.name : ""), false);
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

    Component.onCompleted: loadWallpapers()

    Connections {
        target: tab.kaiki
        function onEventReceived(topic) {
            if (topic === "theme" || topic === "assets") tab.loadWallpapers();
        }
        function onConnectedChanged() {
            if (tab.kaiki.connected) tab.loadWallpapers();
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
            radius: Math.max(4, Math.min(kaiki.uiRadius, 10))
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
                    radius: 6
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
                        radius: 6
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
                width: wpGrid.cellWidth - 6
                height: wpGrid.cellHeight - 6

                Rectangle {
                    anchors.fill: parent
                    radius: Math.max(4, Math.min(kaiki.uiRadius, 12))
                    color: kaiki.bg0
                    border.width: (wpMouse.containsMouse || isFocused) ? 2 : 1
                    border.color: (wpMouse.containsMouse || isFocused) ? kaiki.accent1 : kaiki.borderIn
                    Behavior on border.color { enabled: !isFocused; ColorAnimation { duration: kaiki.hoverMs } }
                    clip: true

                    Image {
                        anchors.fill: parent
                        anchors.bottomMargin: 24
                        source: kaiki.fileUrl(modelData.path)
                        fillMode: Image.PreserveAspectCrop
                        asynchronous: true
                        sourceSize.width: 320
                    }

                    Rectangle {
                        anchors.left: parent.left
                        anchors.right: parent.right
                        anchors.bottom: parent.bottom
                        height: 24
                        color: kaiki.bg2

                        Text {
                            anchors.fill: parent
                            anchors.leftMargin: 6
                            anchors.rightMargin: 6
                            verticalAlignment: Text.AlignVCenter
                            textFormat: Text.PlainText
                            text: modelData.name + " (" + modelData.width + "×" + modelData.height + ")"
                            color: isFocused ? kaiki.accent1 : kaiki.fg1
                            Behavior on color { enabled: !isFocused; ColorAnimation { duration: kaiki.hoverMs } }
                            font.family: kaiki.fontUI
                            font.pixelSize: 10
                            font.bold: isFocused
                            elide: Text.ElideRight
                        }
                    }

                    MouseArea {
                        id: wpMouse
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onEntered: tab.selectedIdx = index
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
        radius: Math.max(4, Math.min(kaiki.uiRadius, 12))
        color: Qt.rgba(0, 0, 0, 0.25)
        border.width: 2
        border.color: kaiki.accent1
    }
}
