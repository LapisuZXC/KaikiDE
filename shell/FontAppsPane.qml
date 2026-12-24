import QtQuick
import QtQuick.Layouts

// The Fonts section's page for apps that do not take the theme's font by
// themselves: font_apps and two switches of targets.json, through
// v1/theme.font_apps and v1/theme.font_apps_set.
Item {
    id: pane

    required property var kaiki
    // The name field has the keyboard.
    readonly property bool typing: nameInput.activeFocus

    // The last reply of kaikid; null until the first.
    property var st: null
    readonly property var apps: st ? st.apps : []
    readonly property var open: st ? st.open : []
    readonly property string fileError: st && st.file_error ? st.file_error : ""

    signal statusMessage(string msg, bool isError)

    function load() {
        kaiki.call("v1/theme.font_apps", {}, function(res, err) {
            if (err) pane.statusMessage("Fonts in other apps: " + err.message, true);
            else pane.st = res;
        });
    }

    // On an error the file is read again: it may hold the change even so.
    function send(patch, done) {
        pane.statusMessage("Saving...", false);
        kaiki.call("v1/theme.font_apps_set", patch, function(res, err) {
            if (err) {
                pane.statusMessage(err.message, true);
                pane.load();
                return;
            }
            pane.st = res;
            pane.statusMessage(done, false);
        });
    }

    function add(program) {
        var name = program.trim();
        if (name === "") return;
        if (apps.some(function(a) { return a.program === name; })) {
            pane.statusMessage(name + " is on the list already", false);
            return;
        }
        nameInput.text = "";
        send({ add: name }, "Added " + name + ". Restart it to see the theme's font");
    }

    function appNote(app) {
        if (app.error) return app.error;
        var extra = (app.ui || []).concat(app.mono || []);
        return extra.length > 0 ? "Also in place of " + extra.join(", ") : "";
    }

    function openNote(program) {
        var windows = program.windows.join(", ");
        // One rule for the program reaches all of them.
        if (/^electron\d*$/.test(program.program)) return "All Electron apps: " + windows;
        return windows.toLowerCase() === program.program.toLowerCase() ? "" : windows;
    }

    function focusName() { nameInput.forceActiveFocus(); }

    // A focus scope hands the keyboard to the child that had it, so the field
    // lets go first.
    function leaveName() {
        nameInput.focus = false;
        nameBox.forceActiveFocus();
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 8

        SettingHeading {
            wide: true
            kaiki: pane.kaiki
            title: "Other apps"
            note: "For every theme"
        }

        Text {
            Layout.fillWidth: true
            wrapMode: Text.Wrap
            textFormat: Text.PlainText
            text: pane.fileError !== ""
                ? "targets.json is not in effect and is not changed here until it is repaired: " + pane.fileError
                : "For apps that name a font of their own choice. Restart an app to see a new font in it. An app that brings its font with it does not change, and in browsers and document viewers the pages would get the wrong font."
            color: pane.fileError !== "" ? pane.kaiki.err : pane.kaiki.noteColor
            font.family: pane.kaiki.fontUI
            font.pixelSize: 11
        }

        RowLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 10
            enabled: pane.st !== null && pane.fileError === ""
            opacity: enabled ? 1 : 0.55

            ColumnLayout {
                Layout.fillWidth: true
                Layout.preferredWidth: 1
                Layout.fillHeight: true
                spacing: 6

                Text {
                    textFormat: Text.PlainText
                    text: "With the theme's font · " + pane.apps.length
                    color: pane.kaiki.fg1
                    font.family: pane.kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: true
                }

                SettingList {
                    id: appList
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    kaiki: pane.kaiki
                    model: pane.apps
                    spacing: 4
                    emptyText: "No programs yet: pick one at the right"
                    onActivated: function(row) { pane.statusMessage("Delete takes " + row.program + " off the list", false); }
                    onRemoveAsked: function(row) { pane.statusMessage("Press Delete or ✕ again to take " + row.program + " off the list", true); }
                    onRemoveRequested: function(row) { pane.send({ remove: row.program }, "Removed " + row.program + ". Restart it to see its own font"); }
                    delegate: FontAppRow {
                        id: appRow
                        required property int index
                        kaiki: pane.kaiki
                        note: pane.appNote(modelData)
                        warn: !!modelData.error
                        action: "✕"
                        removes: true
                        onActionClicked: appList.askRemove(appRow.index, appRow.modelData)
                    }
                }
            }

            ColumnLayout {
                Layout.fillWidth: true
                Layout.preferredWidth: 1
                Layout.fillHeight: true
                spacing: 6

                Text {
                    text: "Open now"
                    color: pane.kaiki.fg1
                    font.family: pane.kaiki.fontUI
                    font.pixelSize: 11
                    font.bold: true
                }

                SettingList {
                    Layout.fillWidth: true
                    Layout.fillHeight: true
                    kaiki: pane.kaiki
                    model: pane.open
                    spacing: 4
                    emptyText: "No other open programs"
                    onActivated: function(row) { pane.add(row.program); }
                    delegate: FontAppRow {
                        kaiki: pane.kaiki
                        note: pane.openNote(modelData)
                        onClicked: pane.add(modelData.program)
                        onActionClicked: pane.add(modelData.program)
                    }
                }

                RowLayout {
                    Layout.fillWidth: true
                    spacing: 6

                    // As the search field of the theme's page: the arrows land
                    // on the box, and only Enter or a click start the typing.
                    FocusScope {
                        id: nameBox
                        property bool settingFocusable: true
                        Layout.fillWidth: true
                        implicitHeight: 28
                        onActiveFocusChanged: if (!activeFocus) nameInput.focus = false
                        Keys.onPressed: function(event) {
                            if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                                pane.focusName();
                                event.accepted = true;
                            }
                        }

                        Rectangle {
                            anchors.fill: parent
                            radius: pane.kaiki.corner(6)
                            color: pane.kaiki.bg0
                            border.width: 1
                            border.color: nameBox.activeFocus ? pane.kaiki.accent1 : pane.kaiki.borderIn
                        }

                        TextInput {
                            id: nameInput
                            anchors.fill: parent
                            anchors.margins: 6
                            color: pane.kaiki.fg0
                            font.family: pane.kaiki.fontUI
                            font.pixelSize: 11
                            clip: true
                            Keys.onShortcutOverride: function(event) {
                                event.accepted = event.key === Qt.Key_Escape;
                            }
                            Keys.onEscapePressed: pane.leaveName()
                            Keys.onReturnPressed: pane.add(text)
                            Keys.onEnterPressed: pane.add(text)

                            Text {
                                anchors.fill: parent
                                text: "Or a program's file name..."
                                color: pane.kaiki.noteColor
                                font: parent.font
                                elide: Text.ElideRight
                                visible: parent.text === "" && !parent.activeFocus
                            }
                        }
                    }

                    SettingButton {
                        kaiki: pane.kaiki
                        label: "Add"
                        implicitHeight: 28
                        radius: pane.kaiki.corner(6)
                        dim: nameInput.text.trim() === ""
                        onClicked: pane.add(nameInput.text)
                    }
                }
            }
        }

        SettingToggle {
            kaiki: pane.kaiki
            enabled: pane.st !== null && pane.fileError === ""
            title: "LearnHarness"
            note: pane.st && !pane.st.learnharness.available ? "not installed" : "a plugin that follows the font"
            checked: !!pane.st && pane.st.learnharness.on
            dim: !enabled || !pane.st.learnharness.available
            onToggled: function(on) {
                pane.send({ learnharness: on }, on
                    ? "Now enable Kaiki font among LearnHarness's community plugins"
                    : "The plugin is not updated any more; turn it off in LearnHarness");
            }
        }

        SettingToggle {
            kaiki: pane.kaiki
            enabled: pane.st !== null && pane.fileError === ""
            title: "Restart Telegram"
            note: pane.st && !pane.st.telegram_restart.available ? "not installed" : "for a new font; ends a call or an upload"
            checked: !!pane.st && pane.st.telegram_restart.on
            dim: !enabled || !pane.st.telegram_restart.available
            onToggled: function(on) {
                pane.send({ telegram_restart: on }, on
                    ? "Telegram restarts when the font changes; pick the system font in its settings"
                    : "Telegram is left running when the font changes");
            }
        }
    }
}
