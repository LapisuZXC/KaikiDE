import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

Item {
    id: root

    property var kaiki: null
    property string selectedRole: "ui"
    property string filterMode: "all"
    property string filterText: ""
    property string themeID: ""
    property bool hasOverride: false
    property var activeFonts: ({ ui: "JetBrainsMono Nerd Font", mono: "JetBrainsMono Nerd Font", cjk: "Noto Sans CJK JP", size: 10 })
    property var allFamilies: []
    property var importedFiles: []
    property var filteredFamilies: []

    readonly property bool searchActive: filterInput.activeFocus

    signal statusMessage(string msg, bool isError)

    function openImportDialog() {
        fontFileDialog.open();
    }

    function roleFamily(role) {
        if (!activeFonts) return "";
        if (role === "mono") return activeFonts.mono || "";
        if (role === "cjk") return activeFonts.cjk || "";
        return activeFonts.ui || "";
    }

    function rebuildFilter() {
        var q = (root.filterText || "").toLowerCase().trim();
        var mode = root.filterMode || "all";
        var src = root.allFamilies || [];
        var out = [];
        for (var i = 0; i < src.length; i++) {
            var item = src[i];
            if (!item || !item.family) continue;
            if (mode === "mono" && !item.mono) continue;
            if (mode === "imported" && !item.managed) continue;
            if (q !== "" && item.family.toLowerCase().indexOf(q) < 0) continue;
            out.push(item);
        }
        root.filteredFamilies = out;
    }

    function applyCatalog(res) {
        if (!res) return;
        root.themeID = res.theme_id || "";
        root.hasOverride = !!res.has_override;
        if (res.active) root.activeFonts = res.active;
        root.allFamilies = res.families || [];
        root.importedFiles = res.imported || [];
        root.rebuildFilter();
    }

    function loadFonts() {
        if (!root.kaiki) return;
        root.kaiki.call("v1/theme.fonts_list", {}, function(res, err) {
            if (err) {
                root.statusMessage("Fonts error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
        });
    }

    function applyRoleFont(role, family) {
        if (!root.kaiki || !family) return;
        var payload = {};
        payload[role] = family;
        var themeTag = root.kaiki.themeShort || root.kaiki.themeId || "theme";
        root.statusMessage("Applying " + role.toUpperCase() + " font \"" + family + "\" for " + themeTag + "...", false);
        root.kaiki.call("v1/theme.fonts_set", payload, function(res, err) {
            if (err) {
                root.statusMessage("Font apply error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
            root.statusMessage("Saved " + role.toUpperCase() + ": " + family + " (" + themeTag + ")", false);
        });
    }

    function applyFontSize(sz) {
        if (!root.kaiki) return;
        var themeTag = root.kaiki.themeShort || root.kaiki.themeId || "theme";
        root.kaiki.call("v1/theme.fonts_set", { size: sz }, function(res, err) {
            if (err) {
                root.statusMessage("Font size error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
            root.statusMessage("Saved font size " + sz + " for " + themeTag, false);
        });
    }

    function resetThemeFonts() {
        if (!root.kaiki) return;
        var themeTag = root.kaiki.themeShort || root.kaiki.themeId || "theme";
        root.statusMessage("Resetting fonts for " + themeTag + " to theme default...", false);
        root.kaiki.call("v1/theme.fonts_set", { reset_theme: true }, function(res, err) {
            if (err) {
                root.statusMessage("Font reset error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
            root.statusMessage("Restored theme default fonts for " + themeTag, false);
        });
    }

    function importFontUrls(urls) {
        if (!root.kaiki || !urls || urls.length === 0) return;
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
        root.statusMessage("Importing " + paths.length + " font file(s)...", false);
        root.kaiki.call("v1/theme.fonts_import", { paths: paths }, function(res, err) {
            if (err) {
                root.statusMessage("Font import failed: " + err.message, true);
                return;
            }
            var okCount = (res && res.imported) ? res.imported.length : 0;
            var failCount = (res && res.failed) ? res.failed.length : 0;
            var msg = "Imported " + okCount + " font(s)";
            if (failCount > 0) msg += " · " + failCount + " failed";
            root.statusMessage(msg, okCount === 0 && failCount > 0);
            root.loadFonts();
        });
    }

    function deleteManagedFont(fileName) {
        if (!root.kaiki || !fileName) return;
        root.statusMessage("Removing font " + fileName + "...", false);
        root.kaiki.call("v1/theme.fonts_delete", { name: fileName }, function(res, err) {
            if (err) {
                root.statusMessage("Delete font failed: " + err.message, true);
                return;
            }
            root.statusMessage("Removed managed font: " + fileName, false);
            root.loadFonts();
        });
    }

    FileDialog {
        id: fontFileDialog
        title: "Import Font Files"
        fileMode: FileDialog.OpenFiles
        nameFilters: ["Fonts (*.ttf *.otf *.ttc *.otc)", "All files (*)"]
        onAccepted: root.importFontUrls(selectedFiles)
    }

    onKaikiChanged: {
        if (kaiki) loadFonts();
    }

    Connections {
        target: root.kaiki
        function onEventReceived(topic) {
            if (topic === "theme" || topic === "assets") {
                root.loadFonts();
            }
        }
    }

    DropArea {
        id: fontDropArea
        anchors.fill: parent
        z: 5

        onEntered: function(drag) {
            drag.accept(Qt.CopyAction);
        }

        onDropped: function(drop) {
            if (!drop.hasUrls) return;
            root.importFontUrls(drop.urls);
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 8

        // Top import bar + Theme Default reset
        Rectangle {
            Layout.fillWidth: true
            height: 36
            radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
            color: fontDropArea.containsDrag ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b")
            border.width: fontDropArea.containsDrag ? 2 : 1
            border.color: fontDropArea.containsDrag ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.borderIn : "#27272e")

            RowLayout {
                anchors.fill: parent
                anchors.margins: 7
                spacing: 6

                Text {
                    text: fontDropArea.containsDrag
                        ? "Release font files (.ttf/.otf/.ttc) to install"
                        : "Drop .ttf/.otf/.ttc here or + Import · " + root.allFamilies.length + " families · " + root.importedFiles.length + " managed"
                    color: fontDropArea.containsDrag ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.fg1 : "#a4a4ae")
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 11
                    font.bold: fontDropArea.containsDrag
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                Rectangle {
                    implicitWidth: impLbl.implicitWidth + 16
                    height: 22
                    radius: 6
                    color: impM.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                    border.width: 1
                    border.color: kaiki ? kaiki.accent1 : "#dcdcde"
                    Text {
                        id: impLbl
                        anchors.centerIn: parent
                        text: "+ Import"
                        color: impM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.accent1 : "#dcdcde")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                        font.bold: true
                    }
                    MouseArea { id: impM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: fontFileDialog.open() }
                }

                Rectangle {
                    implicitWidth: rstLbl.implicitWidth + 16
                    height: 22
                    radius: 6
                    color: rstM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                    border.width: 1
                    border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text {
                        id: rstLbl
                        anchors.centerIn: parent
                        text: "Theme Default"
                        color: kaiki ? kaiki.accent1 : "#dcdcde"
                        font.family: kaiki ? kaiki.fontMono : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                        font.bold: true
                    }
                    MouseArea { id: rstM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.resetThemeFonts() }
                }
            }
        }

        // Per-theme hint + active size row
        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            Text {
                text: "Saved per theme (" + (kaiki ? kaiki.themeShort : root.themeID) + (root.hasOverride ? " · custom" : " · default") + ") — applied live on switch"
                color: kaiki ? kaiki.muted : "#666670"
                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                font.pixelSize: 10
                elide: Text.ElideRight
                Layout.fillWidth: true
            }

            Text {
                text: "Size:"
                color: kaiki ? kaiki.fg1 : "#a4a4ae"
                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                font.pixelSize: 11
            }

            Repeater {
                model: [9, 10, 11, 12, 13, 14]
                delegate: Rectangle {
                    required property int modelData
                    property bool selected: root.activeFonts && root.activeFonts.size === modelData
                    width: 28; height: 22; radius: 5
                    color: selected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                    Text {
                        anchors.centerIn: parent
                        text: modelData
                        color: parent.selected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 10
                        font.bold: parent.selected
                    }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: root.applyFontSize(modelData) }
                }
            }
        }

        // Role selector cards (UI / Mono / CJK)
        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            Repeater {
                model: [
                    { key: "ui", label: "UI Font", scope: "Shell · Waybar · GTK · Qt · Electron" },
                    { key: "mono", label: "Mono Font", scope: "Kitty · nvim · CLI · Code" },
                    { key: "cjk", label: "CJK Fallback", scope: "JP / CN / KR glyphs" }
                ]
                delegate: Rectangle {
                    id: roleCard
                    required property var modelData
                    property bool active: root.selectedRole === modelData.key
                    property string curFamily: root.roleFamily(modelData.key)
                    Layout.fillWidth: true
                    height: 56
                    radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
                    color: active ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                    border.width: active ? 2 : 1
                    border.color: active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.borderIn : "#27272e")
                    Behavior on border.color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }

                    ColumnLayout {
                        anchors.fill: parent
                        anchors.margins: 7
                        spacing: 1

                        Text {
                            text: modelData.label
                            color: roleCard.active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.muted : "#666670")
                            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                            font.pixelSize: 10
                            font.bold: true
                        }
                        Text {
                            Layout.fillWidth: true
                            text: roleCard.curFamily || "—"
                            color: kaiki ? kaiki.fg0 : "#ededf0"
                            font.family: roleCard.curFamily || (kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font")
                            font.pixelSize: 11
                            font.bold: true
                            elide: Text.ElideRight
                        }
                        Text {
                            Layout.fillWidth: true
                            text: modelData.scope
                            color: kaiki ? kaiki.muted : "#666670"
                            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                            font.pixelSize: 9
                            elide: Text.ElideRight
                        }
                    }

                    MouseArea {
                        anchors.fill: parent
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.selectedRole = modelData.key
                    }
                }
            }
        }

        // Browser + Imported split
        RowLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 10

            // Left: Installed families search + list
            ColumnLayout {
                Layout.fillWidth: true
                Layout.preferredWidth: 3
                Layout.fillHeight: true
                spacing: 6

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 6

                    Rectangle {
                        Layout.fillWidth: true
                        height: 28
                        radius: 6
                        color: kaiki ? kaiki.bg0 : "#09090b"
                        border.width: 1
                        border.color: filterInput.activeFocus ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.borderIn : "#27272e")

                        TextInput {
                            id: filterInput
                            anchors.fill: parent
                            anchors.margins: 6
                            color: kaiki ? kaiki.fg0 : "#ededf0"
                            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                            font.pixelSize: 11
                            clip: true
                            onTextChanged: {
                                root.filterText = text;
                                root.rebuildFilter();
                            }
                            Keys.onEscapePressed: function(event) {
                                filterInput.focus = false;
                                root.forceActiveFocus();
                                event.accepted = true;
                            }

                            Text {
                                anchors.fill: parent
                                text: "Search installed fonts..."
                                color: kaiki ? kaiki.muted : "#666670"
                                font: parent.font
                                visible: parent.text === "" && !parent.activeFocus
                            }
                        }
                    }

                    Repeater {
                        model: [
                            { key: "all", label: "All" },
                            { key: "mono", label: "Mono" },
                            { key: "imported", label: "User" }
                        ]
                        delegate: Rectangle {
                            required property var modelData
                            property bool sel: root.filterMode === modelData.key
                            width: flTxt.implicitWidth + 14; height: 28; radius: 6
                            color: sel ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg0 : "#09090b")
                            border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                            Text {
                                id: flTxt
                                anchors.centerIn: parent
                                text: modelData.label
                                color: parent.sel ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                                font.pixelSize: 10
                                font.bold: parent.sel
                            }
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    root.filterMode = modelData.key;
                                    root.rebuildFilter();
                                }
                            }
                        }
                    }
                }

                Rectangle {
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
                    color: kaiki ? kaiki.bg0 : "#09090b"
                    border.width: 1
                    border.color: kaiki ? kaiki.borderIn : "#27272e"
                    clip: true

                    ListView {
                        id: famList
                        anchors.fill: parent
                        anchors.margins: 4
                        spacing: 3
                        model: root.filteredFamilies
                        delegate: Rectangle {
                            id: famRow
                            required property var modelData
                            property bool isCurrent: root.roleFamily(root.selectedRole) === modelData.family
                            width: famList.width
                            height: 28
                            radius: 5
                            color: isCurrent
                                ? (kaiki ? kaiki.accent1 : "#dcdcde")
                                : (famMouse.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : "transparent")

                            RowLayout {
                                anchors.fill: parent
                                anchors.leftMargin: 8
                                anchors.rightMargin: 8
                                spacing: 6

                                Text {
                                    Layout.fillWidth: true
                                    text: modelData.family
                                    color: famRow.isCurrent ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                                    font.family: modelData.family
                                    font.pixelSize: 11
                                    font.bold: famRow.isCurrent
                                    elide: Text.ElideRight
                                }

                                Text {
                                    visible: !!modelData.mono
                                    text: "MONO"
                                    color: famRow.isCurrent ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.muted : "#666670")
                                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                                    font.pixelSize: 9
                                    font.bold: true
                                }

                                Text {
                                    visible: !!modelData.managed
                                    text: "USER"
                                    color: famRow.isCurrent ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.accent2 : "#d4a6ad")
                                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                                    font.pixelSize: 9
                                    font.bold: true
                                }
                            }

                            MouseArea {
                                id: famMouse
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    filterInput.focus = false;
                                    root.applyRoleFont(root.selectedRole, modelData.family);
                                }
                            }
                        }
                    }

                    Text {
                        anchors.centerIn: parent
                        visible: root.filteredFamilies.length === 0
                        text: "No matching font families"
                        color: kaiki ? kaiki.muted : "#666670"
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                    }
                }
            }

            // Right: Managed imported font files with Delete
            ColumnLayout {
                Layout.fillWidth: true
                Layout.preferredWidth: 2
                Layout.fillHeight: true
                spacing: 6

                Text {
                    text: "Managed Font Files (" + root.importedFiles.length + ")"
                    color: kaiki ? kaiki.fg1 : "#a4a4ae"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 11
                    font.bold: true
                }

                Rectangle {
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
                    color: kaiki ? kaiki.bg0 : "#09090b"
                    border.width: 1
                    border.color: kaiki ? kaiki.borderIn : "#27272e"
                    clip: true

                    ListView {
                        id: impList
                        anchors.fill: parent
                        anchors.margins: 4
                        spacing: 4
                        model: root.importedFiles
                        delegate: Rectangle {
                            required property var modelData
                            width: impList.width
                            height: 40
                            radius: 6
                            color: impRowM.containsMouse ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg1 : "#111114")
                            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                            border.width: 1
                            border.color: kaiki ? kaiki.borderIn : "#27272e"

                            RowLayout {
                                anchors.fill: parent
                                anchors.leftMargin: 8
                                anchors.rightMargin: 6
                                spacing: 6

                                ColumnLayout {
                                    Layout.fillWidth: true
                                    spacing: 1
                                    Text {
                                        Layout.fillWidth: true
                                        text: modelData.family ? modelData.family : modelData.name
                                        color: kaiki ? kaiki.fg0 : "#ededf0"
                                        font.family: modelData.family ? modelData.family : (kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font")
                                        font.pixelSize: 11
                                        font.bold: true
                                        elide: Text.ElideRight
                                    }
                                    Text {
                                        Layout.fillWidth: true
                                        text: modelData.name + " · " + modelData.size_kb + " KB"
                                        color: kaiki ? kaiki.muted : "#666670"
                                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                                        font.pixelSize: 9
                                        elide: Text.ElideRight
                                    }
                                }

                                Rectangle {
                                    width: 22; height: 22; radius: 5
                                    color: delFM.containsMouse ? (kaiki ? kaiki.err : "#cf8c8c") : (kaiki ? kaiki.bg0 : "#09090b")
                                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                                    border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                                    Text {
                                        anchors.centerIn: parent
                                        text: "✕"
                                        color: delFM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.muted : "#666670")
                                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.ms(120) : 0 } }
                                        font.pixelSize: 10
                                        font.bold: true
                                    }
                                    MouseArea {
                                        id: delFM
                                        anchors.fill: parent
                                        hoverEnabled: true
                                        cursorShape: Qt.PointingHandCursor
                                        onClicked: root.deleteManagedFont(modelData.name)
                                    }
                                }
                            }

                            MouseArea {
                                id: impRowM
                                anchors.left: parent.left
                                anchors.top: parent.top
                                anchors.bottom: parent.bottom
                                anchors.right: parent.right
                                anchors.rightMargin: 32
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    if (modelData.family) {
                                        root.applyRoleFont(root.selectedRole, modelData.family);
                                    }
                                }
                            }
                        }
                    }

                    Text {
                        anchors.centerIn: parent
                        visible: root.importedFiles.length === 0
                        width: parent.width - 24
                        wrapMode: Text.Wrap
                        horizontalAlignment: Text.AlignHCenter
                        text: "No imported fonts yet.\nDrop .ttf / .otf / .ttc files or click + Import."
                        color: kaiki ? kaiki.muted : "#666670"
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                    }
                }
            }
        }
    }
}
