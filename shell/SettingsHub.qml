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
    property string statusMsg: ""
    property bool statusIsError: false

    function setStatus(msg, isError) {
        panel.statusMsg = msg;
        panel.statusIsError = !!isError;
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
        var digit = event.key - Qt.Key_1;
        if (digit >= 0 && digit < sections.length) {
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
                spacing: 6

                Repeater {
                    model: panel.sections
                    delegate: SettingButton {
                        required property var modelData
                        required property int index
                        Layout.fillWidth: true
                        kaiki: panel.kaiki
                        label: (index + 1) + "  " + modelData.title
                        on: panel.current === modelData
                        alignLeft: true
                        implicitHeight: 32
                        padding: 12
                        textSize: 12
                        radius: Math.max(4, Math.min(kaiki.uiRadius, 10))
                        onClicked: panel.show(modelData)
                    }
                }

                Item { Layout.fillHeight: true }
            }

            Item {
                id: sectionHost
                Layout.fillWidth: true
                Layout.fillHeight: true

                WallpapersTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                }
                AnimationsTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                }
                ClockTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                }
                FontsTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                }
                DesktopTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                }
                NotificationsTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                    onRulesRequested: panel.shellRoot.openNotificationRules()
                }
                SoundsTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                }
                CalendarTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                }
                FilesTab {
                    anchors.fill: parent
                    visible: panel.currentSection === sectionId
                    kaiki: panel.kaiki
                    onStatusMessage: function(msg, isError) { panel.setStatus(msg, isError); }
                    onSectionRequested: function(id) { panel.shellRoot.settingsSection = id; }
                }
            }
        }

        // The last action's result, and the keys of the section that is showing.
        Rectangle {
            Layout.fillWidth: true
            height: 28
            radius: Math.max(4, Math.min(kaiki.uiRadius, 8))
            color: kaiki.bg0
            border.width: 1
            border.color: panel.statusIsError ? kaiki.err : kaiki.borderIn

            RowLayout {
                anchors.fill: parent
                anchors.leftMargin: 10
                anchors.rightMargin: 10
                spacing: 12

                // A long message, an error above all, is read whole: the key
                // hint gets what is left of the line.
                Text {
                    Layout.maximumWidth: parent.width
                    textFormat: Text.PlainText
                    text: panel.statusMsg !== "" ? panel.statusMsg : "Ready"
                    color: panel.statusIsError ? kaiki.err : (panel.statusMsg !== "" ? kaiki.ok : kaiki.muted)
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    elide: Text.ElideRight
                }

                Text {
                    Layout.fillWidth: true
                    horizontalAlignment: Text.AlignRight
                    text: "1-" + panel.sections.length + "/Tab · " + (panel.current ? panel.current.hint : "") + " · Esc"
                    color: kaiki.muted
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    elide: Text.ElideRight
                }
            }
        }
    }
}
