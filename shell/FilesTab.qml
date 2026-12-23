import QtQuick
import QtQuick.Layouts
import Quickshell

// Settings hub section: the files a user may edit, by group, each with its
// state. It only reads: Enter asks kaikid to open the file in the editor,
// and kaikid opens nothing but a file of this list (v1/config.open takes an
// id, never a path).
SettingsSection {
    id: root

    sectionId: "files"
    title: "Files"
    hint: "↑↓ · Enter open · Y copy path · " + (root.currentFile && root.currentFile.section ? "G its section · " : "") + "R reload"
    entryItem: fileList

    // The rows, in kaikid's order; the first of each group carries its title.
    property var files: []
    property string opensWith: ""
    readonly property var currentFile: files.length > 0 && fileList.currentIndex >= 0 ? files[fileList.currentIndex] : null
    readonly property string home: Quickshell.env("HOME") || ""

    // Asks the hub to show another section.
    signal sectionRequested(string id)

    function shortPath(path) {
        return root.home !== "" && path.indexOf(root.home + "/") === 0 ? "~" + path.slice(root.home.length) : path;
    }

    function load() {
        kaiki.call("v1/config.files", null, function(res, err) {
            if (err) {
                root.statusMessage("Files error: " + err.message, true);
                return;
            }
            var titles = {};
            (res.groups || []).forEach(function(g) { titles[g.id] = g.title; });
            var rows = [];
            var last = "";
            (res.files || []).forEach(function(f) {
                f.groupTitle = f.group !== last ? (titles[f.group] || f.group) : "";
                last = f.group;
                rows.push(f);
            });
            var keep = fileList.currentIndex;
            root.opensWith = res.opens_with || "";
            root.files = rows;
            fileList.showRow(Math.max(0, keep));
        });
    }

    function open(file) {
        if (!file) return;
        kaiki.call("v1/config.open", { id: file.id }, function(res, err) {
            if (err) {
                root.statusMessage(err.message, true);
                return;
            }
            root.statusMessage("Opened " + file.id + " with " + res.opens_with, false);
        });
    }

    function copyPath(file) {
        if (!file) return;
        Quickshell.clipboardText = file.path;
        root.statusMessage("Copied " + root.shortPath(file.path), false);
    }

    // What Enter does on the row, or why it does nothing.
    function openNote(file) {
        if (file.state === "missing") return "Not there yet: the defaults apply. Create the file to change them.";
        if (file.state === "built-in") return "Built in. `kaiki config edit --override " + file.id.replace("templates/", "") + "` makes your own copy.";
        if (root.opensWith === "") return "Nothing to open it with: set $EDITOR for kaikid or install xdg-open.";
        return "Enter opens it with " + root.opensWith + ".";
    }

    function handleKey(event) {
        switch (event.key) {
        case Qt.Key_Y: copyPath(root.currentFile); break;
        case Qt.Key_R: load(); break;
        case Qt.Key_G:
            if (!root.currentFile || !root.currentFile.section) return false;
            root.sectionRequested(root.currentFile.section);
            break;
        default: return false;
        }
        return true;
    }

    // The files change behind the hub's back (an editor, a theme switch), so
    // the list is read again each time the section shows.
    onVisibleChanged: if (visible) load()
    Component.onCompleted: if (visible) load()

    ColumnLayout {
        anchors.fill: parent
        spacing: 8

        SettingList {
            id: fileList
            // The list is the section's one control: the keys work on it
            // as soon as the section shows.
            focus: true
            Layout.fillWidth: true
            Layout.fillHeight: true
            kaiki: root.kaiki
            model: root.files
            emptyText: "No files listed: kaikid is not answering."
            onActivated: function(file) { root.open(file); }
            delegate: FileRow {
                kaiki: root.kaiki
                onClicked: {
                    fileList.currentIndex = index;
                    fileList.forceActiveFocus();
                }
                required property int index
            }
        }

        // The row the keyboard is on, in full: where it is and what to know.
        Rectangle {
            Layout.fillWidth: true
            implicitHeight: detail.implicitHeight + 14
            radius: Math.max(4, Math.min(kaiki.uiRadius, 10))
            color: kaiki.bg0
            border.width: 1
            border.color: root.currentFile && root.currentFile.state === "broken" ? kaiki.err : kaiki.borderIn

            ColumnLayout {
                id: detail
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                anchors.margins: 10
                spacing: 2

                Text {
                    Layout.fillWidth: true
                    text: root.currentFile ? root.shortPath(root.currentFile.path) : ""
                    color: kaiki.fg0
                    font.family: kaiki.fontMono
                    font.pixelSize: 11
                    elide: Text.ElideMiddle
                }
                Text {
                    Layout.fillWidth: true
                    visible: text !== ""
                    text: {
                        var f = root.currentFile;
                        if (!f) return "";
                        if (f.error) return "Does not parse: " + f.error;
                        if (f.instead) return "Edits do not last: " + f.instead + ".";
                        if (f.shadows_builtin) return "Replaces the built-in theme of the same id.";
                        return "";
                    }
                    color: root.currentFile && root.currentFile.error ? kaiki.err : kaiki.warn
                    font.family: kaiki.fontUI
                    font.pixelSize: 10
                    wrapMode: Text.Wrap
                    maximumLineCount: 3
                    elide: Text.ElideRight
                }
                Text {
                    Layout.fillWidth: true
                    text: root.currentFile ? root.openNote(root.currentFile) : ""
                    color: kaiki.muted
                    font.family: kaiki.fontUI
                    font.pixelSize: 10
                    elide: Text.ElideRight
                }
            }
        }
    }
}
