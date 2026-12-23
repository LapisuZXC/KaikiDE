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
    // Wide enough for "SUPER + SHIFT + Wheel ↓" so action labels line up in one column.
    readonly property int keysColumnWidth: 220

    spacing: 10

    function loadKeybinds() {
        var query = searchInput.text;
        kaiki.call("v1/keybinds.list", { category: "", query: query }, function(res, err) {
            // What is on screen stays until kaikid is back.
            if (err && !kaiki.connected) return;
            var list = res || [];
            // Pills reflect the whole config, not the current search.
            if (query === "") groups = [allGroup].concat(distinctGroups(list));
            rows.clear();
            for (var i = 0; i < list.length; i++) {
                var e = list[i];
                if (group !== allGroup && e.group !== group) continue;
                rows.append({
                    keys: e.keys || "",
                    action: e.action || e.command || "",
                    group: e.group || "",
                    subgroup: e.subgroup || ""
                });
            }
            selectedIdx = 0;
        });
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

    // Splits "SUPER+SHIFT+MOUSE_DOWN" into keycap labels; the combo stays raw in the
    // protocol so search keeps matching what Hyprland reports.
    function keyCaps(combo) {
        var names = {
            "RETURN": "Enter", "SLASH": "/", "SPACE": "Space",
            "LEFT": "←", "RIGHT": "→", "UP": "↑", "DOWN": "↓",
            "MOUSE:272": "LMB", "MOUSE:273": "RMB",
            "MOUSE_DOWN": "Wheel ↓", "MOUSE_UP": "Wheel ↑", "1-0": "1–0"
        };
        return (combo || "").split("+").filter(function(k) { return k !== ""; })
            .map(function(k) { return names[k] || k; });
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
                width: catTxt.implicitWidth + 20; height: 28; radius: 7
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

    ListView {
        id: kbList
        Layout.fillWidth: true
        Layout.fillHeight: true
        clip: true
        spacing: 4
        model: rows

        section.property: panel.group === panel.allGroup ? "group" : ""
        section.criteria: ViewSection.FullString
        section.delegate: Item {
            required property string section
            width: kbList.width
            height: 30

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 4
                anchors.topMargin: 8
                spacing: 8

                Text {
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
            required property string keys
            required property string action
            required property string subgroup
            required property int index
            property bool isFocused: panel.selectedIdx === index
            width: kbList.width
            height: 38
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
                    clip: true

                    Row {
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 4

                        Repeater {
                            model: panel.keyCaps(row.keys)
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
                                    width: Math.max(24, capTxt.implicitWidth + 14)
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
                    text: row.subgroup
                    color: kaiki.muted
                    font.family: kaiki.fontUI
                    font.pixelSize: 10
                }
            }
        }
    }
}
