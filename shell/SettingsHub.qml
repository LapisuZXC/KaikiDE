import QtQuick
import QtQuick.Layouts

// The settings hub (SUPER + SHIFT + W): a column of sections on the left, the
// SettingsSection that is showing on the right, and a status line. The hub
// knows its sections only as the children of `sectionHost`: it switches
// between them and closes; every other key belongs to the section showing.
FocusScope {
    id: panel

    required property var kaiki
    // The shell holds the section to show, so `kaiki ui settings <section>`
    // can name it and a reopened hub returns to it.
    required property var shellRoot
    readonly property var sections: sectionHost.children
    // A name no section carries shows the first one, not an empty pane.
    readonly property Item current: {
        for (var i = 0; i < sections.length; i++) {
            if (sections[i].sectionId === shellRoot.settingsSection) return sections[i];
        }
        return sections.length > 0 ? sections[0] : null;
    }
    readonly property string currentSection: current ? current.sectionId : ""
    // What each section last said, by section id: { text, error, until }. The
    // line shows the current section's own, so a reply that arrives after the
    // user moved on waits in its section.
    property var statuses: ({})
    readonly property var status: statuses[currentSection] || ({ text: "", error: false, until: 0 })

    function setStatus(section, text, isError) {
        // The banner already says that nothing can be read or changed.
        if (!kaiki.connected) return;
        var working = !isError && text.slice(-3) === "...";
        var next = Object.assign({}, statuses);
        next[section] = {
            text: text,
            error: !!isError,
            working: working,
            // Long enough to read it.
            until: isError || working ? 0 : Date.now() + 4000 + 40 * text.length
        };
        statuses = next;
    }

    function dropOldStatuses() {
        var next = {}, now = Date.now();
        for (var id in statuses) {
            if (statuses[id].until === 0 || statuses[id].until > now) next[id] = statuses[id];
        }
        statuses = next;
    }

    onStatusesChanged: {
        var soonest = 0;
        for (var id in statuses) {
            if (statuses[id].until > 0 && (soonest === 0 || statuses[id].until < soonest)) soonest = statuses[id].until;
        }
        if (soonest === 0) { expiry.stop(); return; }
        expiry.interval = Math.max(1, soonest - Date.now() + 1);
        expiry.restart();
    }

    Timer {
        id: expiry
        onTriggered: panel.dropOldStatuses()
    }

    Connections {
        target: panel.kaiki
        // An error about a kaikid that is gone, or was, says nothing now.
        function onConnectedChanged() { panel.statuses = ({}); }
    }

    // The keys that work where the keyboard is now.
    readonly property string keyHint: {
        if (!current) return "";
        var own = current.capturesKeys || current.listOpen;
        var switching = own ? "" : (current.onNumber ? "Tab next section" : (sections.length < 10 ? "1-" + sections.length : "1-9, 0") + "/Tab switch section");
        return [switching, current.hint, own ? "Esc back" : "Esc close"].filter(function(s) { return s !== ""; }).join(" · ");
    }

    function show(section) {
        shellRoot.settingsSection = section.sectionId;
    }

    function stepSection(delta) {
        var n = sections.length;
        for (var i = 0; i < n; i++) {
            if (sections[i] !== current) continue;
            show(sections[(i + delta + n) % n]);
            return;
        }
    }

    // A hidden item keeps the keyboard focus it has, so the focus is handed
    // to the section that is showing.
    onCurrentChanged: if (current) current.focus = true
    Component.onCompleted: if (current) current.focus = true

    Keys.onPressed: function(event) {
        if (current && current.capturesKeys) return;
        // 0 follows 9 on the keyboard: it is the tenth section.
        var digit = event.key === Qt.Key_0 ? 9 : event.key - Qt.Key_1;
        if (event.key >= Qt.Key_0 && event.key <= Qt.Key_9 && current && current.onNumber) {
            // Someone types a value: the row steps, and takes no digits.
        } else if (digit >= 0 && digit < Math.min(10, sections.length)) {
            show(sections[digit]);
        } else if (event.key === Qt.Key_Tab) {
            stepSection(1);
        } else if (event.key === Qt.Key_Backtab) {
            stepSection(-1);
        } else if (event.key === Qt.Key_Escape) {
            shellRoot.activePanel = "";
        } else {
            return;
        }
        event.accepted = true;
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 10

        RowLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 12

            // The sections; the digit is the key that jumps to one. The
            // column is as wide as its longest name needs in the UI font.
            ColumnLayout {
                Layout.minimumWidth: 150
                Layout.fillWidth: false
                Layout.fillHeight: true
                spacing: 4

                Repeater {
                    model: panel.sections
                    // The section on screen is a quiet slip with an edge: the
                    // accent fill means "this value is chosen", nothing else.
                    delegate: Rectangle {
                        id: place
                        required property var modelData
                        required property int index
                        readonly property bool here: panel.current === modelData

                        Layout.fillWidth: true
                        // On a low screen the places draw closer, so the
                        // column never pushes the status line out.
                        Layout.fillHeight: true
                        Layout.minimumHeight: placeRow.implicitHeight + 2
                        Layout.maximumHeight: implicitHeight
                        implicitWidth: placeRow.implicitWidth + 24
                        implicitHeight: Math.max(32, placeRow.implicitHeight + 12)
                        radius: panel.kaiki.corner(8)
                        color: here ? panel.kaiki.bg2 : (placeMouse.containsMouse ? panel.kaiki.bg0 : "transparent")
                        Behavior on color { ColorAnimation { duration: panel.kaiki.hoverMs } }

                        Rectangle {
                            visible: place.here
                            anchors.verticalCenter: parent.verticalCenter
                            width: 3
                            height: parent.height - 2 * Math.max(6, parent.radius)
                            color: panel.kaiki.accent2
                        }
                        Row {
                            id: placeRow
                            x: 12
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 12
                            Text {
                                text: (place.index + 1) % 10
                                color: panel.kaiki.noteColor
                                font.family: panel.kaiki.fontUI
                                font.pixelSize: 12
                            }
                            Text {
                                textFormat: Text.PlainText
                                text: place.modelData.title
                                color: place.here || placeMouse.containsMouse ? panel.kaiki.fg0 : panel.kaiki.fg1
                                font.family: panel.kaiki.fontUI
                                font.pixelSize: 12
                                font.bold: place.here
                            }
                        }
                        MouseArea {
                            id: placeMouse
                            anchors.fill: parent
                            hoverEnabled: true
                            cursorShape: Qt.PointingHandCursor
                            onClicked: panel.show(place.modelData)
                        }
                    }
                }

                Item { Layout.fillHeight: true; Layout.preferredHeight: 0 }
            }

            ColumnLayout {
                Layout.fillWidth: true
                Layout.fillHeight: true
                spacing: 10

                // Said once here, for every section.
                Rectangle {
                    visible: !panel.kaiki.connected
                    Layout.fillWidth: true
                    implicitHeight: offlineText.implicitHeight + 14
                    radius: panel.kaiki.corner(8)
                    color: panel.kaiki.bg0
                    border.width: 1
                    border.color: panel.kaiki.err

                    Text {
                        id: offlineText
                        anchors.verticalCenter: parent.verticalCenter
                        x: 10
                        width: parent.width - 20
                        wrapMode: Text.Wrap
                        text: "kaikid is not running: nothing can be read or changed. Start it with systemctl --user start kaikid."
                        color: panel.kaiki.err
                        font.family: panel.kaiki.fontUI
                        font.pixelSize: 11
                    }
                }

                Item {
                    id: sectionHost
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    // The values may be old or made up: they are not the state.
                    opacity: panel.kaiki.connected ? 1 : 0.45

                    WallpapersTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                    AnimationsTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                    ClockTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                    FontsTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                    DesktopTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                    NotificationsTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                        onRulesRequested: panel.shellRoot.openNotificationRules()
                    }
                    SoundsTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                    CalendarTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                    FilesTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                        onSectionRequested: function(id) { panel.shellRoot.settingsSection = id; }
                    }
                    PacksTab {
                        anchors.fill: parent
                        visible: panel.currentSection === sectionId
                        kaiki: panel.kaiki
                        onStatusMessage: function(msg, isError) { panel.setStatus(sectionId, msg, isError); }
                    }
                }
            }
        }

        // The last action's result, or where the focused control's value comes
        // from, and the keys that work now. Two texts that do not fit side by
        // side take a line each. An error is read whole and has the bar alone.
        Rectangle {
            Layout.fillWidth: true
            implicitHeight: statusGrid.implicitHeight + 14
            radius: kaiki.corner(8)
            color: panel.status.error ? kaiki.bg0 : "transparent"
            border.width: panel.status.error ? 1 : 0
            border.color: kaiki.err

            Rectangle {
                visible: !panel.status.error
                width: parent.width
                height: 1
                color: kaiki.borderIn
            }

            GridLayout {
                id: statusGrid
                readonly property bool sideBySide: statusText.text === "" || statusText.implicitWidth + hintText.implicitWidth + 24 <= width
                anchors.verticalCenter: parent.verticalCenter
                x: 10
                width: parent.width - 20
                columns: sideBySide ? 2 : 1
                columnSpacing: 12
                rowSpacing: 3

                Text {
                    id: statusText
                    // The source, unless the section's hint is the source.
                    readonly property string source: panel.current && panel.current.sourceHint !== panel.current.hint ? panel.current.sourceHint : ""
                    visible: text !== ""
                    Layout.fillWidth: !statusGrid.sideBySide || panel.status.error
                    textFormat: Text.PlainText
                    text: panel.status.text !== "" ? panel.status.text : source
                    color: panel.status.error ? kaiki.err : (panel.status.text !== "" && !panel.status.working ? kaiki.ok : kaiki.noteColor)
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    wrapMode: Text.Wrap
                    maximumLineCount: 6
                    elide: Text.ElideRight
                }

                Text {
                    id: hintText
                    visible: !panel.status.error
                    Layout.fillWidth: true
                    horizontalAlignment: statusGrid.sideBySide ? Text.AlignRight : Text.AlignLeft
                    textFormat: Text.PlainText
                    text: panel.keyHint
                    color: kaiki.noteColor
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                }
            }
        }
    }
}
