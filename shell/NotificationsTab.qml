import QtQuick
import QtQuick.Layouts

// Settings hub tab: notifications.json (the hub's look, the popups, the
// history) through v1/notify.settings, and Do Not Disturb. The per-app rules
// stay in the notification hub; this tab links to them. Two settings here belong
// to the theme (ui.json, v1/theme.ui_set): the shape of the stacks cards and the
// glow of the talismans. Each shows only with the layout that draws it.
SettingsSection {
    id: tab

    sectionId: "notifications"
    title: "Notifications"
    hint: onNumber ? "↑↓/jk move · ←→/hl change · Shift step faster · R reset this setting" : "↑↓←→/hjkl move · Enter pick · R reset this setting"
    entryItem: layoutChoice
    // notifications.json's fields are "notify.<field>" here: its "layout" is
    // the hub's look, the "layout" of ui.json is the card shape.
    sources: {
        var out = {};
        for (var key in (st.sources || {})) out["notify." + key] = st.sources[key];
        // A layout that follows the style is nothing to reset here.
        if (follows) out["notify.layout"] = { layer: "default" };
        if (look) {
            out.layout = look.sources.layout;
            out.glow_intensity = look.sources.glow_intensity;
        }
        return out;
    }

    // The settings in force with their defaults and ranges, as kaikid sent them.
    readonly property var st: kaiki.notifySettings
    readonly property bool follows: st.layout_choice === "follow"
    readonly property string layoutNote: {
        if (follows) return "Now " + layoutChoice.words(st.layout) + ", with the " + layoutChoice.words(kaiki.style) + " style";
        return "The hub and the popups";
    }
    readonly property bool dnd: !!(kaiki.notifyState && kaiki.notifyState.dnd)

    // The last read of the settings failed: the tab shows older values.
    property bool stale: false

    // v1/theme.ui_status of the active theme; null until the first reply.
    property var look: null
    // Talismans have one shape of their own; only the plain cards take the theme's.
    readonly property bool shaped: st.layout === "stacks" && look !== null
    // The glow is the raised edge of a talisman's characters, which light
    // themes draw flat.
    readonly property bool glows: st.layout === "talismans" && look !== null && kaiki.themeVariant !== "light"

    // Turning the history off deletes its file, so that takes a second press.
    // The second half of a double click is not one.
    property bool historyArmed: false
    property double historyArmedAt: 0

    Timer {
        id: historyDisarm
        interval: 5000
        onTriggered: tab.historyArmed = false
    }

    function setHistory(on) {
        if (!on && !historyArmed) {
            historyArmed = true;
            historyArmedAt = Date.now();
            historyDisarm.restart();
            tab.statusMessage("Press again to turn it off and delete the saved history", true);
            return;
        }
        if (!on && Date.now() - historyArmedAt < Qt.styleHints.mouseDoubleClickInterval) return;
        historyArmed = false;
        send({ history: on }, "history on disk " + (on ? "on" : "off"));
    }

    function resetSetting(key) {
        if (key === "layout") sendLook({ reset: ["layout"] }, "Resetting the card shape", "Restored the theme's card shape");
        else if (key === "glow_intensity") sendLook({ reset: [key] }, "Resetting the talisman glow", "Restored the theme's talisman glow");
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
            if (err) tab.statusMessage("Theme look: " + err.message, true);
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
                tab.statusMessage("Theme look: " + err.message, true);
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
        // A theme switch, `kaiki theme ui set` from a terminal, the Desktop section.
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
            spacing: 6

            SettingHeading {
                kaiki: tab.kaiki
                title: "Notifications"
                note: "For every theme"
                resetLabel: "Defaults"
                resettable: tab.stale || tab.anyOverridden(Object.keys(tab.sources).filter(function(key) { return key.indexOf("notify.") === 0; }))
                onResetRequested: tab.send({ reset: true }, "the defaults")
            }

            SettingHeading {
                sub: true
                kaiki: tab.kaiki
                title: "Layout"
                overridden: tab.overridden("notify.layout")
                note: tab.layoutNote
            }
            SettingChoice {
                id: layoutChoice
                Layout.fillWidth: true
                kaiki: tab.kaiki
                options: tab.st.layouts.map(function(id) { return id === "follow" ? { id: id, label: "Follow the style" } : id; })
                value: tab.st.layout_choice
                sourceKey: "notify.layout"
                onPicked: function(id) { tab.send({ layout: id }, "layout: " + (id === "follow" ? "follow the style" : id)); }
            }

            SettingHeading {
                sub: true
                kaiki: tab.kaiki
                title: "Popups"
                note: "Critical ones stay, and a sender's own time wins"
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
            SettingToggle {
                kaiki: tab.kaiki
                title: "Show over fullscreen windows"
                checked: tab.st.popup.fullscreen
                sourceKey: "notify.popup.fullscreen"
                overridden: tab.overridden(sourceKey)
                onToggled: function(checked) { tab.send({ popup: { fullscreen: checked } }, "popups over fullscreen: " + (checked ? "on" : "off")); }
            }

            SettingHeading {
                sub: true
                kaiki: tab.kaiki
                title: "History"
                note: tab.historyArmed ? "Press again: the saved history will be deleted" : "Off keeps it in memory only and deletes the file"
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
                sub: true
                kaiki: tab.kaiki
                title: "Quiet"
                note: "Critical notifications still pop up"
            }
            SettingToggle {
                kaiki: tab.kaiki
                title: "Do Not Disturb"
                checked: tab.dnd
                onToggled: function(checked) { tab.setDnd(checked); }
            }
            SettingButton {
                kaiki: tab.kaiki
                label: "Rules for single apps →"
                bold: false
                onClicked: tab.hub.openNotificationRules()
            }

            SettingHeading {
                Layout.topMargin: 6
                visible: tab.shaped || tab.glows
                kaiki: tab.kaiki
                title: tab.shaped ? "Card shape" : "Talismans"
                note: "For this theme"
                overridden: tab.shaped && tab.look.overridden.indexOf("layout") >= 0
                resetLabel: "Theme default"
                resettable: tab.look !== null && tab.look.overridden.indexOf(tab.shaped ? "layout" : "glow_intensity") >= 0
                onResetRequested: tab.resetSetting(tab.shaped ? "layout" : "glow_intensity")
            }
            SettingChoice {
                visible: tab.shaped
                Layout.fillWidth: true
                kaiki: tab.kaiki
                options: tab.shaped ? tab.look.layouts : []
                value: tab.shaped ? tab.look.values.layout : ""
                sourceKey: "layout"
                onPicked: function(id) {
                    tab.sendLook({ layout: id }, "Saving card shape " + id, "Saved card shape " + id);
                }
            }
            SettingStepper {
                visible: tab.glows
                kaiki: tab.kaiki
                title: "Talisman glow"
                sourceKey: "glow_intensity"
                overridden: tab.glows && tab.look.overridden.indexOf("glow_intensity") >= 0
                // The file holds a share of one; the row counts in percent.
                value: tab.glows ? Math.round(tab.look.values.glow_intensity * 100) : 0
                from: tab.glows ? Math.round(tab.look.limits.glow_intensity.min * 100) : 0
                to: tab.glows ? Math.round(tab.look.limits.glow_intensity.max * 100) : 0
                step: 5
                bigStep: 20
                suffix: "%"
                defaultValue: tab.glows ? Math.round(tab.look.defaults.glow_intensity * 100) : from - 1
                onMoved: function(v) { tab.sendLook({ glow_intensity: v / 100 }, "Saving talisman glow " + v + "%", "Saved talisman glow " + v + "%"); }
                onResetRequested: tab.resetSetting("glow_intensity")
            }
        }
    }
}
