import QtQuick
import QtQuick.Layouts
import QtQuick.Controls

ColumnLayout {
    id: panel
    required property var kaiki
    required property var shellRoot
    // Groups come from the `[Group]` description prefix in the user's keybind modules,
    // in config order; "All" shows every group under its own header.
    readonly property string allGroup: "All"
    property string group: allGroup
    property var groups: [allGroup]
    property int selectedIdx: 0
    readonly property int smallRadius: Math.max(4, Math.min(kaiki.uiRadius, 10))
    // Caps of every bind seen so far, so the column does not jump while typing.
    property var widestCaps: []
    // One column for all rows, as wide as the widest combo. Past half the panel
    // the caps wrap instead: a cut combo would hide the key that matters.
    readonly property int keysColumnWidth: {
        var widest = 220;
        for (var i = 0; i < widestCaps.length; i++)
            widest = Math.max(widest, capsWidth(widestCaps[i], capMetrics.height, plusMetrics.height));
        return Math.min(widest, Math.max(220, Math.floor(panel.width / 2)));
    }

    // What the last answer was for: "" while the whole list is shown.
    property string shownQuery: ""
    property bool loaded: false
    property string loadError: ""
    // Matches that the chosen group leaves out.
    property int elsewhere: 0
    // Hyprland gave no binds, so kaikid answered with the shipped defaults.
    property bool showsDefaults: false

    readonly property string notice: {
        if (rows.count === 0) return "";
        if (!kaiki.connected) return "kaikid is not running, so this list may be out of date.";
        if (loadError !== "") return "Could not refresh the keybinds: " + loadError;
        if (showsDefaults) return "Could not read your binds from Hyprland. These are the shipped defaults.";
        return "";
    }
    readonly property string emptyText: {
        if (rows.count > 0) return "";
        if (!kaiki.connected) return "kaikid is not running, so the keybinds cannot be read.";
        if (loadError !== "") return "Could not read the keybinds: " + loadError;
        if (!loaded) return "";
        if (elsewhere > 0) return "Nothing in " + group + " matches “" + shownQuery + "”.";
        if (shownQuery !== "") return "Nothing is bound to “" + shownQuery + "”.";
        return "No keybinds to show.";
    }
    readonly property string emptyAction: {
        if (emptyText === "" || !kaiki.connected) return "";
        if (loadError !== "") return "Try again";
        if (elsewhere > 0) return "Show " + elsewhere + " in other groups";
        return shownQuery !== "" ? "Clear the search" : "";
    }

    FontMetrics { id: capMetrics; font.family: kaiki.fontMono; font.pixelSize: 11; font.bold: true }
    FontMetrics { id: plusMetrics; font.family: kaiki.fontMono; font.pixelSize: 10 }

    // The heights are passed only so that a font change measures again.
    function capsWidth(caps, capHeight, plusHeight) {
        var total = 0;
        for (var i = 0; i < caps.length; i++)
            total += capWidth(capMetrics.advanceWidth(caps[i])) + (i > 0 ? Math.ceil(plusMetrics.advanceWidth("+")) + 8 : 0);
        return total + 2;
    }

    function capWidth(textWidth) { return Math.max(24, Math.ceil(textWidth) + 14); }

    function runEmptyAction() {
        if (loadError !== "") loadKeybinds();
        else if (elsewhere > 0) selectGroup(allGroup);
        else searchInput.clear();
        searchInput.forceActiveFocus();
    }

    spacing: 10

    function loadKeybinds() {
        var query = searchInput.text.trim();
        kaiki.call("v1/keybinds.list", { category: "", query: query }, function(res, err) {
            // What is on screen stays until kaikid is back.
            if (err && !kaiki.connected) return;
            loadError = err ? (err.message || String(err)) : "";
            if (err) return;
            var list = res || [];
            // Pills reflect the whole config, not the current search.
            if (query === "") {
                groups = [allGroup].concat(distinctGroups(list));
                if (groups.indexOf(group) < 0) group = allGroup;
                showsDefaults = list.length > 0 && list.every(function(e) { return e.source === "catalog"; });
                widestCaps = [];
            }
            var caps = widestCaps.slice();
            var others = 0;
            rows.clear();
            for (var i = 0; i < list.length; i++) {
                var e = list[i];
                if (group !== allGroup && e.group !== group) { others++; continue; }
                var entryCaps = e.caps || (e.keys || "").split("+");
                caps.push(entryCaps);
                rows.append({
                    caps: entryCaps.join("\n"),
                    action: e.action || "",
                    section: group === allGroup && query === "" ? (e.group || "") : "",
                    note: rowNote(e, query !== "")
                });
            }
            widestCaps = caps;
            elsewhere = others;
            shownQuery = query;
            loaded = true;
            selectedIdx = 0;
            kbList.positionViewAtBeginning();
        });
    }

    // The quiet text at the right end. Search results are ranked, not grouped, so
    // there each row names its group.
    function rowNote(e, searching) {
        var notes = [];
        if (e.trigger === "hold") notes.push("hold");
        if (e.trigger === "release") notes.push("on release");
        if (e.also_bound) notes.push("also bound");
        if (searching && e.group) notes.push(e.group);
        else if (e.subgroup) notes.push(e.subgroup);
        return notes.join(" · ");
    }

    function distinctGroups(list) {
        var seen = {};
        var out = [];
        for (var i = 0; i < list.length; i++) {
            var g = list[i].group || "";
            if (g === "" || seen[g]) continue;
            seen[g] = true;
            out.push(g);
        }
        return out;
    }

    function selectGroup(name) {
        group = name;
        loadKeybinds();
    }

    function cycleGroup(delta) {
        var idx = Math.max(0, groups.indexOf(group));
        selectGroup(groups[(idx + delta + groups.length) % groups.length]);
    }

    function moveSelection(delta) {
        if (rows.count === 0) return;
        selectedIdx = (selectedIdx + delta + rows.count) % rows.count;
        kbList.positionViewAtIndex(selectedIdx, ListView.Contain);
    }

    function selectRow(idx) {
        if (rows.count === 0) return;
        selectedIdx = Math.max(0, Math.min(rows.count - 1, idx));
        if (selectedIdx === 0) kbList.positionViewAtBeginning();
        else kbList.positionViewAtIndex(selectedIdx, ListView.Contain);
    }

    function pageRows() {
        return Math.max(1, Math.floor(kbList.height * rows.count / Math.max(1, kbList.contentHeight)) - 1);
    }

    function handleListKey(ev) {
        switch (ev.key) {
        case Qt.Key_PageDown: selectRow(selectedIdx + pageRows()); break;
        case Qt.Key_PageUp: selectRow(selectedIdx - pageRows()); break;
        case Qt.Key_Home: selectRow(0); break;
        case Qt.Key_End: selectRow(rows.count - 1); break;
        default: return;
        }
        ev.accepted = true;
    }

    Connections {
        target: panel.kaiki
        function onConnectedChanged() {
            if (panel.kaiki.connected) panel.loadKeybinds();
        }
    }

    Component.onCompleted: {
        loadKeybinds();
        searchInput.forceActiveFocus();
    }
    onActiveFocusChanged: {
        if (activeFocus) searchInput.forceActiveFocus();
    }

    TextField {
        id: searchInput
        Layout.fillWidth: true
        placeholderText: "Type to filter keybinds... (↑↓ scroll · Tab group · Esc close)"
        placeholderTextColor: kaiki.fg1
        color: kaiki.fg0
        font.family: kaiki.fontUI
        font.pixelSize: 13
        background: Rectangle {
            radius: panel.smallRadius
            color: kaiki.bg0
            border.width: 1
            border.color: searchInput.activeFocus ? kaiki.accent1 : kaiki.borderIn
        }
        onTextChanged: panel.loadKeybinds()
        Keys.onPressed: function(ev) { panel.handleListKey(ev); }
        Keys.onUpPressed: function(ev) { panel.moveSelection(-1); ev.accepted = true; }
        Keys.onDownPressed: function(ev) { panel.moveSelection(1); ev.accepted = true; }
        Keys.onTabPressed: function(ev) { panel.cycleGroup(1); ev.accepted = true; }
        Keys.onBacktabPressed: function(ev) { panel.cycleGroup(-1); ev.accepted = true; }
        Keys.onEscapePressed: function(ev) { panel.shellRoot.activePanel = ""; ev.accepted = true; }
    }

    Flow {
        Layout.fillWidth: true
        spacing: 8

        Repeater {
            model: panel.groups
            delegate: Rectangle {
                required property string modelData
                property bool selected: panel.group === modelData
                width: catTxt.implicitWidth + 20; height: Math.max(28, catTxt.implicitHeight + 10); radius: 7
                color: selected ? kaiki.accent1 : kaiki.bg0
                Behavior on color { ColorAnimation { duration: kaiki.hoverMs } }
                border.width: 1; border.color: kaiki.borderIn

                Text {
                    id: catTxt
                    anchors.centerIn: parent
                    textFormat: Text.PlainText
                    text: modelData
                    color: parent.selected ? kaiki.accent1Fg : kaiki.fg1
                    Behavior on color { ColorAnimation { duration: kaiki.hoverMs } }
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: parent.selected
                }

                MouseArea {
                    anchors.fill: parent; cursorShape: Qt.PointingHandCursor
                    onClicked: panel.selectGroup(modelData)
                }
            }
        }
    }

    ListModel {
        id: rows
    }

    Text {
        Layout.fillWidth: true
        visible: text !== ""
        textFormat: Text.PlainText
        text: panel.notice
        color: kaiki.fg1
        font.family: kaiki.fontUI
        font.pixelSize: 11
        wrapMode: Text.WordWrap
    }

    ListView {
        id: kbList
        Layout.fillWidth: true
        Layout.fillHeight: true
        clip: true
        spacing: 4
        model: rows

        ColumnLayout {
            // A plain child of a ListView would scroll with its content.
            parent: kbList
            anchors.centerIn: parent
            width: Math.min(parent.width - 40, 460)
            visible: panel.emptyText !== ""
            spacing: 10

            Text {
                Layout.fillWidth: true
                horizontalAlignment: Text.AlignHCenter
                textFormat: Text.PlainText
                text: panel.emptyText
                color: kaiki.fg1
                font.family: kaiki.fontUI
                font.pixelSize: 13
                wrapMode: Text.Wrap
            }

            Rectangle {
                Layout.alignment: Qt.AlignHCenter
                visible: panel.emptyAction !== ""
                implicitWidth: emptyActionText.implicitWidth + 24
                implicitHeight: emptyActionText.implicitHeight + 14
                radius: panel.smallRadius
                color: emptyActionArea.containsMouse ? kaiki.bg2 : kaiki.bg0
                border.width: 1
                border.color: kaiki.borderIn

                Text {
                    id: emptyActionText
                    anchors.centerIn: parent
                    textFormat: Text.PlainText
                    text: panel.emptyAction
                    color: kaiki.fg0
                    font.family: kaiki.fontUI
                    font.pixelSize: 12
                }

                MouseArea {
                    id: emptyActionArea
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: panel.runEmptyAction()
                }
            }
        }

        // Constant on purpose: changing it while the list holds rows crashes Qt.
        // Rows without a header carry an empty section instead.
        section.property: "section"
        section.criteria: ViewSection.FullString
        section.delegate: Item {
            required property string section
            width: kbList.width
            height: section === "" ? 0 : Math.max(30, sectionText.implicitHeight + 14)
            visible: section !== ""

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 4
                anchors.topMargin: 8
                spacing: 8

                Text {
                    id: sectionText
                    textFormat: Text.PlainText
                    text: section
                    color: kaiki.accent1
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: true
                    font.capitalization: Font.AllUppercase
                    font.letterSpacing: 1
                }

                Rectangle {
                    Layout.fillWidth: true
                    height: 1
                    color: kaiki.borderIn
                }
            }
        }

        delegate: Rectangle {
            id: row
            required property string caps
            required property string action
            required property string note
            required property int index
            property bool isFocused: panel.selectedIdx === index
            width: kbList.width
            height: Math.max(38, capsFlow.implicitHeight + 14, actionText.implicitHeight + 14)
            radius: panel.smallRadius
            color: isFocused ? kaiki.bg2 : "transparent"
            Behavior on color { enabled: !isFocused; ColorAnimation { duration: kaiki.hoverMs } }
            border.width: isFocused ? 1 : 0
            border.color: kaiki.accent1

            MouseArea {
                anchors.fill: parent
                onClicked: panel.selectedIdx = row.index
            }

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 10
                anchors.rightMargin: 12
                spacing: 12

                Item {
                    Layout.preferredWidth: panel.keysColumnWidth
                    Layout.fillHeight: true

                    Flow {
                        id: capsFlow
                        width: parent.width
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 4

                        Repeater {
                            model: row.caps === "" ? [] : row.caps.split("\n")
                            delegate: Row {
                                required property string modelData
                                required property int index
                                spacing: 4

                                Text {
                                    visible: index > 0
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: "+"
                                    color: kaiki.muted
                                    font.family: kaiki.fontMono
                                    font.pixelSize: 10
                                }

                                // Keycap: a raised face over a darker base edge.
                                Rectangle {
                                    width: panel.capWidth(capTxt.implicitWidth)
                                    height: 24
                                    radius: 5
                                    color: kaiki.borderIn

                                    Rectangle {
                                        anchors { left: parent.left; right: parent.right; top: parent.top }
                                        height: parent.height - 2
                                        radius: parent.radius
                                        color: row.isFocused ? kaiki.bg1 : kaiki.bg2
                                        Behavior on color { enabled: !row.isFocused; ColorAnimation { duration: kaiki.hoverMs } }
                                        border.width: 1
                                        border.color: row.isFocused ? kaiki.accent1 : kaiki.borderIn
                                        Behavior on border.color { enabled: !row.isFocused; ColorAnimation { duration: kaiki.hoverMs } }

                                        Text {
                                            id: capTxt
                                            anchors.centerIn: parent
                                            textFormat: Text.PlainText
                                            text: modelData
                                            color: row.isFocused ? kaiki.accent1 : kaiki.fg0
                                            Behavior on color { enabled: !row.isFocused; ColorAnimation { duration: kaiki.hoverMs } }
                                            font.family: kaiki.fontMono
                                            font.pixelSize: 11
                                            font.bold: true
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                Text {
                    id: actionText
                    textFormat: Text.PlainText
                    text: row.action
                    color: kaiki.fg0
                    font.family: kaiki.fontUI
                    font.pixelSize: 12
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                Text {
                    textFormat: Text.PlainText
                    text: row.note
                    color: kaiki.fg1
                    font.family: kaiki.fontUI
                    font.pixelSize: 10
                }
            }
        }
    }
}
