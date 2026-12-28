import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var kaiki
    required property var shellRoot
    property bool busy: false

    spacing: 12

    function urlToLocalPath(u) {
        if (!u) return "";
        const s = u.toString();
        if (s.indexOf("file://") === 0) {
            return decodeURIComponent(s.slice(7));
        }
        return s.indexOf("/") === 0 ? s : "";
    }

    function importBundlePath(path) {
        if (panel.busy || !path) return;
        panel.busy = true;
        status.say("Importing theme bundle...");
        kaiki.call("v1/theme.import", { path: path }, function(res, err) {
            panel.busy = false;
            if (err) {
                status.say("Import failed: " + err.message, true);
                return;
            }
            status.say("Imported " + (res ? res.theme_id : "theme"));
            kaiki.refreshThemes();
        });
    }

    function exportSelectedTheme(outPath) {
        const theme = kaiki.themes[themeList.currentIndex];
        if (panel.busy || !theme || !outPath) return;
        panel.busy = true;
        status.say("Exporting " + theme.id + "...");
        kaiki.call("v1/theme.export", { id: theme.id, output: outPath }, function(res, err) {
            panel.busy = false;
            if (err) status.say("Export failed: " + err.message, true);
            else status.say("Exported " + theme.id + " -> " + (res ? res.output_path : outPath));
        });
    }

    FileDialog {
        id: importDialog
        title: "Import Theme Bundle"
        fileMode: FileDialog.OpenFile
        nameFilters: ["Kaiki Themes (*.tar.gz *.tgz)", "All files (*)"]
        onAccepted: {
            const p = panel.urlToLocalPath(selectedFile);
            if (p) panel.importBundlePath(p);
        }
    }

    FileDialog {
        id: exportDialog
        title: "Export Theme Bundle"
        fileMode: FileDialog.SaveFile
        defaultSuffix: "tar.gz"
        nameFilters: ["Kaiki Themes (*.tar.gz)", "All files (*)"]
        onAccepted: {
            const p = panel.urlToLocalPath(selectedFile);
            if (p) panel.exportSelectedTheme(p);
        }
    }

    function selectActive() {
        const at = kaiki.themes.findIndex(function(t) { return t.active; });
        if (at >= 0) themeList.showRow(at);
    }

    function applyTarget(targetId) {
        if (panel.busy || !targetId) return;
        themeList.removeArmed = -1;
        panel.busy = true;
        status.say("Applying " + targetId + "...");
        kaiki.call("v1/theme.switch", { target: targetId }, function(res, err) {
            panel.busy = false;
            status.say(err ? "Error: " + err.message : "Applied " + targetId, !!err);
        });
    }

    // Built-in themes and those of the base set have nothing to delete.
    function deletable(theme) {
        return !theme.builtin && !theme.base;
    }

    function askDelete(theme) {
        if (deletable(theme)) {
            status.say("Press Delete or ✕ again to delete " + theme.id + " · Esc cancel");
            return;
        }
        themeList.removeArmed = -1;
        status.say(theme.id + " comes with KaikiDE and stays");
    }

    function deleteTheme(targetId) {
        if (panel.busy) return;
        panel.busy = true;
        status.say("Deleting " + targetId + "...");
        kaiki.call("v1/theme.delete", { id: targetId }, function(res, err) {
            panel.busy = false;
            if (err) {
                status.say("Delete failed: " + err.message, true);
                return;
            }
            status.say(((res && res.builtin_restored) ? "Built-in " + targetId + " is back, your copy is deleted" : "Deleted " + targetId) + ((res && res.backup_path) ? " (backup saved)" : ""));
            kaiki.refreshThemes();
            kaiki.refreshTheme();
        });
    }

    Component.onCompleted: selectActive()
    onActiveFocusChanged: if (activeFocus) themeList.forceActiveFocus()

    // The window closes on an Escape shortcut, which wins over a key handler:
    // the open question claims the key first.
    Keys.onShortcutOverride: function(event) { event.accepted = event.key === Qt.Key_Escape && themeList.removeArmed >= 0; }
    Keys.onPressed: function(event) {
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
        switch (kaiki.shortcutKey(event)) {
        // The list leaves these two at its ends: the selection goes round.
        case Qt.Key_Up:
        case Qt.Key_K: if (themeList.activeFocus) themeList.showRow(themeList.count - 1); break;
        case Qt.Key_Down:
        case Qt.Key_J: if (themeList.activeFocus) themeList.showRow(0); break;
        case Qt.Key_Left:
        case Qt.Key_H: applyTarget("prev"); break;
        case Qt.Key_Right:
        case Qt.Key_L: applyTarget("next"); break;
        case Qt.Key_I: importDialog.open(); break;
        case Qt.Key_E: exportDialog.open(); break;
        case Qt.Key_Escape:
            themeList.removeArmed = -1;
            status.say("");
            break;
        default: return;
        }
        event.accepted = true;
    }

    // The window's title already names the active theme.
    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        SettingButton {
            kaiki: panel.kaiki
            activeFocusOnTab: true
            label: "← Prev"
            onClicked: panel.applyTarget("prev")
        }

        SettingButton {
            kaiki: panel.kaiki
            activeFocusOnTab: true
            label: "Next →"
            onClicked: panel.applyTarget("next")
        }

        Item { Layout.fillWidth: true }

        SettingButton {
            kaiki: panel.kaiki
            activeFocusOnTab: true
            label: "Import"
            onClicked: importDialog.open()
        }

        SettingButton {
            kaiki: panel.kaiki
            activeFocusOnTab: true
            label: "Export"
            onClicked: exportDialog.open()
        }
    }

    Item {
        Layout.fillWidth: true
        Layout.fillHeight: true

        DropArea {
            anchors.fill: parent
            z: 5

            onEntered: function(drag) {
                drag.accept(Qt.CopyAction);
            }

            onDropped: function(drop) {
                if (!drop.hasUrls || drop.urls.length === 0) return;
                const p = panel.urlToLocalPath(drop.urls[0]);
                if (p) panel.importBundlePath(p);
            }
        }

        SettingList {
            id: themeList
            anchors.fill: parent
            kaiki: panel.kaiki
            activeFocusOnTab: true
            model: panel.kaiki.themes
            onRowsRead: panel.selectActive()
            onActivated: function(row) { panel.applyTarget(row.id); }
            onRemoveAsked: function(row) { panel.askDelete(row); }
            onRemoveRequested: function(row) { panel.deleteTheme(row.id); }

            delegate: PanelRow {
                id: card
                required property var modelData
                required property int index
                readonly property color ink: on ? panel.kaiki.accent1Fg : panel.kaiki.fg0
                kaiki: panel.kaiki
                on: !!modelData.active
                current: ListView.isCurrentItem && themeList.activeFocus
                width: ListView.view.width
                height: 56
                onClicked: {
                    themeList.currentIndex = index;
                    themeList.forceActiveFocus();
                    panel.applyTarget(modelData.id);
                }

                RowLayout {
                    anchors.fill: parent
                    anchors.leftMargin: 14
                    anchors.rightMargin: 12
                    spacing: 12

                    Text {
                        textFormat: Text.PlainText
                        text: card.modelData.icon_glyph || "󰏘"
                        color: card.on ? card.ink : panel.kaiki.accent1
                        font.family: panel.kaiki.fontUI
                        font.pixelSize: 18
                    }

                    ColumnLayout {
                        Layout.fillWidth: true
                        spacing: 2

                        Text {
                            textFormat: Text.PlainText
                            text: card.modelData.label || card.modelData.id
                            color: card.ink
                            font.family: panel.kaiki.fontUI
                            font.pixelSize: 13
                            font.bold: true
                            elide: Text.ElideRight
                            Layout.fillWidth: true
                        }

                        Text {
                            // A theme whose file is broken has only an id and the reason.
                            text: card.modelData.error ? card.modelData.error : card.modelData.short + " · " + card.modelData.variant + " · " + card.modelData.id
                            textFormat: Text.PlainText
                            color: card.on ? card.ink : (card.modelData.error ? panel.kaiki.err : panel.kaiki.noteColor)
                            font.family: panel.kaiki.fontUI
                            font.pixelSize: 11
                            elide: Text.ElideRight
                            Layout.fillWidth: true
                        }
                    }

                    Row {
                        spacing: 4
                        visible: !!(card.modelData.swatches && card.modelData.swatches.length > 0)
                        Repeater {
                            model: card.modelData.swatches || []
                            delegate: Rectangle {
                                required property string modelData
                                width: 10
                                height: 10
                                radius: 5
                                color: modelData
                                border.width: 1
                                border.color: Qt.rgba(0.5, 0.5, 0.5, 0.35)
                            }
                        }
                    }

                    Text {
                        visible: card.on
                        text: "ACTIVE"
                        color: card.ink
                        font.family: panel.kaiki.fontUI
                        font.pixelSize: 11
                        font.bold: true
                    }

                    PanelCross {
                        kaiki: panel.kaiki
                        visible: panel.deletable(card.modelData)
                        onAccent: card.on
                        asking: themeList.removeArmed === card.index
                        askText: "Delete?"
                        onClicked: {
                            themeList.currentIndex = card.index;
                            themeList.forceActiveFocus();
                            themeList.askRemove(card.index, card.modelData);
                        }
                    }
                }
            }
        }
    }

    PanelStatus {
        id: status
        Layout.fillWidth: true
        kaiki: panel.kaiki
        hint: "↑↓ select · Enter apply · ←→ previous, next · Delete delete · I import · E export · Tab next · Esc close"
    }
}
