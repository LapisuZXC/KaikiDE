import QtQuick
import QtQuick.Layouts

// Settings hub tab: the desktop clock (overlay.json).
SettingsSection {
    id: tab

    sectionId: "clock"
    title: "Clock & Overlay"
    hint: sourceHint !== "" ? sourceHint : "←↑↓→/hjkl · Enter · R resets the setting in focus"
    sources: kaiki.overlaySources

    // With an overlay.json kaikid cannot read there is nothing true to light.
    readonly property bool readable: kaiki.overlayError === ""
    readonly property var clock: (readable && kaiki.overlayConfig && kaiki.overlayConfig.clock) || ({})

    // Sends only the changed field; kaikid merges it. The clock's look is
    // saved per theme, its on/off switch is not. The patch names the theme on
    // screen, so a theme switch that lands first does not change its target.
    function send(clockPatch) {
        sendPatch({ clock: clockPatch }, clockPatch.enabled === undefined);
    }

    function sendPatch(patch, perTheme) {
        var themeTag = tab.themeTag;
        patch.theme_id = kaiki.themeId;
        tab.statusMessage("Updating overlay...", false);
        kaiki.call("v1/overlay.set", patch, function(res, err) {
            if (err) {
                tab.statusMessage("Overlay error: " + err.message, true);
                return;
            }
            if (res && res.clock) kaiki.overlayConfig = res;
            themeTag = tab.tagOf(res ? res.theme_id : "", themeTag);
            tab.statusMessage(perTheme ? ("Clock saved for " + themeTag) : "Overlay saved", false);
        });
    }

    function resetToThemeDefault() {
        var themeTag = tab.themeTag;
        tab.statusMessage("Resetting clock for " + themeTag + " to theme default...", false);
        kaiki.call("v1/overlay.set", { reset_theme: true, theme_id: kaiki.themeId }, function(res, err) {
            if (err) {
                tab.statusMessage("Overlay reset error: " + err.message, true);
                return;
            }
            themeTag = tab.tagOf(res ? res.theme_id : "", themeTag);
            var styleName = (res && res.clock && res.clock.style) ? res.clock.style : "default";
            tab.statusMessage("Restored clock default for " + themeTag + " · " + styleName, false);
        });
    }

    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        resetFocused(function(key) { sendPatch({ reset: [key] }, key !== "clock.enabled"); });
        return true;
    }

    Flickable {
        anchors.fill: parent
        contentHeight: ovCol.implicitHeight
        clip: true

        ColumnLayout {
            id: ovCol
            width: parent.width
            spacing: 14

            Row {
                spacing: 12

                SettingToggle {
                    visible: tab.readable
                    kaiki: tab.kaiki
                    title: "Desktop Clock"
                    checked: !!tab.clock.enabled
                    sourceKey: "clock.enabled"
                    overridden: tab.overridden("clock.enabled")
                    onToggled: function(checked) { tab.send({ enabled: checked }); }
                }
                SettingButton {
                    kaiki: tab.kaiki
                    label: "Theme Default"
                    implicitHeight: 32
                    textColor: kaiki.accent1
                    onClicked: tab.resetToThemeDefault()
                }
            }

            Text {
                visible: !tab.readable
                Layout.fillWidth: true
                wrapMode: Text.Wrap
                textFormat: Text.PlainText
                text: "Not in effect, the clock keeps its last look: " + tab.kaiki.overlayError
                color: tab.kaiki.err
                font.family: tab.kaiki.fontUI
                font.pixelSize: 11
            }

            Text {
                textFormat: Text.PlainText
                text: "Clock style, position and size are saved per theme (" + kaiki.themeShort + "). On/off is global."
                color: kaiki.muted
                font.family: kaiki.fontUI
                font.pixelSize: 10
            }

            SettingHeading { kaiki: tab.kaiki; title: "Clock Style"; overridden: tab.overridden("clock.style") }
            SettingChoice {
                kaiki: tab.kaiki
                options: ["stacked", "outline", "editorial", "cyber", "analog", "japanese"]
                value: tab.clock.style || ""
                sourceKey: "clock.style"
                onPicked: function(id) { tab.send({ style: id }); }
            }

            SettingHeading { kaiki: tab.kaiki; title: "Clock Position"; overridden: tab.overridden("clock.position") }
            SettingChoice {
                kaiki: tab.kaiki
                options: ["top-left", "top-center", "top-right", "center", "bottom-left", "bottom-right"]
                value: tab.clock.position || ""
                sourceKey: "clock.position"
                onPicked: function(id) { tab.send({ position: id }); }
            }

            SettingChoice {
                kaiki: tab.kaiki
                caption: "Size:"
                options: ["S", "M", "L"]
                value: tab.clock.size || ""
                sourceKey: "clock.size"
                overridden: tab.overridden("clock.size")
                chipWidth: 36
                chipHeight: 28
                chipRadius: 6
                onPicked: function(id) { tab.send({ size: id }); }
            }
        }
    }
}
