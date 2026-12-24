import QtQuick
import QtQuick.Layouts

// Settings hub tab: the sounds of desktop events (sounds.json). The files
// that replace an event's sound are shown and not changed here; local.json,
// which holds the ones that never leave this machine, is never written.
SettingsSection {
    id: tab

    sectionId: "sounds"
    title: "Sounds"
    hint: onNumber ? "↑↓/jk move · ←→/hl change · Shift step faster · R reset this setting"
        : "↑↓←→/hjkl move · Enter pick or switch · P play · R reset this setting"

    // v1/sound.status; null until kaikid answered.
    property var status: null
    readonly property var events: status ? status.events : []
    readonly property var defaults: (status && status.defaults) || ({ enabled: true, theme: "", volume: 0 })

    function load() {
        kaiki.call("v1/sound.status", null, function(res, err) {
            if (err) {
                tab.status = null;
                tab.statusMessage("Sounds: " + err.message, true);
                return;
            }
            tab.status = res;
        });
    }

    // One field per call; on an error the section shows what kaikid has.
    function send(change, saved) {
        tab.statusMessage("Saving...", false);
        kaiki.call("v1/sound.set", change, function(res, err) {
            // The hub closed while a number's last step was on its way.
            if (!tab) return;
            if (err) {
                tab.statusMessage("Sounds: " + err.message, true);
                tab.load();
                return;
            }
            tab.status = res;
            tab.statusMessage(saved, false);
        });
    }

    function toggleEvent(e) {
        tab.send({ event: e.id, event_enabled: !e.enabled }, e.label + ": " + (e.enabled ? "off" : "on"));
    }

    // Back to the event's default switch. Its sound file, if a settings file
    // names one, is not a thing this section sets, so it stays.
    function resetEvent(e) {
        tab.send({ event: e.id, event_enabled: e.default }, e.label + ": default, " + (e.default ? "on" : "off"));
    }

    // Plays the sound whatever the switches say: hearing it comes before
    // switching it on. kaikid still limits how often.
    function preview(e) {
        kaiki.call("v1/sound.play", { event: e.id, preview: true }, function(res, err) {
            if (err) {
                tab.statusMessage("Preview: " + err.message, true);
                return;
            }
            var why = ({
                "played": "Playing " + e.label,
                "no-file": e.label + ": the theme has no sound for it",
                "disabled": e.label + ": the theme disables this sound",
                "busy": "Preview: too many sounds are playing",
                "rate-limited": ""
            })[res.outcome];
            if (why !== "") tab.statusMessage(why !== undefined ? why : "Preview: " + res.outcome, res.outcome !== "played" && res.outcome !== "busy");
        });
    }

    // The first group back to its defaults, in one write.
    function resetSounds() {
        tab.send({ enabled: tab.defaults.enabled, volume: tab.defaults.volume, theme: tab.defaults.theme }, "Restored the default sound settings");
    }

    // Every event's switch back to its default. kaikid takes one event a call.
    function resetEvents() {
        tab.events.filter(function(e) { return e.enabled !== e.default; }).forEach(function(e) {
            tab.send({ event: e.id, event_enabled: e.default }, "Restored the default events");
        });
    }

    function handleKey(event) {
        var e = list.activeFocus && list.currentRow ? list.currentRow : null;
        if (event.key === Qt.Key_P && e) {
            // A held key repeats faster than a sound can be told apart.
            if (!event.isAutoRepeat) tab.preview(e);
        } else if (event.key === Qt.Key_R && e) {
            tab.resetEvent(e);
        } else if (event.key === Qt.Key_R && masterToggle.activeFocus) {
            tab.send({ enabled: tab.defaults.enabled }, "Sounds: default, " + (tab.defaults.enabled ? "on" : "off"));
        } else if (event.key === Qt.Key_R && themeFlow.focusedTheme !== "") {
            tab.send({ theme: tab.defaults.theme }, "Sound theme: default, " + tab.defaults.theme);
        } else {
            return false;
        }
        return true;
    }

    onVisibleChanged: if (visible) load()
    Component.onCompleted: if (visible) load()

    Connections {
        target: tab.kaiki
        function onConnectedChanged() {
            if (tab.visible && tab.kaiki.connected) tab.load();
        }
        // A change from the command line or an editor, while the hub is open.
        function onEventReceived(topic, eventType, data) {
            if (topic === "sound" && eventType === "updated" && data) tab.status = data;
            else if (topic === "sound" && eventType === "resync" && tab.visible) tab.load();
        }
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 6

        Text {
            Layout.fillWidth: true
            visible: !!tab.status && !!tab.status.problem
            wrapMode: Text.Wrap
            maximumLineCount: 3
            elide: Text.ElideRight
            textFormat: Text.PlainText
            text: ((tab.status && tab.status.problem) || "") + ". A file that does not parse is not written until it is repaired."
            color: tab.kaiki.err
            font.family: tab.kaiki.fontUI
            font.pixelSize: 11
        }

        SettingHeading {
            kaiki: tab.kaiki
            title: "Sounds"
            note: "For every theme"
            resetLabel: "Defaults"
            resettable: !!tab.status && (tab.status.enabled !== tab.defaults.enabled || tab.status.volume !== tab.defaults.volume || tab.status.theme !== tab.defaults.theme)
            onResetRequested: tab.resetSounds()
        }
        // The switch and the volume each have a line: a number takes Left
        // and Right for itself, so nothing beside it could be reached.
        SettingToggle {
            id: masterToggle
            kaiki: tab.kaiki
            enabled: !!tab.status
            dim: !enabled
            title: "Play sounds"
            checked: !!tab.status && tab.status.enabled
            onToggled: function(checked) { tab.send({ enabled: checked }, "Sounds: " + (checked ? "on" : "off")); }
        }
        SettingStepper {
            kaiki: tab.kaiki
            enabled: !!tab.status
            opacity: enabled ? 1 : 0.55
            title: "Volume"
            value: tab.status ? tab.status.volume : 0
            from: 0
            to: 100
            step: 5
            bigStep: 20
            suffix: " %"
            defaultValue: tab.status ? tab.defaults.volume : -1
            onMoved: function(value) { tab.send({ volume: value }, "Volume: " + value + " %"); }
            onResetRequested: tab.send({ volume: tab.defaults.volume }, "Volume: default, " + tab.defaults.volume + " %")
        }

        SettingHeading {
            sub: true
            kaiki: tab.kaiki
            title: "Sound theme"
        }
        Flow {
            id: themeFlow
            Layout.fillWidth: true
            spacing: 8
            enabled: !!tab.status
            // The theme whose button has the keyboard, for R.
            readonly property string focusedTheme: {
                for (var i = 0; i < children.length; i++) {
                    if (children[i].activeFocus && children[i].themeName) return children[i].themeName;
                }
                return "";
            }

            Repeater {
                model: tab.status ? tab.status.themes : []
                delegate: SettingButton {
                    required property string modelData
                    readonly property string themeName: modelData
                    kaiki: tab.kaiki
                    label: modelData + (modelData === tab.defaults.theme ? " · default" : "")
                    on: !!tab.status && tab.status.theme === modelData
                    bold: on
                    onClicked: if (!on) tab.send({ theme: modelData }, "Sound theme: " + modelData)
                }
            }
        }
        Text {
            visible: !!tab.status && tab.status.themes.indexOf(tab.status.theme) < 0
            textFormat: Text.PlainText
            text: "The theme in sounds.json, " + (tab.status ? tab.status.theme : "") + ", is not installed: events have no sound."
            color: tab.kaiki.warn
            font.family: tab.kaiki.fontUI
            font.pixelSize: 11
        }

        SettingHeading {
            kaiki: tab.kaiki
            wide: true
            title: "Events"
            note: "Your own sound: kaiki sound event <id> file <path>"
            resetLabel: "Defaults"
            resettable: tab.events.some(function(e) { return e.enabled !== e.default; })
            onResetRequested: tab.resetEvents()
        }
        SettingList {
            id: list
            Layout.fillWidth: true
            Layout.fillHeight: true
            kaiki: tab.kaiki
            // A count, not the events: a new status then changes the rows
            // in place, and the list keeps its row and scroll position.
            model: tab.events.length
            spacing: 1
            emptyText: tab.kaiki.connected ? "Loading..." : ""
            readonly property var currentRow: currentIndex >= 0 && currentIndex < tab.events.length ? tab.events[currentIndex] : null
            onActivated: function(index) { tab.toggleEvent(tab.events[index]); }
            delegate: SoundEventRow {
                kaiki: tab.kaiki
                event: tab.events[index] || ({})
                muted: !!tab.status && !tab.status.enabled
                onToggled: tab.toggleEvent(event)
                onPreviewed: tab.preview(event)
            }
        }
    }
}
