import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

// Settings hub tab: the active theme's fonts (fonts.json) and the font files
// KaikiDE installed for the user.
SettingsSection {
    id: root

    sectionId: "fonts"
    title: "Fonts"
    hint: "←↑↓→ · Enter · / search · I import · R resets the font in focus · Del"
    capturesKeys: filterInput.activeFocus
    entryItem: roleRow

    property string selectedRole: "ui"
    property string filterMode: "all"
    property string filterText: ""
    property string themeID: ""
    property bool hasOverride: false
    // Why fonts.json is not in effect; the fonts shown are then the theme's own.
    property string fileError: ""
    property var activeFonts: ({ ui: "JetBrainsMono Nerd Font", mono: "JetBrainsMono Nerd Font", cjk: "Noto Sans CJK JP", size: 10 })
    property var allFamilies: []
    property var importedFiles: []
    property var filteredFamilies: []

    function roleFamily(role) {
        if (!activeFonts) return "";
        if (role === "mono") return activeFonts.mono || "";
        if (role === "cjk") return activeFonts.cjk || "";
        return activeFonts.ui || "";
    }

    // A new filter starts at the top; a reload of the same list (a font was
    // just applied) keeps the row the keyboard is on.
    function rebuildFilter(keepRow) {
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
        var row = keepRow ? famList.currentIndex : 0;
        root.filteredFamilies = out;
        famList.showRow(row);
    }

    function applyCatalog(res) {
        if (!res) return;
        root.themeID = res.theme_id || "";
        root.hasOverride = !!res.has_override;
        root.fileError = res.file_error || "";
        if (res.active) root.activeFonts = res.active;
        root.sources = res.sources || ({});
        root.allFamilies = res.families || [];
        root.importedFiles = res.imported || [];
        root.rebuildFilter(true);
    }

    function loadFonts() {
        kaiki.call("v1/theme.fonts_list", {}, function(res, err) {
            if (err) {
                root.statusMessage("Fonts error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
        });
    }

    function applyRoleFont(role, family) {
        if (!family) return;
        var payload = {};
        payload[role] = family;
        payload.theme_id = root.themeID;
        var themeTag = root.themeTag;
        root.statusMessage("Applying " + role.toUpperCase() + " font \"" + family + "\" for " + themeTag + "...", false);
        kaiki.call("v1/theme.fonts_set", payload, function(res, err) {
            if (err) {
                root.statusMessage("Font apply error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
            root.statusMessage("Saved " + role.toUpperCase() + ": " + family + " (" + themeTag + ")", false);
        });
    }

    function applyFontSize(sz) {
        var themeTag = root.themeTag;
        kaiki.call("v1/theme.fonts_set", { size: sz, theme_id: root.themeID }, function(res, err) {
            if (err) {
                root.statusMessage("Font size error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
            root.statusMessage("Saved font size " + sz + " for " + themeTag, false);
        });
    }

    // One field back to the theme's own; the others keep the user's choice.
    function resetField(field) {
        var themeTag = root.themeTag;
        var name = field === "size" ? "font size" : field.toUpperCase() + " font";
        root.statusMessage("Resetting the " + name + " for " + themeTag + "...", false);
        kaiki.call("v1/theme.fonts_set", { reset: [field], theme_id: root.themeID }, function(res, err) {
            if (err) {
                root.statusMessage("Font reset error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
            root.statusMessage("Restored the theme's " + name + " for " + themeTag, false);
        });
    }

    function resetThemeFonts() {
        var themeTag = root.themeTag;
        root.statusMessage("Resetting fonts for " + themeTag + " to theme default...", false);
        kaiki.call("v1/theme.fonts_set", { reset_theme: true, theme_id: root.themeID }, function(res, err) {
            if (err) {
                root.statusMessage("Font reset error: " + err.message, true);
                return;
            }
            root.applyCatalog(res);
            root.statusMessage("Restored theme default fonts for " + themeTag, false);
        });
    }

    function importFontUrls(urls) {
        var paths = localPaths(urls);
        if (paths.length === 0) return;
        root.statusMessage("Importing " + paths.length + " font file(s)...", false);
        kaiki.call("v1/theme.fonts_import", { paths: paths }, function(res, err) {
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
        if (!fileName) return;
        root.statusMessage("Removing font " + fileName + "...", false);
        kaiki.call("v1/theme.fonts_delete", { name: fileName }, function(res, err) {
            if (err) {
                root.statusMessage("Delete font failed: " + err.message, true);
                return;
            }
            root.statusMessage("Removed managed font: " + fileName, false);
            root.loadFonts();
        });
    }

    // Out of the search field, onto the list it filters.
    function leaveSearch() {
        if (famList.count > 0) famList.forceActiveFocus();
        else filterInput.focus = false;
    }

    function handleKey(event) {
        switch (event.key) {
        case Qt.Key_Slash: filterInput.forceActiveFocus(); break;
        case Qt.Key_I: fontFileDialog.open(); break;
        case Qt.Key_R: resetFocused(resetField); break;
        default: return false;
        }
        return true;
    }

    // The list costs kaikid a scan of every font, so it is read only while the
    // section shows.
    onVisibleChanged: if (visible) loadFonts()
    Component.onCompleted: if (visible) loadFonts()

    Connections {
        target: root.kaiki
        function onEventReceived(topic, eventType) {
            // A radius or a cursor changes no font.
            if (!root.visible || (topic === "theme" && eventType === "ui_updated")) return;
            if (topic === "theme" || topic === "assets") root.loadFonts();
        }
        function onConnectedChanged() {
            if (root.visible && root.kaiki.connected) root.loadFonts();
        }
    }

    FileDialog {
        id: fontFileDialog
        title: "Import Font Files"
        fileMode: FileDialog.OpenFiles
        nameFilters: ["Fonts (*.ttf *.otf *.ttc *.otc)", "All files (*)"]
        onAccepted: root.importFontUrls(selectedFiles)
    }

    DropArea {
        id: fontDropArea
        anchors.fill: parent
        z: 5
        onEntered: function(drag) { drag.accept(Qt.CopyAction); }
        onDropped: function(drop) {
            if (drop.hasUrls) root.importFontUrls(drop.urls);
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 8

        // Top import bar + Theme Default reset
        Rectangle {
            Layout.fillWidth: true
            height: 36
            radius: kaiki.corner(10)
            color: fontDropArea.containsDrag ? kaiki.bg2 : kaiki.bg0
            border.width: fontDropArea.containsDrag ? 2 : 1
            border.color: fontDropArea.containsDrag ? kaiki.accent1 : kaiki.borderIn

            RowLayout {
                anchors.fill: parent
                anchors.margins: 7
                spacing: 6

                Text {
                    text: fontDropArea.containsDrag
                        ? "Release font files (.ttf/.otf/.ttc) to install"
                        : "Drop .ttf/.otf/.ttc here or + Import · " + root.allFamilies.length + " families · " + root.importedFiles.length + " managed"
                    color: fontDropArea.containsDrag ? kaiki.accent1 : kaiki.fg1
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: fontDropArea.containsDrag
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                SettingButton {
                    kaiki: root.kaiki
                    label: "+ Import"
                    implicitHeight: 22
                    padding: 8
                    radius: kaiki.corner(6)
                    fill: kaiki.bg2
                    on: hovered
                    textColor: kaiki.accent1
                    onClicked: fontFileDialog.open()
                }

                SettingButton {
                    kaiki: root.kaiki
                    label: "Theme Default"
                    implicitHeight: 22
                    padding: 8
                    radius: kaiki.corner(6)
                    textColor: kaiki.accent1
                    onClicked: root.resetThemeFonts()
                }
            }
        }

        Text {
            visible: root.fileError !== ""
            Layout.fillWidth: true
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: "Not in effect, the theme's own fonts are used: " + root.fileError
            color: root.kaiki.err
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
        }

        // Per-theme hint + active size row
        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            Text {
                textFormat: Text.PlainText
                text: "Saved per theme (" + kaiki.themeShort + (root.hasOverride ? " · custom" : " · default") + ") — applied live on switch"
                color: kaiki.noteColor
                font.family: kaiki.fontUI
                font.pixelSize: 10
                elide: Text.ElideRight
                Layout.fillWidth: true
            }

            SettingChoice {
                kaiki: root.kaiki
                caption: "Size:"
                options: [9, 10, 11, 12, 13, 14]
                value: String(root.activeFonts.size)
                sourceKey: "size"
                overridden: root.overridden("size")
                chipWidth: 28
                chipHeight: 22
                chipRadius: 5
                textSize: 10
                onPicked: function(id) { root.applyFontSize(parseInt(id)); }
            }
        }

        // Role selector cards (UI / Mono / CJK)
        RowLayout {
            id: roleRow
            Layout.fillWidth: true
            // The cards share the height of the tallest and take no more.
            Layout.fillHeight: false
            spacing: 8

            Repeater {
                model: [
                    { key: "ui", label: "UI Font", scope: "Shell · Waybar · GTK · Qt · Electron" },
                    { key: "mono", label: "Mono Font", scope: "Kitty · nvim · CLI · Code" },
                    { key: "cjk", label: "CJK Fallback", scope: "JP / CN / KR glyphs" }
                ]
                delegate: SettingButton {
                    id: roleCard
                    required property var modelData
                    property bool active: root.selectedRole === modelData.key
                    property string curFamily: root.roleFamily(modelData.key)
                    sourceKey: modelData.key
                    overridden: root.overridden(modelData.key)

                    kaiki: root.kaiki
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    // A UI font with tall lines needs more than the usual 56.
                    implicitHeight: Math.max(56, roleText.implicitHeight + 12)
                    radius: kaiki.corner(10)
                    color: active ? kaiki.bg2 : kaiki.bg0
                    border.width: 1
                    border.color: kaiki.borderIn
                    onClicked: root.selectedRole = modelData.key

                    // The role the list below sets. An accent outline is the
                    // keyboard's mark, so this one is a bar.
                    Rectangle {
                        visible: roleCard.active
                        x: 1
                        anchors.verticalCenter: parent.verticalCenter
                        width: 3
                        height: parent.height - 2 * Math.max(6, parent.radius)
                        color: kaiki.accent1
                    }

                    ColumnLayout {
                        id: roleText
                        anchors.fill: parent
                        anchors.margins: 7
                        anchors.leftMargin: 10
                        spacing: 1

                        Text {
                            text: modelData.label
                            color: roleCard.active ? kaiki.accent1 : kaiki.noteColor
                            Behavior on color { ColorAnimation { duration: kaiki.hoverMs } }
                            font.family: kaiki.fontUI
                            font.pixelSize: 10
                            font.bold: true
                        }
                        Text {
                            Layout.fillWidth: true
                            textFormat: Text.PlainText
                            text: roleCard.curFamily || "—"
                            color: kaiki.fg0
                            font.family: roleCard.curFamily || kaiki.fontUI
                            font.pixelSize: 11
                            font.bold: true
                            elide: Text.ElideRight
                        }
                        Text {
                            Layout.fillWidth: true
                            text: modelData.scope
                            color: kaiki.noteColor
                            font.family: kaiki.fontUI
                            font.pixelSize: 9
                            elide: Text.ElideRight
                        }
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

                    // A focus stop like any other: the arrows land on the
                    // box, and only Enter, / or a click start the typing, so
                    // h, j, k and l can still pass over it.
                    FocusScope {
                        id: searchBox
                        property bool settingFocusable: true
                        Layout.fillWidth: true
                        implicitHeight: 28
                        onActiveFocusChanged: if (!activeFocus) filterInput.focus = false
                        Keys.onPressed: function(event) {
                            if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                                filterInput.forceActiveFocus();
                                event.accepted = true;
                            }
                        }

                        Rectangle {
                            anchors.fill: parent
                            radius: kaiki.corner(6)
                            color: kaiki.bg0
                            border.width: 1
                            border.color: searchBox.activeFocus ? kaiki.accent1 : kaiki.borderIn
                        }

                        TextInput {
                            id: filterInput
                            anchors.fill: parent
                            anchors.margins: 6
                            color: kaiki.fg0
                            font.family: kaiki.fontUI
                            font.pixelSize: 11
                            clip: true
                            onTextChanged: {
                                root.filterText = text;
                                root.rebuildFilter(false);
                            }
                            // The window closes on an Escape shortcut, and a
                            // shortcut wins over a key handler unless the
                            // focused item claims the key first.
                            Keys.onShortcutOverride: function(event) {
                                event.accepted = event.key === Qt.Key_Escape;
                            }
                            Keys.onEscapePressed: root.leaveSearch()
                            Keys.onReturnPressed: root.leaveSearch()
                            Keys.onEnterPressed: root.leaveSearch()

                            Text {
                                anchors.fill: parent
                                text: "Search installed fonts..."
                                color: kaiki.noteColor
                                font: parent.font
                                visible: parent.text === "" && !parent.activeFocus
                            }
                        }
                    }

                    SettingChoice {
                        kaiki: root.kaiki
                        spacing: 6
                        options: [
                            { id: "all", label: "All" },
                            { id: "mono", label: "Mono" },
                            { id: "imported", label: "User" }
                        ]
                        value: root.filterMode
                        chipHeight: 28
                        chipRadius: 6
                        chipPadding: 7
                        textSize: 10
                        onPicked: function(id) {
                            root.filterMode = id;
                            root.rebuildFilter(false);
                        }
                    }
                }

                SettingList {
                    id: famList
                    // Its rows set the selected role, so R resets that one.
                    property string sourceKey: root.selectedRole
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    kaiki: root.kaiki
                    model: root.filteredFamilies
                    emptyText: "No matching font families"
                    onActivated: function(row) { root.applyRoleFont(root.selectedRole, row.family); }
                    delegate: FontFamilyRow {
                        kaiki: root.kaiki
                        current: root.roleFamily(root.selectedRole) === modelData.family
                        onClicked: root.applyRoleFont(root.selectedRole, modelData.family)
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
                    color: kaiki.fg1
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: true
                }

                SettingList {
                    id: fileList
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    kaiki: root.kaiki
                    model: root.importedFiles
                    spacing: 4
                    emptyText: "No imported fonts yet.\nDrop .ttf / .otf / .ttc files or click + Import."
                    onActivated: function(row) { root.applyRoleFont(root.selectedRole, row.family); }
                    onRemoveAsked: function(row) { root.statusMessage("Press Delete or ✕ again to remove " + row.name + " for good", true); }
                    onRemoveRequested: function(row) { root.deleteManagedFont(row.name); }
                    delegate: FontFileRow {
                        id: fileRow
                        required property int index
                        kaiki: root.kaiki
                        onClicked: root.applyRoleFont(root.selectedRole, modelData.family)
                        onRemoveClicked: fileList.askRemove(fileRow.index, fileRow.modelData)
                    }
                }
            }
        }
    }
}
