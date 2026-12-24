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
    hint: sourceHint !== "" ? sourceHint : "↑↓/jk · ←→/hl · Enter · R resets the setting in focus"
    entryItem: layoutChoice
    // notifications.json's fields are "notify.<field>" here: its "layout" is
    // the hub's look, the "layout" of ui.json is the card shape.
    sources: {
        var out = {};
        for (var key in (st.sources || {})) out["notify." + key] = st.sources[key];
        if (look) out.layout = look.sources.layout;
        return out;
    }

    // The settings in force with their defaults and ranges, as kaikid sent them.
    readonly property var st: kaiki.notifySettings
    readonly property bool dnd: !!(kaiki.notifyState && kaiki.notifyState.dnd)

    // The last read of the settings failed: the tab shows older values.
    property bool stale: false

    // v1/theme.ui_status of the active theme; null until the first reply.
    property var look: null
    // Talismans have one shape of their own; only the plain cards take the theme's.
    readonly property bool shaped: st.layout === "stacks" && look !== null

    // Turning the history off deletes its file, so that takes a second press.
    property bool historyArmed: false

    signal rulesRequested()

    Timer {
        id: historyDisarm
        interval: 5000
        onTriggered: tab.historyArmed = false
    }

    function setHistory(on) {
        if (!on && !historyArmed) {
            historyArmed = true;
            historyDisarm.restart();
            tab.statusMessage("Press again to turn it off and delete the saved history", true);
            return;
        }
        historyArmed = false;
        send({ history: on }, "history on disk " + (on ? "on" : "off"));
    }

    function resetSetting(key) {
        if (key === "layout") sendLook({ reset: ["layout"] }, "Resetting the card shape", "Restored the theme's card shape");
        else send({ reset: [key.slice("notify.".length)] }, "the default");
    }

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
        resetFocused(resetSetting);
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
            if (tab.kaiki.connected && tab.visible) tab.refresh();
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
                overridden: tab.overridden("notify.layout")
                note: "(the hub and the popups; the apps hub follows it)"
            }
            SettingChoice {
                id: layoutChoice
                kaiki: tab.kaiki
                options: tab.st.layouts
                value: tab.st.layout
                sourceKey: "notify.layout"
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
                sourceKey: "notify.popup.low_ms"
                overridden: tab.overridden(sourceKey)
                value: tab.st.popup.low_ms
                from: tab.st.ranges.popup_ms.min
                to: tab.st.ranges.popup_ms.max
                step: 1000
                bigStep: 5000
                format: tab.seconds
                defaultValue: tab.st.defaults.popup.low_ms
                onMoved: function(v) { tab.send({ popup: { low_ms: v } }, "low popups: " + tab.seconds(v)); }
                onResetRequested: tab.resetSetting(sourceKey)
            }
            SettingStepper {
                kaiki: tab.kaiki
                title: "Normal urgency stays"
                sourceKey: "notify.popup.normal_ms"
                overridden: tab.overridden(sourceKey)
                value: tab.st.popup.normal_ms
                from: tab.st.ranges.popup_ms.min
                to: tab.st.ranges.popup_ms.max
                step: 1000
                bigStep: 5000
                format: tab.seconds
                defaultValue: tab.st.defaults.popup.normal_ms
                onMoved: function(v) { tab.send({ popup: { normal_ms: v } }, "normal popups: " + tab.seconds(v)); }
                onResetRequested: tab.resetSetting(sourceKey)
            }
            SettingStepper {
                kaiki: tab.kaiki
                title: "On screen at once"
                sourceKey: "notify.popup.max"
                overridden: tab.overridden(sourceKey)
                value: tab.st.popup.max
                from: tab.st.ranges.popup_max.min
                to: tab.st.ranges.popup_max.max
                bigStep: 2
                defaultValue: tab.st.defaults.popup.max
                onMoved: function(v) { tab.send({ popup: { max: v } }, "popups at once: " + v); }
                onResetRequested: tab.resetSetting(sourceKey)
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "History"
                note: tab.historyArmed ? "press again: the saved history will be deleted" : "(off: in memory only, the file is deleted)"
                warn: tab.historyArmed
            }
            SettingToggle {
                kaiki: tab.kaiki
                title: "Keep history on disk"
                checked: tab.st.history
                sourceKey: "notify.history"
                overridden: tab.overridden(sourceKey)
                onToggled: function(checked) { tab.setHistory(checked); }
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
                    label: "Reset all notification settings"
                    implicitHeight: 32
                    padding: 12
                    textColor: kaiki.accent1
                    onClicked: tab.send({ reset: true }, "the defaults")
                }
            }
        }
    }
}
