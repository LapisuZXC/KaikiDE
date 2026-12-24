import QtQuick
import QtQuick.Layouts

// Settings hub tab: the desktop clock (overlay.json).
SettingsSection {
    id: tab

    sectionId: "clock"
    title: "Clock & Overlay"
    hint: sourceHint !== "" ? sourceHint : "←↑↓→/hjkl · Enter · R theme default"
    sources: kaiki.overlaySources

    readonly property var clock: (kaiki.overlayConfig && kaiki.overlayConfig.clock) || ({})

    // Sends only the changed field; kaikid merges it. The clock's look is
    // saved per theme, its on/off switch is not.
    function send(clockPatch) {
        var themeTag = tab.themeTag;
        var patch = { clock: clockPatch };
        var perTheme = clockPatch.enabled === undefined;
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
                textFormat: Text.PlainText
                text: "Clock style, position and size are saved per theme (" + kaiki.themeShort + "). On/off is global."
                color: kaiki.noteColor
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
