import QtQuick
import QtQuick.Layouts
import QtQuick.Controls

// The keybind board (SUPER + /): every bind at once, in columns of groups, or
// one group by its tab. A search dims what does not match and moves nothing,
// so a key keeps the place the eye has learned.
ColumnLayout {
    id: panel

    required property var kaiki
    required property var shellRoot

    // The whole list, in config order; a search never replaces it.
    property var entries: []
    // The last answer to a search: the ids it found, and its media keys, which
    // the whole list leaves out.
    property var hits: ({})
    property int hitCount: 0
    property var extras: []
    property string shownQuery: ""
    property bool loaded: false
    property string loadError: ""
    // What came of opening the selected bind's file.
    property string openNote: ""
    property bool openFailed: false
    // Hyprland gave no binds, so kaikid answered with the shipped defaults.
    property bool showsDefaults: false

    // A place in the rows of the whole board: the entries, then the extras.
    property int selectedIdx: 0
    readonly property int rowCount: entries.length + extras.length
    readonly property var selectedEntry: rowCount === 0 || (shownQuery !== "" && hitCount === 0) ? null : entryAt(selectedIdx)
    // The row items by index, for moving sideways and for scrolling.
    property var rowItems: ({})

    // [{ title, first, rows }]: neighbours that share a group.
    readonly property var groups: grouped(entries, 0)
    // The group whose tab is open, or "" for all of them. A search covers every
    // group whatever the tab, so that a match is never hidden; the tab is back
    // when the field is empty.
    readonly property string tab: shellRoot.keybindsGroup
    readonly property var tabGroup: groups.find(function(g) { return g.title === tab; }) || null
    readonly property var shownGroups: shownQuery === "" && tabGroup ? [tabGroup] : groups
    readonly property var extraGroups: grouped(extras, entries.length)
    readonly property int columnGap: 24
    readonly property int columnCount: columnsThatFit(board.width, actionMetrics.height, keyMetrics.height)
    readonly property real columnWidth: columnCount === 1 ? Math.min(board.width - 8, 560)
        : (board.width - 8 - (columnCount - 1) * columnGap) / columnCount
    readonly property var columns: balanced(shownGroups, columnCount, columnWidth, actionMetrics.height)

    readonly property bool nothingFound: !failed && loaded && shownQuery !== "" && hitCount === 0
    readonly property bool failed: !kaiki.connected || loadError !== ""
    readonly property string statusText: {
        if (!kaiki.connected) return entries.length > 0 ? "kaikid is not running, so this list may be out of date."
                                                        : "kaikid is not running, so the keybinds cannot be read.";
        if (loadError !== "") return "Could not read the keybinds: " + loadError;
        if (!loaded) return "";
        if (nothingFound) return "Nothing is bound to “" + shownQuery + "”.";
        if (showsDefaults) return "Could not read your binds from Hyprland. These are the shipped defaults.";
        if (entries.length === 0) return "No keybinds to show.";
        return "";
    }
    readonly property string statusAction: {
        if (!kaiki.connected) return "";
        if (loadError !== "") return "Try again";
        return nothingFound ? "Clear the search" : "";
    }

    FontMetrics { id: actionMetrics; font.family: panel.kaiki.fontUI; font.pixelSize: 12 }
    FontMetrics { id: keyMetrics; font.family: panel.kaiki.fontUI; font.pixelSize: 11; font.bold: true }

    function entryAt(index) {
        return index < entries.length ? entries[index] : extras[index - entries.length];
    }

    function grouped(list, offset) {
        var out = [];
        for (var i = 0; i < list.length; i++) {
            var title = list[i].group || "";
            if (out.length === 0 || out[out.length - 1].title !== title) out.push({ title: title, mark: list[i].group_mark || "", first: offset + i, rows: [] });
            out[out.length - 1].rows.push(list[i]);
        }
        return out;
    }

    // The room a row needs beside its action, as KeybindRow lays it out.
    function keysWidth(e) {
        var finals = e.final_caps || (e.caps || []).slice(-1);
        var w = finals.reduce(function(sum, cap) { return sum + 3 + Math.max(22, keyMetrics.advanceWidth(cap) + 12); }, 0);
        var mods = (e.caps || []).slice(0, -1).join(" ");
        return w + (mods === "" ? 0 : keyMetrics.advanceWidth(mods) + 7) + 26;
    }

    // As many columns as leave most rows on one line and give every row room for
    // a word or two: what is longer wraps. The heights are passed only so that a
    // font change measures again.
    function columnsThatFit(width, actionHeight, keyHeight) {
        if (entries.length === 0) return 1;
        var letter = actionMetrics.averageCharacterWidth, least = 0;
        var usual = entries.map(function(e) {
            var action = actionMetrics.advanceWidth(e.action || ""), keys = keysWidth(e);
            least = Math.max(least, keys + Math.min(action, 12 * letter));
            return keys + Math.min(action, 22 * letter);
        }).sort(function(a, b) { return a - b; });
        var need = Math.max(least, usual[Math.floor(0.85 * (usual.length - 1))]);
        return Math.max(1, Math.min(3, shownGroups.length, Math.floor((width - 8 + columnGap) / (need + columnGap))));
    }

    // An estimate: only the split into columns uses it.
    function groupHeight(g, width, lineHeight) {
        return g.rows.reduce(function(sum, e) {
            var lines = Math.ceil(actionMetrics.advanceWidth(e.action || "") / Math.max(40, width - keysWidth(e)));
            return sum + Math.max(28, Math.max(1, lines) * lineHeight + 8);
        }, 40);
    }

    // Splits the groups into columns in config order so that the tallest column
    // is as short as it can be.
    function balanced(list, count, width, lineHeight) {
        var heights = list.map(function(g) { return groupHeight(g, width, lineHeight); });
        function best(from, left) {
            if (left === 1 || from === list.length)
                return { top: heights.slice(from).reduce(function(a, b) { return a + b; }, 0), cuts: [list.slice(from)] };
            var found = null, own = 0;
            for (var to = from + 1; to <= list.length - (left - 1); to++) {
                own += heights[to - 1];
                var rest = best(to, left - 1), top = Math.max(own, rest.top);
                if (!found || top < found.top) found = { top: top, cuts: [list.slice(from, to)].concat(rest.cuts) };
            }
            return found;
        }
        return list.length === 0 ? [] : best(0, Math.min(count, list.length)).cuts;
    }

    // The column with the most room at its end, for the media keys of a search.
    readonly property int shortestColumn: {
        var tops = columns.map(function(list) {
            return list.reduce(function(sum, g) { return sum + groupHeight(g, columnWidth, actionMetrics.height); }, 0);
        });
        return tops.indexOf(Math.min.apply(null, tops));
    }

    function loadBoard() {
        kaiki.call("v1/keybinds.list", { category: "", query: "" }, function(res, err) {
            // What is on screen stays until kaikid is back.
            if (!panel || (err && !kaiki.connected)) return;
            loadError = err ? (err.message || String(err)) : "";
            if (err) return;
            var list = res || [];
            showsDefaults = list.length > 0 && list.every(function(e) { return e.source === "catalog"; });
            if (JSON.stringify(list) !== JSON.stringify(entries)) {
                var held = selectedEntry ? selectedEntry.id : "";
                extras = [];
                rowItems = ({});
                entries = list;
                selectedIdx = Math.max(0, list.findIndex(function(e) { return e.id === held; }));
            }
            loaded = true;
            search();
        });
    }

    function search() {
        var query = searchInput.text.trim();
        if (query === "") {
            showHits("", []);
            return;
        }
        kaiki.call("v1/keybinds.list", { category: "", query: query }, function(res, err) {
            // The answer to an earlier letter says nothing now.
            if (!panel || query !== searchInput.text.trim() || (err && !kaiki.connected)) return;
            loadError = err ? (err.message || String(err)) : "";
            if (!err) showHits(query, res || []);
        });
    }

    function showHits(query, list) {
        var found = {};
        list.forEach(function(e) { found[e.id] = true; });
        extras = list.filter(function(e) { return e.search_only; });
        hits = found;
        hitCount = list.length;
        shownQuery = query;
        if (list.length === 0) {
            var open = stops();
            if (open.length > 0 && open.indexOf(selectedIdx) < 0) select(open[0]);
            return;
        }
        // kaikid ranks the answer, so its first row is the best one.
        for (var i = 0; i < rowCount; i++) {
            if (entryAt(i).id === list[0].id) return select(i);
        }
        // The config was reloaded since the board was read.
        loadBoard();
    }

    function matches(entry) {
        return shownQuery === "" || hits[entry.id] === true;
    }

    function onTab(index) {
        return shownQuery !== "" || !tabGroup || (index >= tabGroup.first && index < tabGroup.first + tabGroup.rows.length);
    }

    // The rows the keyboard stops at: those of the open tab, or what a search found.
    function stops() {
        var out = [];
        for (var i = 0; i < rowCount; i++) if (onTab(i) && matches(entryAt(i))) out.push(i);
        return out;
    }

    function openTab(title) {
        shellRoot.keybindsGroup = title;
        // An emptied field asks for nothing: the answer is known.
        if (searchInput.text !== "") searchInput.clear();
        var open = stops();
        if (open.length > 0) select(open[0]);
    }

    function stepTab(delta) {
        var titles = [""].concat(groups.map(function(g) { return g.title; }));
        var here = tabGroup ? titles.indexOf(tab) : 0;
        openTab(titles[(here + delta + titles.length) % titles.length]);
    }

    function select(index) {
        selectedIdx = index;
        // The items of new rows are placed after this call.
        Qt.callLater(reveal);
    }

    function reveal() {
        var item = rowItems[selectedIdx];
        if (!item) return;
        var top = item.mapToItem(content, 0, 0).y;
        // The first row of a group brings its heading along.
        if (item.first) top -= 34;
        var bottom = item.mapToItem(content, 0, 0).y + item.height + 4;
        var y = board.contentY;
        if (bottom > y + board.height) y = bottom - board.height;
        if (top < y) y = top;
        board.contentY = Math.max(0, Math.min(y, board.contentHeight - board.height));
    }

    function step(delta) {
        var at = stops();
        if (at.length === 0) return;
        select(at[(at.indexOf(selectedIdx) + delta + at.length) % at.length]);
    }

    // The nearest row in the next column that has one, or a page up or down in
    // this column.
    function jump(columnDelta, pages) {
        var from = rowItems[selectedIdx];
        if (!from) return;
        var y = from.mapToItem(content, 0, 0).y + pages * Math.max(40, board.height - 60);
        var all = stops();
        for (var c = from.column + columnDelta; c >= 0 && c < columnCount; c += columnDelta) {
            var near = -1, best = Infinity;
            all.forEach(function(i) {
                var item = rowItems[i];
                if (!item || item.column !== c) return;
                var off = Math.abs(item.mapToItem(content, 0, 0).y - y);
                if (off < best) { best = off; near = i; }
            });
            if (near >= 0) return select(near);
            if (columnDelta === 0) return;
        }
    }

    function stepGroup(delta) {
        var all = stops();
        var firsts = groups.concat(extraGroups).map(function(g) {
            return all.find(function(i) { return i >= g.first && i < g.first + g.rows.length; });
        }).filter(function(i) { return i !== undefined; });
        if (firsts.length === 0) return;
        var here = 0;
        for (var n = 0; n < firsts.length; n++) if (firsts[n] <= selectedIdx) here = n;
        select(firsts[(here + delta + firsts.length) % firsts.length]);
    }

    function handleKey(event) {
        var all;
        // Ctrl is no typing, so this one works with text in the field as well.
        if (event.modifiers === Qt.ControlModifier && kaiki.shortcutKey(event) === Qt.Key_E) {
            openSelectedFile();
            event.accepted = true;
            return;
        }
        switch (event.key) {
        case Qt.Key_Up: step(-1); break;
        case Qt.Key_Down: step(1); break;
        // With text in the field these two move its cursor.
        case Qt.Key_Left: if (searchInput.text !== "") return; jump(-1, 0); break;
        case Qt.Key_Right: if (searchInput.text !== "") return; jump(1, 0); break;
        // A search spans the groups, so there Tab goes from one with a match to the next.
        case Qt.Key_Tab: if (shownQuery !== "") stepGroup(1); else stepTab(1); break;
        case Qt.Key_Backtab: if (shownQuery !== "") stepGroup(-1); else stepTab(-1); break;
        case Qt.Key_PageUp: jump(0, -1); break;
        case Qt.Key_PageDown: jump(0, 1); break;
        case Qt.Key_Home: all = stops(); if (all.length > 0) select(all[0]); break;
        case Qt.Key_End: all = stops(); if (all.length > 0) select(all[all.length - 1]); break;
        case Qt.Key_Escape: shellRoot.activePanel = ""; break;
        default: return;
        }
        event.accepted = true;
    }

    // The file of the selected bind, or, when the bind was not found, the one
    // that names its group.
    readonly property string selectedFile: selectedEntry ? selectedEntry.file || selectedEntry.group_file || "" : ""

    // Opens that file. Its id is one of v1/config.files, the only thing
    // v1/config.open takes.
    function openSelectedFile() {
        var entry = selectedEntry;
        if (!selectedFile) return;
        kaiki.call("v1/config.open", { id: selectedFile, line: entry.line || 0 }, function(res, err) {
            // The answer to a bind that is no longer selected would stand under another one.
            if (selectedEntry !== entry) return;
            openFailed = !!err;
            openNote = err ? "Could not open it: " + (err.message || String(err)) : "Opened with " + res.opens_with + ".";
        });
    }

    onSelectedEntryChanged: openNote = ""

    // What the selected bind is, beyond what its row shows.
    function details(e) {
        var parts = [[e.group, e.subgroup].filter(function(s) { return !!s; }).join(" › ")];
        if (e.trigger === "hold") parts.push("fires when the key is held");
        if (e.trigger === "release") parts.push("fires when the key is released");
        if (e.submap) parts.push("works only in the submap " + e.submap);
        if (e.search_only) parts.push("media key, listed only in a search");
        if (e.also_bound) {
            var others = entries.filter(function(o) {
                return o.id !== e.id && o.keys === e.keys && (o.submap || "") === (e.submap || "") && (o.trigger || "") === (e.trigger || "");
            }).map(function(o) { return o.action; });
            parts.push(others.length > 0 ? "the same key also runs: " + others.join(", ") : "the key has another bind");
        }
        return parts.filter(function(s) { return s !== ""; }).join(" · ");
    }

    function hint(moves, hasFile) {
        return moves + " · Tab next group" + (hasFile ? " · Ctrl+E open its file" : "") + " · Esc close";
    }

    spacing: 8

    Connections {
        target: panel.kaiki
        function onConnectedChanged() {
            if (panel.kaiki.connected) panel.loadBoard();
        }
        // A pack, or a part switched on or off, brought or took binds. If the group of the open tab went with
        // it, tabGroup is null and the board shows all groups.
        function onEventReceived(topic, type, data) {
            if (topic === "packs" || topic === "features") panel.loadBoard();
        }
    }

    Component.onCompleted: {
        loadBoard();
        searchInput.forceActiveFocus();
    }
    onActiveFocusChanged: if (activeFocus) searchInput.forceActiveFocus()

    TextField {
        id: searchInput
        Layout.fillWidth: true
        leftPadding: 12
        rightPadding: countText.implicitWidth + 24
        placeholderText: "Type a key or an action"
        placeholderTextColor: kaiki.noteColor
        color: kaiki.fg0
        font.family: kaiki.fontUI
        font.pixelSize: 13
        background: Rectangle {
            implicitHeight: 34
            radius: kaiki.corner(8)
            color: kaiki.bg0
            border.width: 1
            border.color: searchInput.activeFocus ? kaiki.accent1 : kaiki.borderIn
        }
        onTextChanged: panel.search()
        Keys.onPressed: function(event) { panel.handleKey(event); }

        Text {
            id: countText
            anchors.right: parent.right
            anchors.rightMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            visible: panel.entries.length > 0
            textFormat: Text.PlainText
            readonly property int shown: panel.tabGroup ? panel.tabGroup.rows.length : panel.entries.length
            text: panel.shownQuery === "" ? shown + (shown === 1 ? " bind" : " binds")
                                          : panel.hitCount + " of " + panel.rowCount
            color: kaiki.noteColor
            font.family: kaiki.fontUI
            font.pixelSize: 11
        }
    }

    // One tab a group, and one for the whole board.
    Flow {
        Layout.fillWidth: true
        visible: panel.groups.length > 1
        spacing: 6

        Repeater {
            model: [""].concat(panel.groups.map(function(g) { return g.title; }))
            delegate: SettingButton {
                required property string modelData
                kaiki: panel.kaiki
                settingFocusable: false
                label: modelData === "" ? "All" : modelData
                on: panel.shownQuery !== "" || !panel.tabGroup ? modelData === "" : panel.tab === modelData
                implicitHeight: 26
                onClicked: {
                    panel.openTab(modelData);
                    searchInput.forceActiveFocus();
                }
            }
        }
    }

    // A lasting notice under the field: it moves the board down once.
    BoardNotice {
        Layout.fillWidth: true
        visible: !panel.nothingFound && panel.statusText !== ""
    }

    component BoardNotice: Item {
        implicitHeight: Math.max(actionButton.implicitHeight, statusLine.implicitHeight) + 4

        Text {
            id: statusLine
            anchors.left: parent.left
            anchors.leftMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, parent.width - 24 - (actionButton.visible ? actionButton.width + 12 : 0))
            textFormat: Text.PlainText
            text: panel.statusText
            color: panel.failed ? kaiki.err : (panel.showsDefaults && !panel.nothingFound ? kaiki.warn : kaiki.fg0)
            font.family: kaiki.fontUI
            font.pixelSize: 12
            wrapMode: Text.Wrap
        }

        SettingButton {
            id: actionButton
            anchors.left: statusLine.right
            anchors.leftMargin: 12
            anchors.verticalCenter: parent.verticalCenter
            visible: panel.statusAction !== ""
            settingFocusable: false
            kaiki: panel.kaiki
            label: panel.statusAction
            implicitHeight: 24
            onClicked: {
                if (panel.loadError !== "") panel.loadBoard();
                else searchInput.clear();
                searchInput.forceActiveFocus();
            }
        }
    }

    // A heading and the rows of one group.
    component Group: Column {
        id: group
        required property var modelData
        required property int column
        width: panel.columnWidth
        bottomPadding: 10

        Item {
            width: parent.width
            opacity: group.modelData.rows.some(function(e) { return panel.matches(e); }) ? 1 : 0.32
            height: Math.max(30, headingText.implicitHeight + 12)

            Text {
                id: headingText
                x: 8
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, parent.width - x - 8)
                textFormat: Text.PlainText
                text: group.modelData.title
                color: kaiki.fg0
                font.family: kaiki.fontUI
                font.pixelSize: 13
                font.bold: true
                elide: Text.ElideRight
            }
            // The word closes the rule at the right edge, over the keys, so that
            // names start on one line down a column whatever the word's length.
            StyleMark {
                id: headingMark
                kaiki: panel.kaiki
                word: group.modelData.mark
                // The name is the content: a word that would leave the rule
                // under 16 px, or cut the name, is left out.
                room: headingText.implicitWidth + implicitWidth + 52 <= parent.width
                x: parent.width - width - 8
                anchors.baseline: headingText.baseline
                font.pixelSize: 13
            }
            Rectangle {
                anchors.left: headingText.right
                anchors.leftMargin: 10
                anchors.right: headingMark.visible ? headingMark.left : parent.right
                anchors.rightMargin: headingMark.visible ? 10 : 0
                anchors.verticalCenter: parent.verticalCenter
                height: 1
                color: kaiki.borderIn
            }
        }

        Repeater {
            model: group.modelData.rows
            delegate: KeybindRow {
                required property var modelData
                required property int index
                readonly property int place: group.modelData.first + index
                readonly property bool first: index === 0
                readonly property int column: group.column
                width: group.width
                kaiki: panel.kaiki
                entry: modelData
                selected: panel.selectedEntry !== null && panel.selectedIdx === place
                dim: !panel.matches(modelData)
                onClicked: panel.selectedIdx = place
                Component.onCompleted: panel.rowItems[place] = this
                Component.onDestruction: if (panel && panel.rowItems[place] === this) delete panel.rowItems[place]
            }
        }
    }

    Flickable {
        id: board
        Layout.fillWidth: true
        Layout.fillHeight: true
        clip: true
        contentWidth: width
        contentHeight: content.implicitHeight
        boundsBehavior: Flickable.StopAtBounds
        // Rows that a search or a reload added have their place only now.
        onContentHeightChanged: Qt.callLater(panel.reveal)

        Row {
            id: content
            spacing: panel.columnGap

            Repeater {
                model: panel.columns
                delegate: Column {
                    id: boardColumn
                    required property var modelData
                    required property int index
                    width: panel.columnWidth

                    Repeater {
                        model: boardColumn.modelData
                        delegate: Group { column: boardColumn.index }
                    }
                    // Media keys a search found: at the end, where they push nothing.
                    Repeater {
                        model: boardColumn.index === panel.shortestColumn ? panel.extraGroups : []
                        delegate: Group { column: boardColumn.index }
                    }
                }
            }
        }

        // Over the dimmed board and not above it, so that a search which finds
        // nothing moves nothing either.
        Rectangle {
            parent: board
            z: 3
            visible: panel.nothingFound
            width: parent.width
            // As tall as a group heading, so it covers the headings and no row.
            height: Math.max(30, nothingNotice.implicitHeight)
            color: kaiki.bg1

            BoardNotice {
                id: nothingNotice
                anchors.fill: parent
            }
        }

        SettingScrollMark {
            parent: board
            kaiki: panel.kaiki
            pane: board
        }
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: 1
        color: kaiki.borderIn
    }

    // The selected bind in full, and the keys of the board.
    GridLayout {
        Layout.fillWidth: true
        // By the longest hint, so that a bind without a file does not move the strip.
        columns: longestHint.width + 300 <= panel.width ? 2 : 1
        columnSpacing: 20
        rowSpacing: 4

        Column {
            Layout.fillWidth: true
            spacing: 2

            Text {
                width: parent.width
                textFormat: Text.PlainText
                text: panel.selectedEntry ? panel.selectedEntry.action : " "
                color: kaiki.fg0
                font.family: kaiki.fontUI
                font.pixelSize: 12
                font.bold: true
                wrapMode: Text.Wrap
            }
            Text {
                width: parent.width
                textFormat: Text.PlainText
                text: panel.selectedEntry ? (panel.selectedEntry.caps || []).join(" + ") + " · " + panel.details(panel.selectedEntry) : " "
                color: kaiki.noteColor
                font.family: kaiki.fontUI
                font.pixelSize: 11
                wrapMode: Text.Wrap
            }
            // The line stays when there is no file, so the strip keeps its height.
            Flow {
                width: parent.width
                spacing: 8

                Text {
                    id: fileText
                    readonly property string file: panel.selectedFile
                    // Not found there: said, so a guess does not pass for the bind's own file.
                    readonly property bool guess: file !== "" && !panel.selectedEntry.file
                    width: Math.min(implicitWidth, parent.width)
                    textFormat: Text.PlainText
                    text: guess ? "Not found; its group is in " + file : file || " "
                    color: fileMouse.containsMouse ? kaiki.fg0 : kaiki.noteColor
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    font.underline: file !== ""
                    elide: Text.ElideMiddle

                    MouseArea {
                        id: fileMouse
                        anchors.fill: parent
                        enabled: fileText.file !== ""
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: panel.openSelectedFile()
                    }
                }
                Text {
                    width: Math.min(implicitWidth, parent.width)
                    visible: panel.openNote !== ""
                    textFormat: Text.PlainText
                    text: panel.openNote
                    color: panel.openFailed ? kaiki.err : kaiki.fg1
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    wrapMode: Text.Wrap
                }
            }
        }

        TextMetrics {
            id: longestHint
            font: hintText.font
            text: panel.hint("↑↓←→ move", true)
        }

        Text {
            id: hintText
            Layout.alignment: Qt.AlignRight | Qt.AlignBottom
            textFormat: Text.PlainText
            text: panel.hint(searchInput.text !== "" ? "↑↓ next match" : panel.columnCount > 1 ? "↑↓←→ move" : "↑↓ move", panel.selectedFile !== "")
            color: kaiki.noteColor
            font.family: kaiki.fontUI
            font.pixelSize: 11
        }
    }
}
