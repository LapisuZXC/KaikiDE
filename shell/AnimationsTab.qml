import QtQuick
import QtQuick.Layouts

// Settings hub tab: the active theme's animation preset (anim.json).
SettingsSection {
    id: tab

    sectionId: "animations"
    title: "Animations"
    hint: sourceHint !== "" ? sourceHint : "←↑↓→/hjkl · Enter · R theme default"
    entryItem: engineChoice
    sources: kaiki.animSources

    readonly property var cfg: kaiki.animConfig || ({})
    readonly property bool isNative: kaiki.animEffective === "native"
    readonly property string intensity: cfg.intensity || "full"

    // Sends only the changed field. kaikid merges it into the file on disk, so
    // a second click made before the first one's event arrives cannot undo it.
    function send(patch) {
        var themeTag = tab.themeTag;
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
            var stateText = reloaded ? ("Applied for " + themeTag + " (Hyprland reloaded)") : ("Saved for " + themeTag);
            tab.statusMessage(stateText + " · " + eff + " · " + cfg.window_style + " · blur " + (cfg.blur_enabled ? "ON" : "OFF"), false);
        });
    }

    function resetToThemeDefault() {
        var themeTag = tab.themeTag;
        tab.statusMessage("Resetting animations for " + themeTag + " to theme default...", false);
        kaiki.call("v1/anim.set", { reset_theme: true }, function(res, err) {
            if (err) {
                tab.statusMessage("Reset error: " + err.message, true);
                return;
            }
            var styleName = (res && res.config && res.config.window_style) || "default";
            tab.statusMessage("Restored theme default for " + themeTag + " · " + styleName, false);
        });
    }

    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        resetToThemeDefault();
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

            RowLayout {
                Layout.fillWidth: true
                spacing: 10

                Text {
                    textFormat: Text.PlainText
                    text: "Theme: " + kaiki.themeShort + " · Active: " + kaiki.animEffective + " · Plugin: " + (kaiki.pluginLoaded ? "yes" : "no")
                    color: kaiki.accent1
                    font.family: kaiki.fontUI
                    font.pixelSize: 12
                    font.bold: true
                }

                Text {
                    textFormat: Text.PlainText
                    text: kaiki.animFallbackReason !== "" ? "(" + kaiki.animFallbackReason + ")" : ""
                    color: kaiki.warn
                    font.family: kaiki.fontUI
                    font.pixelSize: 11
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }

                SettingButton {
                    kaiki: tab.kaiki
                    label: "Theme Default"
                    implicitHeight: 28
                    padding: 10
                    textColor: kaiki.accent1
                    onClicked: tab.resetToThemeDefault()
                }
            }

            Text {
                text: "Saved per theme — switching themes restores each theme's animation preset."
                color: kaiki.noteColor
                font.family: kaiki.fontUI
                font.pixelSize: 10
            }

            SettingHeading { kaiki: tab.kaiki; title: "Engine"; overridden: tab.overridden("engine") }
            SettingChoice {
                id: engineChoice
                kaiki: tab.kaiki
                options: ["auto", "hyprimate", "native"]
                value: tab.cfg.engine || ""
                sourceKey: "engine"
                onPicked: function(id) { tab.send({ engine: id }); }
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Window Style"
                overridden: tab.overridden("window_style")
                note: tab.isNative ? "(hyprimate only — switch Engine from native)" : "(hyprimate physics shader)"
                warn: tab.isNative
            }
            SettingChoice {
                kaiki: tab.kaiki
                options: ["liquid", "cloth", "paper", "bubble", "smoke", "swarm", "construction", "burn"]
                value: tab.cfg.window_style || ""
                sourceKey: "window_style"
                dim: tab.isNative
                onPicked: function(id) { tab.send({ window_style: id }); }
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Intensity"
                overridden: tab.overridden("intensity")
                note: "(full: physics + shimmer · reduced: softer · minimal: fastest; notifications follow it)"
            }
            SettingChoice {
                kaiki: tab.kaiki
                options: ["full", "reduced", "minimal"]
                value: tab.intensity
                sourceKey: "intensity"
                onPicked: function(id) { tab.send({ intensity: id }); }
            }

            SettingHeading {
                kaiki: tab.kaiki
                title: "Speed"
                overridden: tab.overridden("speed")
                note: "(Hyprland workspace, window & layer curve speed; notification motion too)"
            }
            SettingChoice {
                kaiki: tab.kaiki
                options: ["fast", "normal", "smooth"]
                value: tab.cfg.speed || ""
                sourceKey: "speed"
                onPicked: function(id) { tab.send({ speed: id }); }
            }

            SettingHeading { kaiki: tab.kaiki; title: "Effects & Physics" }
            Row {
                spacing: 10

                SettingToggle {
                    kaiki: tab.kaiki
                    title: "Drag Physics"
                    checked: !!tab.cfg.drag_enabled
                    sourceKey: "drag_enabled"
                    overridden: tab.overridden("drag_enabled")
                    note: tab.intensity === "minimal" ? "off in minimal" : ""
                    onToggled: function(checked) { tab.send({ drag_enabled: checked }); }
                }
                SettingToggle {
                    kaiki: tab.kaiki
                    title: "Blur (Kitty & Layers)"
                    checked: !!tab.cfg.blur_enabled
                    sourceKey: "blur_enabled"
                    overridden: tab.overridden("blur_enabled")
                    onToggled: function(checked) { tab.send({ blur_enabled: checked }); }
                }
                SettingToggle {
                    kaiki: tab.kaiki
                    title: "Border Shimmer"
                    checked: !!tab.cfg.border_shimmer
                    sourceKey: "border_shimmer"
                    overridden: tab.overridden("border_shimmer")
                    note: tab.intensity !== "full" ? "full only" : ""
                    onToggled: function(checked) { tab.send({ border_shimmer: checked }); }
                }
            }
        }
    }
}
