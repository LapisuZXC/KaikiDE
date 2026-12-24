import QtQuick
import QtQuick.Layouts

// Settings hub tab: the active theme's animation preset (anim.json).
SettingsSection {
    id: tab

    sectionId: "animations"
    title: "Animations"
    hint: "←↑↓→/hjkl move · Enter pick · R reset this setting"
    entryItem: engineChoice
    sources: kaiki.animSources

    // With an anim.json kaikid cannot read there is nothing true to light.
    readonly property bool readable: kaiki.animError === ""
    readonly property var cfg: readable ? (kaiki.animConfig || ({})) : ({})
    readonly property bool isNative: kaiki.animEffective === "native"
    readonly property string intensity: cfg.intensity || ""

    // Sends only the changed field. kaikid merges it into the file on disk, so
    // a second click made before the first one's event arrives cannot undo it.
    // It names the theme on screen, so a theme switch that lands first does
    // not turn the click into an override of the new theme.
    function send(patch) {
        var themeTag = tab.themeTag;
        patch.theme_id = kaiki.themeId;
        tab.statusMessage("Applying animations for " + themeTag + "...", false);
        kaiki.call("v1/anim.set", patch, function(res, err) {
            if (err) {
                tab.statusMessage("Anim error: " + err.message, true);
                return;
            }
            var cfg = (res && res.config) ? res.config : (kaiki.animConfig || {});
            // The reply is the merged config; showing it now keeps the buttons
            // true while the anim event and its status round trip are in flight.
            if (res && res.config) kaiki.animConfig = res.config;
            var applyRes = (res && res.apply) ? res.apply : null;
            var reloaded = !!(applyRes && applyRes.reloaded);
            var eff = (applyRes && applyRes.resolution && applyRes.resolution.effective_engine)
                ? applyRes.resolution.effective_engine
                : (kaiki.animEffective || cfg.engine || "auto");
            themeTag = tab.tagOf(res ? res.theme_id : "", themeTag);
            // The saved entry of that theme; without one it follows itself, and
            // the config is the look in force.
            var look = (res && cfg.themes && cfg.themes[res.theme_id]) || cfg;
            var stateText = reloaded ? ("Applied for " + themeTag + " (Hyprland reloaded)") : ("Saved for " + themeTag);
            tab.statusMessage(stateText + " · " + eff + " · " + look.window_style + " · blur " + (look.blur_enabled ? "on" : "off"), false);
        });
    }

    function resetToThemeDefault() {
        var themeTag = tab.themeTag;
        tab.statusMessage("Resetting animations for " + themeTag + " to theme default...", false);
        kaiki.call("v1/anim.set", { reset_theme: true, theme_id: kaiki.themeId }, function(res, err) {
            if (err) {
                tab.statusMessage("Reset error: " + err.message, true);
                return;
            }
            themeTag = tab.tagOf(res ? res.theme_id : "", themeTag);
            var styleName = (res && res.config && res.config.window_style) || "default";
            tab.statusMessage("Restored theme default for " + themeTag + " · " + styleName, false);
        });
    }

    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        resetFocused(function(key) { send({ reset: [key] }); });
        return true;
    }

    // The gaps are sized for the whole tab to show in the hub's window with
    // no scrolling; the pane still scrolls, and follows the focus, when a
    // taller font makes the column longer than the window.
    Flickable {
        anchors.fill: parent
        contentHeight: animCol.implicitHeight
        clip: true

        ColumnLayout {
            id: animCol
            width: parent.width
            spacing: 6

            SettingHeading {
                kaiki: tab.kaiki
                title: "Animations"
                note: "For this theme"
                resetLabel: "Theme default"
                resettable: !tab.readable || tab.anyOverridden(Object.keys(tab.sources || {}))
                onResetRequested: tab.resetToThemeDefault()
            }

            Text {
                visible: !tab.readable
                Layout.fillWidth: true
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: "Not in effect, the last animations that worked stay: " + tab.kaiki.animError
                color: tab.kaiki.err
                font.family: tab.kaiki.fontUI
                font.pixelSize: 11
            }

            SettingHeading { sub: true; kaiki: tab.kaiki; title: "Engine"; overridden: tab.overridden("engine") }
            SettingChoice {
                id: engineChoice
                Layout.fillWidth: true
                kaiki: tab.kaiki
                options: ["auto", "hyprimate", "native"]
                value: tab.cfg.engine || ""
                sourceKey: "engine"
                onPicked: function(id) { tab.send({ engine: id }); }
            }
            // Said while it explains something on screen: the window styles
            // below are dimmed without hyprimate.
            Text {
                visible: tab.readable && tab.isNative
                Layout.fillWidth: true
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: "Native runs now" + (tab.kaiki.animFallbackReason !== "" ? ": " + tab.kaiki.animFallbackReason : "") + "."
                color: tab.kaiki.warn
                font.family: tab.kaiki.fontUI
                font.pixelSize: 11
            }

            SettingHeading {
                sub: true
                kaiki: tab.kaiki
                title: "Window style"
                overridden: tab.overridden("window_style")
                note: tab.isNative ? "Needs the hyprimate engine" : "How a window bends and opens"
                warn: tab.isNative
            }
            SettingChoice {
                Layout.fillWidth: true
                kaiki: tab.kaiki
                options: ["liquid", "cloth", "paper", "bubble", "smoke", "swarm", "construction", "burn"]
                value: tab.cfg.window_style || ""
                sourceKey: "window_style"
                dim: tab.isNative
                onPicked: function(id) { tab.send({ window_style: id }); }
            }

            SettingHeading {
                sub: true
                kaiki: tab.kaiki
                title: "Intensity"
                overridden: tab.overridden("intensity")
                note: "Notifications follow it too"
            }
            SettingChoice {
                Layout.fillWidth: true
                kaiki: tab.kaiki
                options: ["full", "reduced", "minimal"]
                value: tab.intensity
                sourceKey: "intensity"
                onPicked: function(id) { tab.send({ intensity: id }); }
            }

            SettingHeading {
                sub: true
                kaiki: tab.kaiki
                title: "Speed"
                overridden: tab.overridden("speed")
                note: "Windows, workspaces and notifications"
            }
            SettingChoice {
                Layout.fillWidth: true
                kaiki: tab.kaiki
                options: ["fast", "normal", "smooth"]
                value: tab.cfg.speed || ""
                sourceKey: "speed"
                onPicked: function(id) { tab.send({ speed: id }); }
            }

            // A switch always reads On or Off, so an unreadable file hides them.
            SettingHeading { sub: true; visible: tab.readable; kaiki: tab.kaiki; title: "Effects" }
            SettingToggle {
                visible: tab.readable
                kaiki: tab.kaiki
                title: "Drag physics"
                checked: !!tab.cfg.drag_enabled
                sourceKey: "drag_enabled"
                overridden: tab.overridden("drag_enabled")
                dim: note !== ""
                note: tab.intensity === "minimal" ? "off at minimal intensity" : ""
                onToggled: function(checked) { tab.send({ drag_enabled: checked }); }
            }
            SettingToggle {
                visible: tab.readable
                kaiki: tab.kaiki
                title: "Blur"
                note: "terminal and panels"
                checked: !!tab.cfg.blur_enabled
                sourceKey: "blur_enabled"
                overridden: tab.overridden("blur_enabled")
                onToggled: function(checked) { tab.send({ blur_enabled: checked }); }
            }
            SettingToggle {
                visible: tab.readable
                kaiki: tab.kaiki
                title: "Border shimmer"
                checked: !!tab.cfg.border_shimmer
                sourceKey: "border_shimmer"
                overridden: tab.overridden("border_shimmer")
                dim: tab.intensity !== "" && tab.intensity !== "full"
                note: dim ? "needs full intensity" : checked ? "redraws the screen all the time" : ""
                onToggled: function(checked) { tab.send({ border_shimmer: checked }); }
            }
        }
    }
}
