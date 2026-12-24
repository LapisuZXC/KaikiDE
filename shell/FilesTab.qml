import QtQuick
import QtQuick.Layouts
import Quickshell

// Settings hub section: the files a user may edit, by group, each with what
// it controls and its state in words. It only reads: a click or Enter asks
// kaikid to open the file in the editor, and kaikid opens nothing but a file
// of this list (v1/config.open takes an id, never a path).
SettingsSection {
    id: root

    sectionId: "files"
    title: "Files"
    hint: "↑↓/jk move · " + (!root.currentRow ? "" : root.currentRow.fold ? (root.currentRow.open ? "Enter fold · " : "Enter unfold · ") : "Enter open · Y copy path · " + (root.currentRow.section ? "G its section · " : "")) + "R reload"
    entryItem: fileList

    // kaikid's list, as it came.
    property var files: []
    property var groupTitles: ({})
    property string opensWith: ""
    // The groups of files that are not on disk start folded: nothing in
    // them can be opened, and together they are half of the list.
    property var unfolded: ({})
    readonly property var folds: [
        { id: "built-in", title: "Built-in templates — not changed" },
        { id: "missing", title: "Not created — defaults apply" }
    ]
    // What the list shows: the broken files first, then the files on disk by
    // group (the first of a group carries its title), then the folded groups.
    readonly property var rows: {
        var broken = [], present = [], folded = {};
        root.files.forEach(function(f) {
            if (f.state === "broken") broken.push(f);
            else if (f.state === "missing" || f.state === "built-in") (folded[f.state] = folded[f.state] || []).push(f);
            else present.push(f);
        });
        var out = [];
        broken.forEach(function(f, i) { out.push(Object.assign({}, f, { groupTitle: i === 0 ? "Needs fixing" : "" })); });
        var last = "";
        present.forEach(function(f) {
            out.push(Object.assign({}, f, { groupTitle: f.group !== last ? (root.groupTitles[f.group] || f.group) : "" }));
            last = f.group;
        });
        root.folds.forEach(function(fold) {
            var inside = folded[fold.id] || [];
            if (inside.length === 0) return;
            var open = root.unfolded[fold.id] === true;
            out.push({ fold: true, foldId: fold.id, title: fold.title, count: inside.length, open: open });
            if (open) out = out.concat(inside);
        });
        return out;
    }
    readonly property var currentRow: rows.length > 0 && fileList.currentIndex >= 0 ? (rows[fileList.currentIndex] || null) : null
    readonly property var currentFile: currentRow && !currentRow.fold ? currentRow : null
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
            root.groupTitles = titles;
            root.opensWith = res.opens_with || "";
            root.setRows(function() { root.files = res.files || []; });
        });
    }

    // Changes what the rows are made of and keeps the keyboard's row: a
    // new model would put the list back on its first one.
    function setRows(change) {
        var keep = fileList.currentIndex;
        change();
        fileList.showRow(Math.max(0, keep));
    }

    // Why a file cannot be opened, or "" when it can.
    function cannotOpen(file) {
        if (file.state === "missing") return file.id + " is not created yet, so the defaults apply. Create " + root.shortPath(file.path) + " to change them.";
        if (file.state === "built-in") return "Built in. `kaiki config edit --override " + file.id.replace("templates/", "") + "` makes your own copy.";
        if (root.opensWith === "") return "Nothing to open it with: install neovim, or set $EDITOR for kaikid.";
        return "";
    }

    // What to know about a file that did open.
    function openedNote(file) {
        if (file.error) return " It does not parse: " + file.error;
        if (file.instead) return " Edits do not last: " + file.instead + ".";
        return "";
    }

    // A click or Enter on a row: unfold a group, open a file, or say why
    // the file cannot be opened.
    function activate(row) {
        if (!row) return;
        if (row.fold) {
            root.setRows(function() {
                var next = Object.assign({}, root.unfolded);
                next[row.foldId] = !row.open;
                root.unfolded = next;
            });
            // The files of the group follow its header: bring them into view.
            if (!row.open) fileList.showRowAtTop(fileList.currentIndex);
            return;
        }
        var reason = root.cannotOpen(row);
        if (reason !== "") {
            root.statusMessage(reason, false);
            return;
        }
        kaiki.call("v1/config.open", { id: row.id }, function(res, err) {
            if (err) {
                root.statusMessage(err.message, true);
                return;
            }
            root.statusMessage("Opened " + row.id + " with " + res.opens_with + "." + root.openedNote(row), !!row.error);
        });
    }

    function copyPath(file) {
        if (!file) return;
        Quickshell.clipboardText = file.path;
        root.statusMessage("Copied " + root.shortPath(file.path), false);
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

    Connections {
        target: root.kaiki
        function onConnectedChanged() {
            if (root.visible && root.kaiki.connected) root.load();
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 8

        Text {
            Layout.fillWidth: true
            leftPadding: 2
            textFormat: Text.PlainText
            text: "The files behind these settings. Click one, or press Enter, to open it in " + (root.opensWith || "your editor") + "."
            color: kaiki.fg1
            font.family: kaiki.fontUI
            font.pixelSize: 11
            elide: Text.ElideRight
        }

        SettingList {
            id: fileList
            // The list is the section's one control: the keys work on it
            // as soon as the section shows.
            focus: true
            Layout.fillWidth: true
            Layout.fillHeight: true
            kaiki: root.kaiki
            model: root.rows
            emptyText: root.kaiki.connected ? "Reading the files..." : ""
            onActivated: function(row) { root.activate(row); }
            delegate: FileRow {
                required property int index

                kaiki: root.kaiki
                onClicked: {
                    fileList.currentIndex = index;
                    fileList.forceActiveFocus();
                    root.activate(modelData);
                }
                onSectionClicked: root.sectionRequested(modelData.section)
            }
        }
    }
}
