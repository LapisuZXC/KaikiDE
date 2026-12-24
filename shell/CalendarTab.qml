import QtQuick
import QtQuick.Layouts

// Settings hub tab: where the calendar keeps its notes, when it reminds, and
// the pomodoro lengths (calendar.json, and the pomodoro state).
SettingsSection {
    id: tab

    sectionId: "calendar"
    title: "Calendar"
    hint: onNumber ? "↑↓/jk move · ←→/hl change · Shift step faster · R reset this setting" : "↑↓←→/hjkl move · Enter pick"

    // v1/calendar.settings; null until kaikid answered, and again after a
    // failed read: the rows then say why instead of showing made-up values.
    property var settings: null
    property string loadError: ""
    // A reminder lead in the file that kaikid cannot follow: the default is
    // in effect and the row is off until the file is repaired.
    readonly property string leadProblem: (settings && settings.problem) || ""
    readonly property var ranges: (settings && settings.ranges) || ({})
    readonly property var pomodoro: kaiki.pomodoro || ({})
    // The source says Obsidian but the notes are in Local: the vault that
    // was picked is gone.
    readonly property bool vaultMissing: !!settings && settings.source === "obsidian" && kaiki.activeVault.source === "local"

    function range(key) {
        return ranges[key] || { min: 0, max: 0, default: 0 };
    }

    function load() {
        kaiki.call("v1/calendar.settings", null, function(res, err) {
            tab.settings = err ? null : res;
            tab.loadError = err ? err.message : "";
            if (err) tab.statusMessage("Calendar settings: " + err.message, true);
        });
        kaiki.refreshVaults();
        kaiki.refreshPomodoro();
    }

    // One field per call; on an error the section shows what kaikid has.
    function patch(params, what) {
        tab.statusMessage("Saving " + what + "...", false);
        kaiki.call("v1/calendar.settings", params, function(res, err) {
            // The hub closed while a number's last step was on its way.
            if (!tab) return;
            if (err) {
                tab.statusMessage("Calendar settings: " + err.message, true);
                tab.load();
                return;
            }
            tab.settings = res;
            tab.statusMessage("Saved " + what, false);
        });
    }

    function setPreset(params, what) {
        params.keep_timer = true;
        tab.statusMessage("Saving " + what + "...", false);
        kaiki.call("v1/pomodoro.preset", params, function(res, err) {
            // The hub closed while a number's last step was on its way.
            if (!tab) return;
            if (err) {
                tab.statusMessage("Pomodoro: " + err.message, true);
                kaiki.refreshPomodoro();
                return;
            }
            kaiki.pomodoro = res;
            tab.statusMessage("Saved " + what + (res.status === "idle" ? "" : " · applies from the next interval"), false);
        });
    }

    function pickVault(vault) {
        var label = tab.vaultLabel(vault);
        tab.statusMessage("Switching notes to " + label + "...", false);
        kaiki.call("v1/calendar.set_vault", { name: vault.name }, function(res, err) {
            if (err) tab.statusMessage("Vault: " + err.message, true);
            else tab.statusMessage("Notes are kept in " + label, false);
            tab.load();
        });
    }

    function vaultLabel(vault) {
        return vault.source === "obsidian" ? "Obsidian: " + vault.name : vault.name;
    }

    onVisibleChanged: if (visible) load()
    Component.onCompleted: if (visible) load()

    Connections {
        target: tab.kaiki
        function onConnectedChanged() {
            if (tab.visible && tab.kaiki.connected) tab.load();
        }
        function onEventReceived(topic, eventType, data) {
            if (topic === "calendar" && eventType === "settings_changed" && data) tab.settings = data;
            else if (topic === "calendar" && (eventType === "vault_changed" || eventType === "resync") && tab.visible) tab.load();
        }
    }

    Flickable {
        anchors.fill: parent
        contentHeight: col.implicitHeight
        clip: true

        ColumnLayout {
            id: col
            width: parent.width
            spacing: 6

            Text {
                Layout.fillWidth: true
                visible: tab.kaiki.connected && (tab.loadError !== "" || tab.leadProblem !== "")
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: tab.loadError !== ""
                    ? tab.loadError + ". Nothing is written until calendar.json is repaired."
                    : tab.leadProblem + ". The reminder lead is not written until the file is repaired."
                color: tab.kaiki.err
                font.family: tab.kaiki.fontUI
                font.pixelSize: 11
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Notes"
                note: tab.vaultMissing ? "The Obsidian vault picked last is gone; notes are in Local" : "Where daily notes are read and written"
                warn: tab.vaultMissing
            }
            Flow {
                Layout.fillWidth: true
                spacing: 8

                Repeater {
                    model: tab.kaiki.vaults
                    delegate: SettingButton {
                        required property var modelData
                        kaiki: tab.kaiki
                        label: tab.vaultLabel(modelData)
                        // An Obsidian vault can share Local's name: the source decides too.
                        on: tab.kaiki.activeVault.name === modelData.name && tab.kaiki.activeVault.source === modelData.source
                        bold: on
                        onClicked: if (!on) tab.pickVault(modelData)
                    }
                }
            }
            Text {
                Layout.fillWidth: true
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: tab.kaiki.vaults.length > 1
                    ? "Picking an Obsidian vault is the permission to read and write its Daily Notes folder. Only checkbox lines are changed. Until then no vault is touched."
                    : "Notes are plain Markdown files in KaikiDE's own Local vault. Obsidian vaults are offered here once Obsidian has some."
                color: tab.kaiki.noteColor
                font.family: tab.kaiki.fontUI
                font.pixelSize: 11
            }

            SettingHeading {
                Layout.topMargin: 6
                kaiki: tab.kaiki
                title: "Reminders"
                note: "Every event also reminds when it starts"
                resetLabel: "Defaults"
                resettable: !!tab.settings && tab.leadProblem === "" && tab.settings.reminder_lead_min !== tab.range("reminder_lead_min").default
                onResetRequested: tab.patch({ reset: ["reminder_lead_min"] }, "reminder lead")
            }
            SettingStepper {
                kaiki: tab.kaiki
                enabled: !!tab.settings && tab.leadProblem === ""
                opacity: enabled ? 1 : 0.55
                title: "Remind before an event"
                value: tab.settings ? tab.settings.reminder_lead_min : 0
                from: tab.range("reminder_lead_min").min
                to: tab.range("reminder_lead_min").max
                defaultValue: tab.settings ? tab.range("reminder_lead_min").default : from - 1
                suffix: " min"
                valueNames: ({ 0: "off" })
                onMoved: function(value) { tab.patch({ reminder_lead_min: value }, "reminder lead"); }
                onResetRequested: tab.patch({ reset: ["reminder_lead_min"] }, "reminder lead")
            }

            SettingHeading {
                Layout.topMargin: 6
                kaiki: tab.kaiki
                title: "Pomodoro"
                note: tab.pomodoro.status && tab.pomodoro.status !== "idle" ? "A timer is " + tab.pomodoro.status + ": this counts from the next interval" : ""
                resetLabel: "Defaults"
                resettable: !!tab.settings && (tab.pomodoro.focus_min !== tab.range("focus_min").default || tab.pomodoro.break_min !== tab.range("break_min").default)
                onResetRequested: tab.setPreset({ focus_min: tab.range("focus_min").default, break_min: tab.range("break_min").default }, "the default lengths")
            }
            SettingStepper {
                kaiki: tab.kaiki
                enabled: !!tab.settings
                opacity: enabled ? 1 : 0.55
                title: "Focus"
                value: tab.pomodoro.focus_min || 0
                from: tab.range("focus_min").min
                to: tab.range("focus_min").max
                defaultValue: tab.settings ? tab.range("focus_min").default : from - 1
                suffix: " min"
                onMoved: function(value) { tab.setPreset({ focus_min: value }, "focus length"); }
                onResetRequested: tab.setPreset({ focus_min: defaultValue }, "focus length")
            }
            SettingStepper {
                kaiki: tab.kaiki
                enabled: !!tab.settings
                opacity: enabled ? 1 : 0.55
                title: "Break"
                value: tab.pomodoro.break_min || 0
                from: tab.range("break_min").min
                to: tab.range("break_min").max
                defaultValue: tab.settings ? tab.range("break_min").default : from - 1
                suffix: " min"
                onMoved: function(value) { tab.setPreset({ break_min: value }, "break length"); }
                onResetRequested: tab.setPreset({ break_min: defaultValue }, "break length")
            }
        }
    }
}
