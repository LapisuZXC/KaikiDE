import QtQuick
import QtQuick.Layouts

// Settings hub tab: notifications.json (the hub's look, the popups, the
// history) through v1/notify.settings, and Do Not Disturb. The per-app rules
// stay in the notification hub; this tab links to them. The card shape is the
// one setting here that belongs to the theme (ui.json, v1/theme.ui_set): only
// the stacks cards are drawn by it, so it sits under the layout it shapes.
SettingsSection {
    id: tab

    sectionId: "notifications"
    title: "Notifications"
    hint: sourceHint !== "" ? sourceHint : "↑↓/jk · ←→/hl · Enter · R defaults (on a number or the card shape: its own)"
    entryItem: layoutChoice
    // Only the card shape names a source: the rest is notifications.json.
    sources: look ? { layout: look.sources.layout } : ({})

    // The settings in force with their defaults and ranges, as kaikid sent them.
    readonly property var st: kaiki.notifySettings
    readonly property bool dnd: !!(kaiki.notifyState && kaiki.notifyState.dnd)

    // The last read of the settings failed: the tab shows older values.
    property bool stale: false

    // v1/theme.ui_status of the active theme; null until the first reply.
    property var look: null
    // Talismans have one shape of their own; only the plain cards take the theme's.
    readonly property bool shaped: st.layout === "stacks" && look !== null

    signal rulesRequested()

    // Sends only the changed field; kaikid merges it into the file. On an
    // error the settings are read again, so the tab shows what is in force.
    function send(patch, what) {
        tab.statusMessage("Saving " + what + "...", false);
        kaiki.call("v1/notify.settings", patch, function(res, err) {
            // The hub closed while a number's last step was on its way.
            if (!tab) return;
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

    function reloadLook() {
        kaiki.call("v1/theme.ui_status", null, function(res, err) {
            if (!tab) return;
            if (err) tab.statusMessage("Card shape: " + err.message, true);
            else tab.look = res;
        });
    }

    // A patch of ui.json for the active theme. On an error the file is read
    // again, so the row shows what is in force.
    function sendLook(patch, doing, done) {
        var themeTag = tab.themeTag;
        tab.statusMessage(doing + " for " + themeTag + "...", false);
        kaiki.call("v1/theme.ui_set", patch, function(res, err) {
            if (!tab) return;
            if (err) {
                tab.statusMessage("Card shape: " + err.message, true);
                reloadLook();
                return;
            }
            tab.look = res;
            tab.statusMessage(done + " for " + themeTag, false);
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
        // On the card shape R is the row's own: back to the theme's shape,
        // not the defaults of notifications.json.
        for (var it = tab.Window.activeFocusItem; it && it !== tab; it = it.parent) {
            if (it.sourceKey) {
                sendLook({ reset: [it.sourceKey] }, "Resetting the card shape", "Restored the theme's card shape");
                return true;
            }
        }
        send({ reset: true }, "the defaults");
        return true;
    }

    function refresh() {
        reload(false);
        reloadLook();
    }

    onVisibleChanged: if (visible) refresh()
    Component.onCompleted: if (visible) refresh()

    Connections {
        target: tab.kaiki
        // A theme switch, `kaiki theme ui set` from a terminal, the Desktop section's Theme Default.
        function onEventReceived(topic, eventType, data) {
            if (topic === "theme" && tab.visible) tab.reloadLook();
        }
        function onConnectedChanged() {
            if (tab.kaiki.connected && tab.visible) tab.reloadLook();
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
                visible: tab.shaped
                kaiki: tab.kaiki
                title: "Card shape"
                note: "(the stacks cards of " + tab.themeTag + "; saved per theme in ui.json)"
                overridden: tab.shaped && tab.look.overridden.indexOf("layout") >= 0
            }
            SettingChoice {
                visible: tab.shaped
                kaiki: tab.kaiki
                options: tab.shaped ? tab.look.layouts : []
                value: tab.shaped ? tab.look.values.layout : ""
                sourceKey: "layout"
                onPicked: function(id) {
                    if (id === value) return;
                    tab.sendLook({ layout: id }, "Saving card shape " + id, "Saved card shape " + id);
                }
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Popups"
                note: "(critical ones stay; a sender's own time wins)"
            }
            // A number takes Left and Right for itself, so each has a line.
            SettingStepper {
                kaiki: tab.kaiki
                title: "Low urgency stays"
                value: tab.st.popup.low_ms
                from: tab.st.ranges.popup_ms.min
                to: tab.st.ranges.popup_ms.max
                step: 1000
                bigStep: 5000
                format: tab.seconds
                defaultValue: tab.st.defaults.popup.low_ms
                onMoved: function(v) { tab.send({ popup: { low_ms: v } }, "low popups: " + tab.seconds(v)); }
                onResetRequested: tab.send({ popup: { low_ms: defaultValue } }, "low popups: " + tab.seconds(defaultValue))
            }
            SettingStepper {
                kaiki: tab.kaiki
                title: "Normal urgency stays"
                value: tab.st.popup.normal_ms
                from: tab.st.ranges.popup_ms.min
                to: tab.st.ranges.popup_ms.max
                step: 1000
                bigStep: 5000
                format: tab.seconds
                defaultValue: tab.st.defaults.popup.normal_ms
                onMoved: function(v) { tab.send({ popup: { normal_ms: v } }, "normal popups: " + tab.seconds(v)); }
                onResetRequested: tab.send({ popup: { normal_ms: defaultValue } }, "normal popups: " + tab.seconds(defaultValue))
            }
            SettingStepper {
                kaiki: tab.kaiki
                title: "On screen at once"
                value: tab.st.popup.max
                from: tab.st.ranges.popup_max.min
                to: tab.st.ranges.popup_max.max
                bigStep: 2
                defaultValue: tab.st.defaults.popup.max
                onMoved: function(v) { tab.send({ popup: { max: v } }, "popups at once: " + v); }
                onResetRequested: tab.send({ popup: { max: defaultValue } }, "popups at once: " + defaultValue)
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
