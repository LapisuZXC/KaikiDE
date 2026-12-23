import QtQuick
import QtQuick.Layouts

// The configuration hub (SUPER + SHIFT + W): a tab bar over one
// SettingsSection per tab, and a status line. The hub knows its tabs only as
// the children of `sectionHost`: it switches between them and closes; every
// other key belongs to the tab that is showing.
FocusScope {
    id: panel

    required property var kaiki
    property var shellRoot: null
    // A section's `sectionId`.
    property string currentSection: "wallpapers"
    readonly property var sections: sectionHost.children
    readonly property Item current: {
        for (var i = 0; i < sections.length; i++) {
            if (sections[i].sectionId === currentSection) return sections[i];
        }
        return null;
    }
    property string statusMsg: ""
    property bool statusIsError: false

    function setStatus(msg, isError) {
        panel.statusMsg = msg;
        panel.statusIsError = !!isError;
    }

    function stepSection(delta) {
        var n = sections.length;
        for (var i = 0; i < n; i++) {
            if (sections[i] !== current) continue;
            currentSection = sections[(i + delta + n) % n].sectionId;
            return;
        }
    }

    // A hidden item keeps the keyboard focus it has, so the focus is handed
    // to the tab that is showing.
    onCurrentChanged: if (current) current.focus = true
    Component.onCompleted: if (current) current.focus = true

    Keys.onPressed: function(event) {
        if (current && current.capturesKeys) return;
        var digit = event.key - Qt.Key_1;
        if (digit >= 0 && digit < sections.length) {
            currentSection = sections[digit].sectionId;
        } else if (event.key === Qt.Key_Tab) {
            stepSection(1);
        } else if (event.key === Qt.Key_Backtab) {
            stepSection(-1);
        } else if (event.key === Qt.Key_Escape) {
            if (shellRoot) shellRoot.activePanel = "";
        } else {
            return;
        }
        event.accepted = true;
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 10

        // Tab bar
        RowLayout {
            Layout.fillWidth: true
            spacing: 8

            Repeater {
                model: panel.sections
                delegate: SettingButton {
                    required property var modelData
                    required property int index
                    kaiki: panel.kaiki
                    label: (index + 1) + ". " + modelData.title
                    on: panel.currentSection === modelData.sectionId
                    implicitHeight: 32
                    padding: 12
                    textSize: 12
                    radius: Math.max(4, Math.min(kaiki.uiRadius, 10))
                    onClicked: panel.currentSection = modelData.sectionId
                }
            }

            Item { Layout.fillWidth: true }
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
        }

        // The last action's result, and the keys of the tab that is showing.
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
