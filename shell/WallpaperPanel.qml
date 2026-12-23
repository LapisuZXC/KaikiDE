import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

ColumnLayout {
    id: panel
    property var kaiki: null
    property var shellRoot: null
    property int currentTab: 0
    property var wallpapers: []
    property int selectedIdx: 0
    property string statusMsg: ""
    property bool statusIsError: false

    focus: true
    spacing: 10

    FileDialog {
        id: wallpaperFileDialog
        title: "Import Wallpapers"
        fileMode: FileDialog.OpenFiles
        nameFilters: ["Images (*.png *.jpg *.jpeg *.webp)", "All files (*)"]
        onAccepted: panel.importFileUrls(selectedFiles)
    }

    function setStatus(msg, isError) {
        panel.statusMsg = msg;
        panel.statusIsError = !!isError;
    }

    function loadWallpapers() {
        if (!kaiki) return;
        kaiki.call("v1/assets.list", {}, function(res) {
            if (res && res.items) {
                wallpapers = res.items;
                if (selectedIdx >= wallpapers.length) selectedIdx = 0;
            }
        });
    }

    function importFileUrls(urls) {
        if (!kaiki || !urls || urls.length === 0) return;
        var paths = [];
        for (var i = 0; i < urls.length; i++) {
            var u = urls[i].toString();
            if (u.indexOf("file://") === 0) {
                paths.push(decodeURIComponent(u.slice(7)));
            } else if (u.indexOf("/") === 0) {
                paths.push(u);
            }
        }
        if (paths.length === 0) return;
        panel.setStatus("Importing " + paths.length + " file(s)...", false);
        kaiki.call("v1/assets.import", { paths: paths }, function(res, err) {
            if (err) {
                panel.setStatus("Import failed: " + err.message, true);
                return;
            }
            var okCount = (res && res.imported) ? res.imported.length : 0;
            var failCount = (res && res.failed) ? res.failed.length : 0;
            var msg = "Imported " + okCount + " wallpaper(s)";
            if (failCount > 0) {
                msg += " · " + failCount + " failed";
            }
            panel.setStatus(msg, okCount === 0 && failCount > 0);
            panel.loadWallpapers();
        });
    }

    function applySelectedWallpaper() {
        if (!kaiki || !wallpapers || selectedIdx < 0 || selectedIdx >= wallpapers.length) return;
        var item = wallpapers[selectedIdx];
        kaiki.call("v1/theme.set_wallpaper", { path: item.path }, function(res, err) {
            if (err) {
                panel.setStatus("Wallpaper error: " + err.message, true);
            } else {
                panel.setStatus("Wallpaper set: " + item.name, false);
            }
        });
    }

    function cycleWallpaper(dir) {
        if (!kaiki) return;
        kaiki.call("v1/theme.wallpaper", { direction: dir }, function(res, err) {
            if (err) {
                panel.setStatus("Wallpaper error: " + err.message, true);
            } else {
                panel.setStatus("Wallpaper: " + (res ? res.name : ""), false);
            }
        });
    }

    function moveGridSelection(delta) {
        if (!wallpapers || wallpapers.length === 0) return;
        var len = wallpapers.length;
        selectedIdx = (selectedIdx + delta + len) % len;
        wpGrid.positionViewAtIndex(selectedIdx, GridView.Contain);
    }

    // Sends only the changed field. kaikid merges it into the file on disk, so
    // a second click made before the first one's event arrives cannot undo it.
    function sendAnimUpdate(patch) {
        if (!kaiki) return;
        var themeTag = kaiki.themeShort || kaiki.themeId || "theme";
        panel.setStatus("Applying animations for " + themeTag + "...", false);
        kaiki.call("v1/anim.set", patch, function(res, err) {
            if (err) {
                panel.setStatus("Anim error: " + err.message, true);
                return;
            }
            var cfg = (res && res.config) ? res.config : (kaiki.animConfig || {});
            // The reply is the merged config; showing it now keeps the buttons
            // true while the anim event and its status round trip are in flight.
            if (res && res.config) kaiki.animConfig = res.config;
            var applyRes = (res && res.apply) ? res.apply : null;
            var reloaded = !!(applyRes && applyRes.reloaded);
            var eff = (applyRes && applyRes.resolution && applyRes.resolution.effective_engine)
                ? applyRes.resolution.effective_engine
                : (kaiki.animEffective || cfg.engine || "auto");
            var stateText = reloaded ? ("Applied for " + themeTag + " (Hyprland reloaded)") : ("Saved for " + themeTag);
            panel.setStatus(
                stateText + " · " + eff + " · " + cfg.window_style + " · blur " + (cfg.blur_enabled ? "ON" : "OFF"),
                false
            );
        });
    }

    function resetAnimToThemeDefault() {
        if (!kaiki) return;
        var themeTag = kaiki.themeShort || kaiki.themeId || "theme";
        panel.setStatus("Resetting animations for " + themeTag + " to theme default...", false);
        kaiki.call("v1/anim.set", { reset_theme: true }, function(res, err) {
            if (err) {
                panel.setStatus("Reset error: " + err.message, true);
                return;
            }
            var cfg = (res && res.config) ? res.config : ({});
            var styleName = cfg.window_style || "default";
            panel.setStatus("Restored theme default for " + themeTag + " · " + styleName, false);
        });
    }

    // Sends only the changed block and field; kaikid merges it. The clock's
    // look is saved per theme, the watermark and both on/off switches are not.
    function sendOverlayUpdate(clockPatch, activatePatch) {
        if (!kaiki) return;
        var themeTag = kaiki.themeShort || kaiki.themeId || "theme";
        var patch = {};
        if (clockPatch) patch.clock = clockPatch;
        if (activatePatch) patch.activate_linux = activatePatch;
        var perTheme = !!(clockPatch && clockPatch.enabled === undefined);
        panel.setStatus("Updating overlay...", false);
        kaiki.call("v1/overlay.set", patch, function(res, err) {
            if (err) {
                panel.setStatus("Overlay error: " + err.message, true);
                return;
            }
            if (res && res.clock) kaiki.overlayConfig = res;
            panel.setStatus(perTheme ? ("Clock saved for " + themeTag) : "Overlay saved", false);
        });
    }

    function resetOverlayToThemeDefault() {
        if (!kaiki) return;
        var themeTag = kaiki.themeShort || kaiki.themeId || "theme";
        panel.setStatus("Resetting clock for " + themeTag + " to theme default...", false);
        kaiki.call("v1/overlay.set", { reset_theme: true }, function(res, err) {
            if (err) {
                panel.setStatus("Overlay reset error: " + err.message, true);
                return;
            }
            var styleName = (res && res.clock && res.clock.style) ? res.clock.style : "default";
            panel.setStatus("Restored clock default for " + themeTag + " · " + styleName, false);
        });
    }

    onKaikiChanged: {
        if (kaiki) loadWallpapers();
    }

    Connections {
        target: panel.kaiki
        function onEventReceived(topic) {
            if (topic === "theme" || topic === "assets") {
                panel.loadWallpapers();
            }
        }
    }

    Keys.onPressed: function(event) {
        if (currentTab === 3 && fontsTab.searchActive) {
            return;
        }
        if (event.key === Qt.Key_1) {
            currentTab = 0; event.accepted = true; return;
        } else if (event.key === Qt.Key_2) {
            currentTab = 1; event.accepted = true; return;
        } else if (event.key === Qt.Key_3) {
            currentTab = 2; event.accepted = true; return;
        } else if (event.key === Qt.Key_4) {
            currentTab = 3; event.accepted = true; return;
        } else if (event.key === Qt.Key_Tab) {
            currentTab = (currentTab + 1) % 4; event.accepted = true; return;
        } else if (event.key === Qt.Key_Backtab) {
            currentTab = (currentTab + 3) % 4; event.accepted = true; return;
        } else if (event.key === Qt.Key_Escape) {
            if (shellRoot) shellRoot.activePanel = "";
            event.accepted = true;
            return;
        } else if (currentTab === 3 && event.key === Qt.Key_I) {
            fontsTab.openImportDialog(); event.accepted = true; return;
        }
        if (currentTab !== 0) return;

        if (event.key === Qt.Key_Left || event.key === Qt.Key_H) {
            moveGridSelection(-1); event.accepted = true;
        } else if (event.key === Qt.Key_Right || event.key === Qt.Key_L) {
            moveGridSelection(1); event.accepted = true;
        } else if (event.key === Qt.Key_Up || event.key === Qt.Key_K) {
            moveGridSelection(-3); event.accepted = true;
        } else if (event.key === Qt.Key_Down || event.key === Qt.Key_J) {
            moveGridSelection(3); event.accepted = true;
        } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            applySelectedWallpaper(); event.accepted = true;
        } else if (event.key === Qt.Key_I) {
            wallpaperFileDialog.open(); event.accepted = true;
        } else if (event.key === Qt.Key_BracketLeft) {
            cycleWallpaper("prev"); event.accepted = true;
        } else if (event.key === Qt.Key_BracketRight) {
            cycleWallpaper("next"); event.accepted = true;
        }
    }

    // Tab bar
    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        Repeater {
            model: ["Wallpapers", "Animations", "Clock & Overlay", "Fonts"]
            delegate: Rectangle {
                required property string modelData
                required property int index
                height: 32
                implicitWidth: tabTxt.implicitWidth + 24
                radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
                color: panel.currentTab === index
                    ? (kaiki ? kaiki.accent1 : "#dcdcde")
                    : (tabMouse.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b"))
                border.width: 1
                border.color: kaiki ? kaiki.borderIn : "#27272e"

                Text {
                    id: tabTxt
                    anchors.centerIn: parent
                    text: (index + 1) + ". " + modelData
                    color: panel.currentTab === index ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 12
                    font.bold: true
                }

                MouseArea {
                    id: tabMouse
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: panel.currentTab = index
                }
            }
        }

        Item { Layout.fillWidth: true }

        Text {
            text: panel.currentTab === 0
                ? "1-4/Tab · ↑↓←→/hjkl · Enter · I import"
                : (panel.currentTab === 3 ? "1-4/Tab · I import · Esc close" : "1-4/Tab · Esc close")
            color: kaiki ? kaiki.muted : "#666670"
            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
            font.pixelSize: 11
        }
    }

    // Tab 0: Wallpapers grid + native FileDialog + full-area DropArea
    Item {
        visible: panel.currentTab === 0
        Layout.fillWidth: true
        Layout.fillHeight: true

        DropArea {
            id: dropArea
            anchors.fill: parent
            z: 5

            onEntered: function(drag) {
                drag.accept(Qt.CopyAction);
            }

            onDropped: function(drop) {
                if (!drop.hasUrls) return;
                panel.importFileUrls(drop.urls);
            }
        }

        ColumnLayout {
            anchors.fill: parent
            spacing: 10

            Rectangle {
                Layout.fillWidth: true
                height: 38
                radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
                color: dropArea.containsDrag ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b")
                border.width: dropArea.containsDrag ? 2 : 1
                border.color: dropArea.containsDrag ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.borderIn : "#27272e")

                RowLayout {
                    anchors.fill: parent
                    anchors.margins: 8
                    spacing: 6

                    Text {
                        text: dropArea.containsDrag
                            ? "Release image files to import into active theme"
                            : "Drop images here or click + Import · " + panel.wallpapers.length + " available"
                        color: dropArea.containsDrag ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.fg1 : "#a4a4ae")
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                        font.bold: dropArea.containsDrag
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }

                    Rectangle {
                        implicitWidth: importTxt.implicitWidth + 18
                        height: 24
                        radius: 6
                        color: importMouse.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        border.width: 1
                        border.color: kaiki ? kaiki.accent1 : "#dcdcde"

                        Text {
                            id: importTxt
                            anchors.centerIn: parent
                            text: "+ Import"
                            color: importMouse.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.accent1 : "#dcdcde")
                            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                            font.pixelSize: 11
                            font.bold: true
                        }

                        MouseArea {
                            id: importMouse
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: wallpaperFileDialog.open()
                        }
                    }

                    Repeater {
                        model: [
                            { label: "← Prev", dir: "prev" },
                            { label: "Next →", dir: "next" }
                        ]
                        delegate: Rectangle {
                            required property var modelData
                            width: 74
                            height: 24
                            radius: 6
                            color: wpNavMouse.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
                            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }

                            Text {
                                anchors.centerIn: parent
                                text: modelData.label
                                color: wpNavMouse.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                                Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                                font.pixelSize: 11
                                font.bold: true
                            }

                            MouseArea {
                                id: wpNavMouse
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: panel.cycleWallpaper(modelData.dir)
                            }
                        }
                    }
                }
            }

            GridView {
                id: wpGrid
                Layout.fillWidth: true
                Layout.fillHeight: true
                clip: true
                cellWidth: Math.floor(width / 3)
                cellHeight: 142
                model: panel.wallpapers

                delegate: Item {
                    required property var modelData
                    required property int index
                    property bool isFocused: panel.selectedIdx === index
                    width: wpGrid.cellWidth - 6
                    height: wpGrid.cellHeight - 6

                    Rectangle {
                        anchors.fill: parent
                        radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 10, 12))
                        color: kaiki ? kaiki.bg0 : "#09090b"
                        border.width: (wpMouse.containsMouse || isFocused) ? 2 : 1
                        border.color: (wpMouse.containsMouse || isFocused) ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.borderIn : "#27272e")
                        Behavior on border.color { enabled: !isFocused; ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        clip: true

                        Image {
                            anchors.fill: parent
                            anchors.bottomMargin: 24
                            source: "file://" + modelData.path
                            fillMode: Image.PreserveAspectCrop
                            asynchronous: true
                            sourceSize.width: 320
                        }

                        Rectangle {
                            anchors.left: parent.left
                            anchors.right: parent.right
                            anchors.bottom: parent.bottom
                            height: 24
                            color: kaiki ? kaiki.bg2 : "#19191e"

                            Text {
                                anchors.fill: parent
                                anchors.leftMargin: 6
                                anchors.rightMargin: 6
                                verticalAlignment: Text.AlignVCenter
                                text: modelData.name + " (" + modelData.width + "×" + modelData.height + ")"
                                color: isFocused ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.fg1 : "#a4a4ae")
                                Behavior on color { enabled: !isFocused; ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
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
                            onEntered: panel.selectedIdx = index
                            onClicked: {
                                panel.selectedIdx = index;
                                panel.applySelectedWallpaper();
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
            radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 10, 12))
            color: Qt.rgba(0, 0, 0, 0.25)
            border.width: 2
            border.color: kaiki ? kaiki.accent1 : "#dcdcde"
        }
    }

    // Tab 1: Animations
    Flickable {
        id: animTab
        visible: panel.currentTab === 1
        Layout.fillWidth: true
        Layout.fillHeight: true
        contentHeight: animCol.implicitHeight
        clip: true

        readonly property bool isNative: !!(kaiki && kaiki.animEffective === "native")
        readonly property string curIntensity: (kaiki && kaiki.animConfig && kaiki.animConfig.intensity) ? kaiki.animConfig.intensity : "full"

        ColumnLayout {
            id: animCol
            width: parent.width
            spacing: 12

            RowLayout {
                Layout.fillWidth: true
                spacing: 10

                Text {
                    text: "Theme: " + (kaiki ? kaiki.themeShort : "") + " · Active: " + (kaiki ? kaiki.animEffective : "?") + " · Plugin: " + (kaiki && kaiki.pluginLoaded ? "yes" : "no")
                    color: kaiki ? kaiki.accent1 : "#dcdcde"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 12
                    font.bold: true
                }

                Text {
                    visible: !!(kaiki && kaiki.animFallbackReason !== "")
                    text: "(" + (kaiki ? kaiki.animFallbackReason : "") + ")"
                    color: kaiki ? kaiki.warn : "#cfc096"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 11
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                Item {
                    visible: !(kaiki && kaiki.animFallbackReason !== "")
                    Layout.fillWidth: true
                }

                Rectangle {
                    implicitWidth: animDefTxt.implicitWidth + 20
                    height: 28
                    radius: 8
                    color: animDefM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    border.width: 1
                    border.color: kaiki ? kaiki.borderIn : "#27272e"

                    Text {
                        id: animDefTxt
                        anchors.centerIn: parent
                        text: "Theme Default"
                        color: kaiki ? kaiki.accent1 : "#dcdcde"
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                        font.bold: true
                    }

                    MouseArea {
                        id: animDefM
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: panel.resetAnimToThemeDefault()
                    }
                }
            }

            Text {
                text: "Saved per theme — switching themes restores each theme's animation preset."
                color: kaiki ? kaiki.muted : "#666670"
                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                font.pixelSize: 10
            }

            Text { text: "Engine"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
            Flow {
                Layout.fillWidth: true
                spacing: 8
                Repeater {
                    model: ["auto", "hyprimate", "native"]
                    delegate: Rectangle {
                        required property string modelData
                        property bool selected: kaiki && kaiki.animConfig && kaiki.animConfig.engine === modelData
                        width: engLbl.implicitWidth + 22
                        height: 30
                        radius: 8
                        color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (engM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b"))
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        border.width: 1
                        border.color: kaiki ? kaiki.borderIn : "#27272e"
                        Text { id: engLbl; anchors.centerIn: parent; text: modelData; color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: parent.selected; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                        MouseArea { id: engM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendAnimUpdate({ engine: modelData }) }
                    }
                }
            }

            RowLayout {
                spacing: 8
                Text { text: "Window Style"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
                Text {
                    text: animTab.isNative ? "(hyprimate only — switch Engine from native)" : "(hyprimate physics shader)"
                    color: animTab.isNative ? (kaiki ? kaiki.warn : "#cfc096") : (kaiki ? kaiki.muted : "#666670")
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 10
                }
            }
            Flow {
                Layout.fillWidth: true
                spacing: 8
                opacity: animTab.isNative ? 0.5 : 1.0
                Repeater {
                    model: ["liquid", "cloth", "paper", "bubble", "smoke", "swarm", "construction", "burn"]
                    delegate: Rectangle {
                        required property string modelData
                        property bool selected: kaiki && kaiki.animConfig && kaiki.animConfig.window_style === modelData
                        width: styleLbl.implicitWidth + 22
                        height: 30
                        radius: 8
                        color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (stM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b"))
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        border.width: 1
                        border.color: kaiki ? kaiki.borderIn : "#27272e"
                        Text { id: styleLbl; anchors.centerIn: parent; text: modelData; color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: parent.selected; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                        MouseArea { id: stM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendAnimUpdate({ window_style: modelData }) }
                    }
                }
            }

            RowLayout {
                spacing: 8
                Text { text: "Intensity"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
                Text { text: "(full: physics + shimmer · reduced: softer · minimal: fastest; notifications follow it)"; color: kaiki ? kaiki.muted : "#666670"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 10 }
            }
            Flow {
                Layout.fillWidth: true
                spacing: 8
                Repeater {
                    model: ["full", "reduced", "minimal"]
                    delegate: Rectangle {
                        required property string modelData
                        property bool selected: kaiki && kaiki.animConfig && kaiki.animConfig.intensity === modelData
                        width: intLbl.implicitWidth + 22
                        height: 30
                        radius: 8
                        color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (intM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b"))
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        border.width: 1
                        border.color: kaiki ? kaiki.borderIn : "#27272e"
                        Text { id: intLbl; anchors.centerIn: parent; text: modelData; color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: parent.selected; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                        MouseArea { id: intM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendAnimUpdate({ intensity: modelData }) }
                    }
                }
            }

            RowLayout {
                spacing: 8
                Text { text: "Speed"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
                Text { text: "(Hyprland workspace, window & layer curve speed; notification motion too)"; color: kaiki ? kaiki.muted : "#666670"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 10 }
            }
            Flow {
                Layout.fillWidth: true
                spacing: 8
                Repeater {
                    model: ["fast", "normal", "smooth"]
                    delegate: Rectangle {
                        required property string modelData
                        property bool selected: kaiki && kaiki.animConfig && kaiki.animConfig.speed === modelData
                        width: spdLbl.implicitWidth + 22
                        height: 30
                        radius: 8
                        color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (spdM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b"))
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        border.width: 1
                        border.color: kaiki ? kaiki.borderIn : "#27272e"
                        Text { id: spdLbl; anchors.centerIn: parent; text: modelData; color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: parent.selected; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                        MouseArea { id: spdM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendAnimUpdate({ speed: modelData }) }
                    }
                }
            }

            Text { text: "Effects & Physics"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
            Flow {
                Layout.fillWidth: true
                spacing: 10

                Rectangle {
                    property bool active: !!(kaiki && kaiki.animConfig && kaiki.animConfig.drag_enabled)
                    property bool gatedOut: animTab.curIntensity === "minimal"
                    implicitWidth: dragLbl.implicitWidth + 24; height: 32; radius: 8
                    opacity: gatedOut ? 0.55 : 1.0
                    color: active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text {
                        id: dragLbl
                        anchors.centerIn: parent
                        text: "Drag Physics: " + (parent.active ? "ON" : "OFF") + (parent.gatedOut ? " (off in minimal)" : "")
                        color: parent.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true
                    }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendAnimUpdate({ drag_enabled: !parent.active }) }
                }

                Rectangle {
                    property bool active: !!(kaiki && kaiki.animConfig && kaiki.animConfig.blur_enabled)
                    implicitWidth: blurLbl.implicitWidth + 24; height: 32; radius: 8
                    color: active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text {
                        id: blurLbl
                        anchors.centerIn: parent
                        text: "Blur (Kitty & Layers): " + (parent.active ? "ON" : "OFF")
                        color: parent.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true
                    }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendAnimUpdate({ blur_enabled: !parent.active }) }
                }

                Rectangle {
                    property bool active: !!(kaiki && kaiki.animConfig && kaiki.animConfig.border_shimmer)
                    property bool gatedOut: animTab.curIntensity !== "full"
                    implicitWidth: shimLbl.implicitWidth + 24; height: 32; radius: 8
                    opacity: gatedOut ? 0.55 : 1.0
                    color: active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text {
                        id: shimLbl
                        anchors.centerIn: parent
                        text: "Border Shimmer: " + (parent.active ? "ON" : "OFF") + (parent.gatedOut ? " (full only)" : "")
                        color: parent.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true
                    }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendAnimUpdate({ border_shimmer: !parent.active }) }
                }
            }
        }
    }

    // Tab 2: Clock & Overlay
    Flickable {
        visible: panel.currentTab === 2
        Layout.fillWidth: true
        Layout.fillHeight: true
        contentHeight: ovCol.implicitHeight
        clip: true

        ColumnLayout {
            id: ovCol
            width: parent.width
            spacing: 14

            RowLayout {
                spacing: 12
                Rectangle {
                    property bool active: !!(kaiki && kaiki.overlayConfig && kaiki.overlayConfig.clock && kaiki.overlayConfig.clock.enabled)
                    width: 165; height: 32; radius: 8
                    color: active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text { anchors.centerIn: parent; text: "Desktop Clock: " + (parent.active ? "ON" : "OFF"); color: parent.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendOverlayUpdate({ enabled: !parent.active }, null) }
                }
                Rectangle {
                    property bool active: !!(kaiki && kaiki.overlayConfig && kaiki.overlayConfig.activate_linux && kaiki.overlayConfig.activate_linux.enabled)
                    width: 175; height: 32; radius: 8
                    color: active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text { anchors.centerIn: parent; text: "Activate Linux: " + (parent.active ? "ON" : "OFF"); color: parent.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendOverlayUpdate(null, { enabled: !parent.active }) }
                }
                Rectangle {
                    id: themeDefaultBtn
                    implicitWidth: tdTxt.implicitWidth + 22; height: 32; radius: 8
                    color: tdM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text { id: tdTxt; anchors.centerIn: parent; text: "Theme Default"; color: kaiki ? kaiki.accent1 : "#dcdcde"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true }
                    MouseArea {
                        id: tdM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                        onClicked: panel.resetOverlayToThemeDefault()
                    }
                }
            }

            Text {
                text: "Clock style, position and size are saved per theme (" + (kaiki ? kaiki.themeShort : "") + "). On/off and the watermark are global."
                color: kaiki ? kaiki.muted : "#666670"
                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                font.pixelSize: 10
            }

            Text { text: "Clock Style"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
            Flow {
                Layout.fillWidth: true; spacing: 8
                Repeater {
                    model: ["stacked", "outline", "editorial", "cyber", "analog", "japanese"]
                    delegate: Rectangle {
                        required property string modelData
                        property bool selected: kaiki && kaiki.overlayConfig && kaiki.overlayConfig.clock && kaiki.overlayConfig.clock.style === modelData
                        width: csL.implicitWidth + 22; height: 30; radius: 8
                        color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                        Text { id: csL; anchors.centerIn: parent; text: modelData; color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: parent.selected; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                        MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendOverlayUpdate({ style: modelData }, null) }
                    }
                }
            }

            Text { text: "Clock Position"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
            Flow {
                Layout.fillWidth: true; spacing: 8
                Repeater {
                    model: ["top-left", "top-center", "top-right", "center", "bottom-left", "bottom-right"]
                    delegate: Rectangle {
                        required property string modelData
                        property bool selected: kaiki && kaiki.overlayConfig && kaiki.overlayConfig.clock && kaiki.overlayConfig.clock.position === modelData
                        width: cpL.implicitWidth + 22; height: 30; radius: 8
                        color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                        Text { id: cpL; anchors.centerIn: parent; text: modelData; color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: parent.selected; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                        MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendOverlayUpdate({ position: modelData }, null) }
                    }
                }
            }

            RowLayout {
                spacing: 16
                RowLayout {
                    spacing: 8
                    Text { text: "Size:"; color: kaiki ? kaiki.fg1 : "#a4a4ae"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12 }
                    Repeater {
                        model: ["S", "M", "L"]
                        delegate: Rectangle {
                            required property string modelData
                            property bool selected: kaiki && kaiki.overlayConfig && kaiki.overlayConfig.clock && kaiki.overlayConfig.clock.size === modelData
                            width: 36; height: 28; radius: 6
                            color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                            border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                            Text { anchors.centerIn: parent; text: modelData; color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                            MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendOverlayUpdate({ size: modelData }, null) }
                        }
                    }
                }
                RowLayout {
                    spacing: 8
                    Text { text: "Watermark Lang:"; color: kaiki ? kaiki.fg1 : "#a4a4ae"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12 }
                    Repeater {
                        model: ["ru", "en"]
                        delegate: Rectangle {
                            required property string modelData
                            property bool selected: kaiki && kaiki.overlayConfig && kaiki.overlayConfig.activate_linux && kaiki.overlayConfig.activate_linux.lang === modelData
                            width: 42; height: 28; radius: 6
                            color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                            border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                            Text { anchors.centerIn: parent; text: modelData.toUpperCase(); color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: true; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                            MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.sendOverlayUpdate(null, { lang: modelData }) }
                        }
                    }
                }
            }
        }
    }

    // Tab 3: Per-theme Font Manager
    FontsTab {
        id: fontsTab
        visible: panel.currentTab === 3
        Layout.fillWidth: true
        Layout.fillHeight: true
        kaiki: panel.kaiki
        onStatusMessage: function(msg, isError) {
            panel.setStatus(msg, isError);
        }
    }

    // Full-width status footer so action confirmations never truncate
    Rectangle {
        Layout.fillWidth: true
        height: 28
        radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 8))
        color: kaiki ? kaiki.bg0 : "#09090b"
        border.width: 1
        border.color: panel.statusIsError ? (kaiki ? kaiki.err : "#cf8c8c") : (kaiki ? kaiki.borderIn : "#27272e")

        Text {
            anchors.fill: parent
            anchors.leftMargin: 10
            anchors.rightMargin: 10
            verticalAlignment: Text.AlignVCenter
            text: panel.statusMsg !== "" ? panel.statusMsg : "Ready"
            color: panel.statusIsError
                ? (kaiki ? kaiki.err : "#cf8c8c")
                : (panel.statusMsg !== "" ? (kaiki ? kaiki.ok : "#8fb89d") : (kaiki ? kaiki.muted : "#666670"))
            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
            font.pixelSize: 11
            elide: Text.ElideRight
        }
    }
}
