import QtQuick
import QtQuick.Layouts

// Settings hub tab: notifications.json (the hub's look, the popups, the
// history) through v1/notify.settings, and Do Not Disturb. The per-app rules
// stay in the notification hub; this tab links to them.
SettingsSection {
    id: tab

    sectionId: "notifications"
    title: "Notifications"
    hint: "←↑↓→/hjkl · Enter · R defaults"
    entryItem: layoutChoice

    // The settings in force with their defaults and ranges, as kaikid sent them.
    readonly property var st: kaiki.notifySettings
    readonly property bool dnd: !!(kaiki.notifyState && kaiki.notifyState.dnd)

    // The last read of the settings failed: the tab shows older values.
    property bool stale: false

    signal rulesRequested()

    // Sends only the changed field; kaikid merges it into the file. On an
    // error the settings are read again, so the tab shows what is in force.
    function send(patch, what) {
        tab.statusMessage("Saving " + what + "...", false);
        kaiki.call("v1/notify.settings", patch, function(res, err) {
            if (err) {
                tab.statusMessage("Notifications: " + err.message, true);
                reload(true);
                return;
            }
            kaiki.notifySettings = res;
            tab.statusMessage("Saved " + what, false);
        });
    }

    // A notifications.json kaikid cannot follow is said here, not hidden
    // behind the last values; after a failed write its error stays instead.
    function reload(quiet) {
        kaiki.call("v1/notify.settings", null, function(res, err) {
            if (!res) {
                if (!quiet) tab.statusMessage("Notifications: " + err.message, true);
                stale = true;
                return;
            }
            kaiki.notifySettings = res;
            // The error of the last read is no longer true.
            if (stale && !quiet) tab.statusMessage("Notification settings read again", false);
            stale = false;
        });
    }

    function setDnd(on) {
        kaiki.call("v1/notify.dnd", { mode: on ? "on" : "off" }, function(res, err) {
            if (err) tab.statusMessage("Do Not Disturb: " + err.message, true);
            else tab.statusMessage("Do Not Disturb " + (on ? "on" : "off"), false);
        });
    }

    function seconds(ms) {
        return (Math.round(ms / 100) / 10) + " s";
    }

    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        send({ reset: true }, "the defaults");
        return true;
    }

    onVisibleChanged: if (visible) reload(false)
    Component.onCompleted: if (visible) reload(false)

    // A number changed in steps: − and + are two focus stops, and the one at
    // the end of the range is dimmed.
    component Stepper: Row {
        id: stepper

        // An inline component does not see the tab's ids.
        required property var kaiki
        property string caption: ""
        property int value: 0
        property int step: 1
        property var range: ({ min: 0, max: 0 })
        property string shown: String(value)

        signal picked(int value)

        function move(by) {
            var next = Math.max(range.min, Math.min(range.max, value + by));
            if (next !== value) stepper.picked(next);
        }

        spacing: 8

        Text {
            width: 150
            height: 30
            verticalAlignment: Text.AlignVCenter
            text: stepper.caption
            color: stepper.kaiki.fg1
            font.family: stepper.kaiki.fontUI
            font.pixelSize: 12
        }
        SettingButton {
            kaiki: stepper.kaiki
            label: "−"
            width: 34
            textSize: 13
            dim: stepper.value <= stepper.range.min
            onClicked: stepper.move(-stepper.step)
        }
        Text {
            width: 64
            height: 30
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
            text: stepper.shown
            color: stepper.kaiki.fg0
            font.family: stepper.kaiki.fontUI
            font.pixelSize: 12
            font.bold: true
        }
        SettingButton {
            kaiki: stepper.kaiki
            label: "+"
            width: 34
            textSize: 13
            dim: stepper.value >= stepper.range.max
            onClicked: stepper.move(stepper.step)
        }
    }

    Flickable {
        anchors.fill: parent
        contentHeight: col.implicitHeight
        clip: true

        ColumnLayout {
            id: col
            width: parent.width
            spacing: 8

            Text {
                visible: !tab.kaiki.connected
                text: "kaikid is not running: the settings cannot be read or changed."
                color: tab.kaiki.warn
                font.family: tab.kaiki.fontUI
                font.pixelSize: 11
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Layout"
                note: "(the hub and the popups; the apps hub follows it)"
            }
            SettingChoice {
                id: layoutChoice
                kaiki: tab.kaiki
                options: tab.st.layouts
                value: tab.st.layout
                onPicked: function(id) { tab.send({ layout: id }, "layout " + id); }
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Popups"
                note: "(critical ones stay; a sender's own time wins)"
            }
            Stepper {
                kaiki: tab.kaiki
                caption: "Low urgency stays"
                value: tab.st.popup.low_ms
                step: 1000
                range: tab.st.ranges.popup_ms
                shown: tab.seconds(value)
                onPicked: function(v) { tab.send({ popup: { low_ms: v } }, "low popups: " + tab.seconds(v)); }
            }
            Stepper {
                kaiki: tab.kaiki
                caption: "Normal urgency stays"
                value: tab.st.popup.normal_ms
                step: 1000
                range: tab.st.ranges.popup_ms
                shown: tab.seconds(value)
                onPicked: function(v) { tab.send({ popup: { normal_ms: v } }, "normal popups: " + tab.seconds(v)); }
            }
            Stepper {
                kaiki: tab.kaiki
                caption: "On screen at once"
                value: tab.st.popup.max
                range: tab.st.ranges.popup_max
                onPicked: function(v) { tab.send({ popup: { max: v } }, "popups at once: " + v); }
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "History"
                note: "(off: in memory only, the file is deleted)"
            }
            SettingToggle {
                kaiki: tab.kaiki
                title: "Keep history on disk"
                checked: tab.st.history
                onToggled: function(checked) { tab.send({ history: checked }, "history on disk " + (checked ? "on" : "off")); }
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Quiet"
                note: "(critical notifications still pop up)"
            }
            Row {
                spacing: 10

                SettingToggle {
                    kaiki: tab.kaiki
                    title: "Do Not Disturb"
                    checked: tab.dnd
                    onToggled: function(checked) { tab.setDnd(checked); }
                }
                SettingButton {
                    kaiki: tab.kaiki
                    label: "Per-app rules →"
                    implicitHeight: 32
                    padding: 12
                    onClicked: tab.rulesRequested()
                }
                SettingButton {
                    kaiki: tab.kaiki
                    label: "Defaults"
                    implicitHeight: 32
                    padding: 12
                    textColor: kaiki.accent1
                    onClicked: tab.send({ reset: true }, "the defaults")
                }
            }
        }
    }
}
