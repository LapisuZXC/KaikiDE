import QtQuick

// Settings hub tab: the desktop itself. The style of the shell comes
// first and belongs to no theme (desktop.json). The look of the active theme (radius,
// border, cursor) is saved per theme in ui.json; the idle
// times and the volume and brightness keys belong to no theme (desktop.json).
SettingsSection {
    id: tab

    sectionId: "desktop"
    entryItem: styleChoice
    listOpen: look.pickerOpen
    hint: look.pickerOpen ? "↑↓/jk move · Home/End jump · Enter pick"
        : (onNumber ? "↑↓/jk move · ←→/hl change · Shift step faster · R reset this setting" : "↑↓←→/hjkl move · Enter pick · R reset this setting")
    // The two halves name their fields differently ("radius", "idle.lock").
    sources: Object.assign({}, look.sources, system.sources)

    readonly property bool styleChosen: system.ready && system.status.overridden.indexOf("style") >= 0
    // Before there was a style the notification layout decided the look, and
    // it still does for whoever chose one and no style.
    readonly property bool styleDerived: !styleChosen && !!(system.sources.style && system.sources.style.layer === "user")

    function resetStyle() {
        if (styleChosen) system.reset(["style"], "style");
        else tab.statusMessage("Nothing to reset: this is not your change", false);
    }

    readonly property bool launcherChosen: system.ready && system.status.overridden.indexOf("launcher") >= 0

    function resetLauncher() {
        if (launcherChosen) system.reset(["launcher"], "launcher");
        else tab.statusMessage("Nothing to reset: this is not your change", false);
    }

    // R on a number is the number's own key (SettingStepper); what reaches
    // here is R on a choice, which names its field with `sourceKey`.
    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        for (var it = tab.Window.activeFocusItem; it && it !== tab; it = it.parent) {
            const field = it.sourceKey;
            if (field) {
                if (field === "style") tab.resetStyle();
                else if (field === "launcher") tab.resetLauncher();
                else look.reset(field);
                return true;
            }
        }
        tab.statusMessage("Move to a row with the arrows, then R restores its default", false);
        return true;
    }

    Flickable {
        anchors.fill: parent
        contentHeight: col.implicitHeight
        clip: true

        Column {
            id: col
            width: parent.width
            spacing: 12

            Column {
                visible: system.ready
                width: parent.width
                spacing: 6

                SettingHeading {
                    kaiki: tab.kaiki
                    title: "Style"
                    note: tab.styleDerived ? "For every theme · set by your notification layout" : "For every theme"
                    overridden: tab.styleChosen
                    resetLabel: "Defaults"
                    resettable: tab.styleChosen
                    onResetRequested: tab.resetStyle()
                }
                Row {
                    spacing: 14

                    StyleCards {
                        id: styleChoice
                        kaiki: tab.kaiki
                        options: system.ready ? system.status.styles : []
                        value: tab.kaiki.style
                        sourceKey: "style"
                        onPicked: function(id) { system.send({ style: id }, "Saving the style " + words(id), "Saved the style " + words(id)); }
                    }
                    Text {
                        anchors.verticalCenter: parent.verticalCenter
                        width: 220
                        wrapMode: Text.Wrap
                        textFormat: Text.PlainText
                        text: "The Japanese words beside titles, the apps hub, and notifications that follow it"
                        color: tab.kaiki.noteColor
                        font.family: tab.kaiki.fontUI
                        font.pixelSize: 11
                    }
                }
            }

            Column {
                // A kaikid from before this setting has no list of launchers.
                visible: system.ready && !!system.status.launchers
                width: parent.width
                spacing: 6

                SettingHeading {
                    kaiki: tab.kaiki
                    title: "Launcher"
                    note: "What the bar button and SUPER + A open"
                    overridden: tab.launcherChosen
                    resetLabel: "Defaults"
                    resettable: tab.launcherChosen
                    onResetRequested: tab.resetLauncher()
                }
                SettingChoice {
                    width: parent.width
                    kaiki: tab.kaiki
                    options: [{ id: "rofi", label: "Rofi: a list" }, { id: "eyes", label: "Eyes: every application watches you" }]
                    value: system.ready && system.status.values.launcher ? system.status.values.launcher : "rofi"
                    sourceKey: "launcher"
                    onPicked: function(id) { system.send({ launcher: id }, "Saving the launcher", "The launcher is " + (id === "eyes" ? "the eyes" : "rofi")); }
                }
            }

            DesktopLook {
                id: look
                width: parent.width
                kaiki: tab.kaiki
                popupHost: tab
                onStatusMessage: function(msg, isError) { tab.statusMessage(msg, isError); }
            }

            DesktopSystem {
                id: system
                width: parent.width
                kaiki: tab.kaiki
                onStatusMessage: function(msg, isError) { tab.statusMessage(msg, isError); }
            }
        }
    }
}
