import QtQuick
import QtQuick.Dialogs
import QtQuick.Layouts

ColumnLayout {
    id: panel
    property var kaiki: null
    property var shellRoot: null
    property bool busy: false
    property string statusMsg: ""
    property bool statusIsError: false
    property int selectedIdx: 0
    property string confirmDeleteId: ""

    focus: true
    spacing: 12

    function urlToLocalPath(u) {
        if (!u) return "";
        var s = u.toString();
        if (s.indexOf("file://") === 0) {
            return decodeURIComponent(s.slice(7));
        }
        return s.indexOf("/") === 0 ? s : "";
    }

    function selectedThemeId() {
        if (kaiki && kaiki.themes && selectedIdx >= 0 && selectedIdx < kaiki.themes.length) {
            return kaiki.themes[selectedIdx].id || "";
        }
        return kaiki ? (kaiki.themeId || "") : "";
    }

    function importBundlePath(path) {
        if (!kaiki || panel.busy || !path) return;
        panel.busy = true;
        panel.statusIsError = false;
        panel.statusMsg = "Importing theme bundle...";
        kaiki.call("v1/theme.import", { path: path }, function(res, err) {
            panel.busy = false;
            if (err) {
                panel.statusIsError = true;
                panel.statusMsg = "Import failed: " + err.message;
                return;
            }
            panel.statusIsError = false;
            panel.statusMsg = "Imported " + (res ? res.theme_id : "theme");
            kaiki.refreshThemes();
        });
    }

    function exportSelectedTheme(outPath) {
        var tid = selectedThemeId();
        if (!kaiki || panel.busy || !tid || !outPath) return;
        panel.busy = true;
        panel.statusIsError = false;
        panel.statusMsg = "Exporting " + tid + "...";
        kaiki.call("v1/theme.export", { id: tid, output: outPath }, function(res, err) {
            panel.busy = false;
            if (err) {
                panel.statusIsError = true;
                panel.statusMsg = "Export failed: " + err.message;
                return;
            }
            panel.statusIsError = false;
            panel.statusMsg = "Exported " + tid + " -> " + (res ? res.output_path : outPath);
        });
    }

    FileDialog {
        id: importDialog
        title: "Import Theme Bundle"
        fileMode: FileDialog.OpenFile
        nameFilters: ["Kaiki Themes (*.tar.gz *.tgz)", "All files (*)"]
        onAccepted: {
            var p = panel.urlToLocalPath(selectedFile);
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
            var p = panel.urlToLocalPath(selectedFile);
            if (p) panel.exportSelectedTheme(p);
        }
    }

    function syncSelectedToActive() {
        if (!kaiki || !kaiki.themes || kaiki.themes.length === 0) return;
        for (var i = 0; i < kaiki.themes.length; i++) {
            if (kaiki.themes[i].active) {
                selectedIdx = i;
                listView.positionViewAtIndex(i, ListView.Contain);
                return;
            }
        }
        if (selectedIdx >= kaiki.themes.length) selectedIdx = 0;
    }

    function applyTarget(targetId) {
        if (!kaiki || panel.busy || !targetId) return;
        panel.confirmDeleteId = "";
        panel.busy = true;
        panel.statusIsError = false;
        panel.statusMsg = "Applying " + targetId + "...";
        kaiki.call("v1/theme.switch", { target: targetId }, function(res, err) {
            panel.busy = false;
            panel.statusIsError = !!err;
            panel.statusMsg = err ? ("Error: " + err.message) : ("Applied " + targetId);
        });
    }

    function deleteTheme(targetId) {
        if (!kaiki || panel.busy || !targetId) return;
        panel.confirmDeleteId = "";
        panel.busy = true;
        panel.statusIsError = false;
        panel.statusMsg = "Deleting " + targetId + "...";
        kaiki.call("v1/theme.delete", { id: targetId }, function(res, err) {
            panel.busy = false;
            if (err) {
                panel.statusIsError = true;
                panel.statusMsg = "Delete failed: " + err.message;
                return;
            }
            panel.statusIsError = false;
            panel.statusMsg = ((res && res.builtin_restored) ? "Built-in " + targetId + " is back, your copy is deleted" : "Deleted " + targetId) + ((res && res.backup_path) ? " (backup saved)" : "");
            kaiki.refreshThemes();
            kaiki.refreshTheme();
        });
    }

    function moveSelection(delta) {
        if (!kaiki || !kaiki.themes || kaiki.themes.length === 0) return;
        panel.confirmDeleteId = "";
        var len = kaiki.themes.length;
        selectedIdx = (selectedIdx + delta + len) % len;
        listView.positionViewAtIndex(selectedIdx, ListView.Contain);
    }

    onKaikiChanged: syncSelectedToActive()
    Component.onCompleted: syncSelectedToActive()

    Connections {
        target: panel.kaiki
        function onThemesChanged() {
            panel.syncSelectedToActive();
        }
    }

    // The second click deletes only when it is a decision of its own: the rest
    // of a double (or triple) click falls into this pause and is ignored.
    Timer {
        id: deletePause
        interval: Application.styleHints.mouseDoubleClickInterval
    }

    function askDelete(targetId) {
        if (panel.confirmDeleteId !== targetId) {
            panel.confirmDeleteId = targetId;
            panel.statusIsError = false;
            panel.statusMsg = "Click Del? again to delete " + targetId + " (Esc cancels)";
        } else if (!deletePause.running) {
            panel.deleteTheme(targetId);
            return;
        }
        deletePause.restart();
    }

    // The window closes on an Escape shortcut, which wins over a key handler:
    // the open question claims the key first.
    Keys.onShortcutOverride: function(event) {
        event.accepted = event.key === Qt.Key_Escape && panel.confirmDeleteId !== "";
    }
    Keys.onPressed: function(event) {
        if (event.key === Qt.Key_Up || event.key === Qt.Key_K) {
            moveSelection(-1);
            event.accepted = true;
        } else if (event.key === Qt.Key_Down || event.key === Qt.Key_J) {
            moveSelection(1);
            event.accepted = true;
        } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            if (kaiki && kaiki.themes && selectedIdx >= 0 && selectedIdx < kaiki.themes.length) {
                applyTarget(kaiki.themes[selectedIdx].id);
            }
            event.accepted = true;
        } else if (event.key === Qt.Key_Left || event.key === Qt.Key_H) {
            applyTarget("prev");
            event.accepted = true;
        } else if (event.key === Qt.Key_Right || event.key === Qt.Key_L) {
            applyTarget("next");
            event.accepted = true;
        } else if (event.key === Qt.Key_I) {
            importDialog.open();
            event.accepted = true;
        } else if (event.key === Qt.Key_E) {
            exportDialog.open();
            event.accepted = true;
        } else if (event.key === Qt.Key_Escape) {
            if (panel.confirmDeleteId !== "") {
                panel.confirmDeleteId = "";
                panel.statusMsg = "";
            } else if (shellRoot) {
                shellRoot.activePanel = "";
            }
            event.accepted = true;
        }
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        Text {
            Layout.fillWidth: true
            textFormat: Text.PlainText
            text: kaiki ? ("Active: " + kaiki.themeLabel + " (" + kaiki.themeShort + " · " + kaiki.themeVariant + ")") : ""
            color: kaiki ? kaiki.fg1 : "#a4a4ae"
            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
            font.pixelSize: 12
            elide: Text.ElideRight
        }

        Rectangle {
            implicitWidth: impBtnTxt.implicitWidth + 16
            height: 24
            radius: 6
            color: impBtnM.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
            border.width: 1
            border.color: kaiki ? kaiki.accent1 : "#dcdcde"

            Text {
                id: impBtnTxt
                anchors.centerIn: parent
                text: "+ Import"
                color: impBtnM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.accent1 : "#dcdcde")
                Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                font.pixelSize: 11
                font.bold: true
            }

            MouseArea {
                id: impBtnM
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: importDialog.open()
            }
        }

        Rectangle {
            implicitWidth: expBtnTxt.implicitWidth + 16
            height: 24
            radius: 6
            color: expBtnM.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
            border.width: 1
            border.color: kaiki ? kaiki.borderIn : "#27272e"

            Text {
                id: expBtnTxt
                anchors.centerIn: parent
                text: "Export"
                color: expBtnM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                font.pixelSize: 11
                font.bold: true
            }

            MouseArea {
                id: expBtnM
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: exportDialog.open()
            }
        }
    }

    Item {
        Layout.fillWidth: true
        Layout.fillHeight: true

        DropArea {
            id: bundleDropArea
            anchors.fill: parent
            z: 5

            onEntered: function(drag) {
                drag.accept(Qt.CopyAction);
            }

            onDropped: function(drop) {
                if (!drop.hasUrls || drop.urls.length === 0) return;
                var p = panel.urlToLocalPath(drop.urls[0]);
                if (p) panel.importBundlePath(p);
            }
        }

        ListView {
            id: listView
            anchors.fill: parent
        clip: true
        spacing: 8
        model: kaiki ? kaiki.themes : []

        delegate: Rectangle {
            id: themeCard
            required property var modelData
            required property int index
            property bool isFocused: panel.selectedIdx === index
            property bool confirmingDelete: panel.confirmDeleteId === modelData.id
            width: listView.width
            height: 60
            radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 10, 12))
            color: modelData.active
                ? (kaiki ? kaiki.accent1 : "#dcdcde")
                : ((rowMouse.containsMouse || isFocused) ? (kaiki ? kaiki.bg2 : "#19191e") : (kaiki ? kaiki.bg0 : "#09090b"))
            border.width: isFocused ? 2 : 1
            border.color: modelData.active
                ? (kaiki ? kaiki.accent1 : "#dcdcde")
                : (isFocused ? (kaiki ? kaiki.accent1 : "#dcdcde") : (rowMouse.containsMouse ? (kaiki ? kaiki.accent2 : "#8e9099") : (kaiki ? kaiki.borderIn : "#27272e")))

            MouseArea {
                id: rowMouse
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onEntered: panel.selectedIdx = index
                onClicked: panel.applyTarget(modelData.id)
            }

            Rectangle {
                visible: isFocused
                width: 3
                height: parent.height - 14
                anchors.left: parent.left
                anchors.leftMargin: 4
                anchors.verticalCenter: parent.verticalCenter
                radius: 2
                color: modelData.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.accent1 : "#dcdcde")
            }

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 14
                anchors.rightMargin: 12
                anchors.topMargin: 10
                anchors.bottomMargin: 10
                spacing: 12

                Text {
                    textFormat: Text.PlainText
                    text: modelData.icon_glyph || "󰏘"
                    color: modelData.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.accent1 : "#dcdcde")
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 18
                }

                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 2

                    Text {
                        textFormat: Text.PlainText
                        text: modelData.label || modelData.id
                        color: modelData.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 13
                        font.bold: true
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }

                    Text {
                        // A theme whose file is broken has only an id and the reason.
                        text: modelData.error ? modelData.error : modelData.short + " · " + modelData.variant + " · " + modelData.id
                        textFormat: Text.PlainText
                        color: modelData.active ? (kaiki ? kaiki.accent1Fg : "#09090b")
                            : (modelData.error ? (kaiki ? kaiki.err : "#cf8c8c") : (kaiki ? kaiki.muted : "#666670"))
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 11
                        elide: Text.ElideRight
                        Layout.fillWidth: true
                    }
                }

                Row {
                    spacing: 4
                    visible: !!(modelData.swatches && modelData.swatches.length > 0)
                    Repeater {
                        model: modelData.swatches || []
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
                    visible: !!modelData.active
                    text: "ACTIVE"
                    color: kaiki ? kaiki.accent1Fg : "#09090b"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 10
                    font.bold: true
                }

                Rectangle {
                    visible: !modelData.builtin
                    implicitWidth: delBtnTxt.implicitWidth + 12
                    height: 24
                    radius: 6
                    color: themeCard.confirmingDelete
                        ? (kaiki ? kaiki.err : "#cf8c8c")
                        : (delBtnM.containsMouse ? (kaiki ? kaiki.err : "#cf8c8c") : (kaiki ? kaiki.bg1 : "#111114"))
                    border.width: 1
                    border.color: (themeCard.confirmingDelete || delBtnM.containsMouse)
                        ? (kaiki ? kaiki.err : "#cf8c8c")
                        : (kaiki ? kaiki.borderIn : "#27272e")
                    Behavior on border.color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }

                    Text {
                        id: delBtnTxt
                        anchors.centerIn: parent
                        text: themeCard.confirmingDelete ? "Del?" : "✕"
                        color: (themeCard.confirmingDelete || delBtnM.containsMouse)
                            ? (kaiki ? kaiki.accent1Fg : "#09090b")
                            : (modelData.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.muted : "#666670"))
                        font.family: kaiki ? kaiki.fontMono : "JetBrainsMono Nerd Font"
                        font.pixelSize: 10
                        font.bold: true
                    }

                    MouseArea {
                        id: delBtnM
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: panel.askDelete(modelData.id)
                    }
                }
            }
        }
        }
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        Text {
            textFormat: Text.PlainText
            text: panel.statusMsg !== "" ? panel.statusMsg : "↑↓/jk select · Enter apply · I import · E export · Esc close"
            color: panel.statusIsError ? (kaiki ? kaiki.err : "#cf8c8c") : (kaiki ? kaiki.muted : "#666670")
            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
            font.pixelSize: 11
            // Errors such as an import collision name the theme and its
            // existing copy after a fixed prefix; one elided line hid them.
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            Layout.fillWidth: true
        }

        Repeater {
            model: [
                { label: "← Prev", dir: "prev" },
                { label: "Next →", dir: "next" }
            ]
            delegate: Rectangle {
                required property var modelData
                width: 92
                height: 32
                radius: Math.max(4, Math.min(kaiki ? kaiki.uiRadius : 8, 10))
                color: navMouse.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
                Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                border.width: 1
                border.color: kaiki ? kaiki.borderIn : "#27272e"

                Text {
                    anchors.centerIn: parent
                    text: modelData.label
                    color: navMouse.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 12
                    font.bold: true
                }

                MouseArea {
                    id: navMouse
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: panel.applyTarget(modelData.dir)
                }
            }
        }
    }
}
