import QtQuick
import QtQuick.Layouts

// Settings hub tab: the desktop clock and the watermark (overlay.json).
SettingsSection {
    id: tab

    sectionId: "clock"
    title: "Clock & Overlay"
    hint: "←↑↓→/hjkl · Enter · R theme default"

    readonly property var clock: (kaiki.overlayConfig && kaiki.overlayConfig.clock) || ({})
    readonly property var watermark: (kaiki.overlayConfig && kaiki.overlayConfig.activate_linux) || ({})

    // Sends only the changed block and field; kaikid merges it. The clock's
    // look is saved per theme, the watermark and both on/off switches are not.
    function send(clockPatch, watermarkPatch) {
        var themeTag = tab.themeTag;
        var patch = {};
        if (clockPatch) patch.clock = clockPatch;
        if (watermarkPatch) patch.activate_linux = watermarkPatch;
        var perTheme = !!(clockPatch && clockPatch.enabled === undefined);
        tab.statusMessage("Updating overlay...", false);
        kaiki.call("v1/overlay.set", patch, function(res, err) {
            if (err) {
                tab.statusMessage("Overlay error: " + err.message, true);
                return;
            }
            if (res && res.clock) kaiki.overlayConfig = res;
            tab.statusMessage(perTheme ? ("Clock saved for " + themeTag) : "Overlay saved", false);
        });
    }

    function resetToThemeDefault() {
        var themeTag = tab.themeTag;
        tab.statusMessage("Resetting clock for " + themeTag + " to theme default...", false);
        kaiki.call("v1/overlay.set", { reset_theme: true }, function(res, err) {
            if (err) {
                tab.statusMessage("Overlay reset error: " + err.message, true);
                return;
            }
            var styleName = (res && res.clock && res.clock.style) ? res.clock.style : "default";
            tab.statusMessage("Restored clock default for " + themeTag + " · " + styleName, false);
        });
    }

    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        resetToThemeDefault();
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
                    kaiki: tab.kaiki
                    title: "Desktop Clock"
                    checked: !!tab.clock.enabled
                    onToggled: function(checked) { tab.send({ enabled: checked }, null); }
                }
                SettingToggle {
                    kaiki: tab.kaiki
                    title: "Activate Linux"
                    checked: !!tab.watermark.enabled
                    onToggled: function(checked) { tab.send(null, { enabled: checked }); }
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
                text: "Clock style, position and size are saved per theme (" + kaiki.themeShort + "). On/off and the watermark are global."
                color: kaiki.muted
                font.family: kaiki.fontUI
                font.pixelSize: 10
            }

            SettingHeading { kaiki: tab.kaiki; title: "Clock Style" }
            SettingChoice {
                kaiki: tab.kaiki
                options: ["stacked", "outline", "editorial", "cyber", "analog", "japanese"]
                value: tab.clock.style || ""
                onPicked: function(id) { tab.send({ style: id }, null); }
            }

            SettingHeading { kaiki: tab.kaiki; title: "Clock Position" }
            SettingChoice {
                kaiki: tab.kaiki
                options: ["top-left", "top-center", "top-right", "center", "bottom-left", "bottom-right"]
                value: tab.clock.position || ""
                onPicked: function(id) { tab.send({ position: id }, null); }
            }

            Row {
                spacing: 16

                SettingChoice {
                    kaiki: tab.kaiki
                    caption: "Size:"
                    options: ["S", "M", "L"]
                    value: tab.clock.size || ""
                    chipWidth: 36
                    chipHeight: 28
                    chipRadius: 6
                    onPicked: function(id) { tab.send({ size: id }, null); }
                }
                SettingChoice {
                    kaiki: tab.kaiki
                    caption: "Watermark Lang:"
                    options: [{ id: "ru", label: "RU" }, { id: "en", label: "EN" }]
                    value: tab.watermark.lang || ""
                    chipWidth: 42
                    chipHeight: 28
                    chipRadius: 6
                    onPicked: function(id) { tab.send(null, { lang: id }); }
                }
            }
        }
    }
}
