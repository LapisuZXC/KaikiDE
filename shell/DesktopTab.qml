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

    function chosen(field) { return system.ready && system.status.overridden.indexOf(field) >= 0; }
    readonly property bool styleChosen: chosen("style")
    readonly property bool launcherChosen: chosen("launcher")
    // Before there was a style the notification layout decided the look, and
    // it still does for whoever chose one and no style.
    readonly property bool styleDerived: !styleChosen && !!(system.sources.style && system.sources.style.layer === "user")

    function resetChoice(field) {
        if (chosen(field)) system.reset([field], field);
        else tab.statusMessage("Nothing to reset: this is not your change", false);
    }

    // R on a number is the number's own key (SettingStepper); what reaches
    // here is R on a choice, which names its field with `sourceKey`.
    function handleKey(event) {
        if (event.key !== Qt.Key_R) return false;
        for (var it = tab.Window.activeFocusItem; it && it !== tab; it = it.parent) {
            const field = it.sourceKey;
            if (field) {
                if (field === "style" || field === "launcher") tab.resetChoice(field);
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
                    onResetRequested: tab.resetChoice("style")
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
                    onResetRequested: tab.resetChoice("launcher")
                }
                SettingChoice {
                    width: parent.width
                    kaiki: tab.kaiki
                    options: [{ id: "rofi", label: "Rofi: a list" }, { id: "eyes", label: "Eyes: every application is an eye" }]
                    value: system.ready && system.status.values.launcher ? system.status.values.launcher : "rofi"
                    sourceKey: "launcher"
                    onPicked: function(id) { system.send({ launcher: id }, "Saving the launcher", "The launcher is " + (id === "eyes" ? "the eyes" : "rofi")); }
                }
                Text {
                    readonly property var files: system.ready && system.status.rofi_in ? system.status.rofi_in : []
                    visible: files.length > 0
                    width: Math.min(parent.width, 780)
                    wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    text: "Still opens rofi: " + files.join(", ") + ". Put kaiki ui launcher in place of its rofi command."
                    color: tab.kaiki.warn
                    font.family: tab.kaiki.fontUI
                    font.pixelSize: 11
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
