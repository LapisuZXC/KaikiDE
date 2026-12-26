import QtQuick
import QtQuick.Layouts

// The page of one plugin in the Parts section: its switch, the settings its
// manifest declares, and what it runs. The rows are drawn from data; nothing of
// the plugin is loaded into the shell.
Item {
    id: page

    required property var kaiki
    // An entry of v1/plugins.list, or null.
    property var plugin: null
    // A text row has the keyboard.
    property bool typing: false
    readonly property alias backButton: back

    signal closed()
    signal panelRequested()
    signal turned(bool on)
    // Values to change; null goes back to the default.
    signal changed(var values)

    readonly property var rows: plugin ? plugin.settings || [] : []
    // The rows are rebuilt when there are others, not when a value changes: the
    // keyboard stays on the row it is on.
    readonly property string keys: rows.map(function(r) { return r.key; }).join(" ")

    function rowOf(key) {
        return rows.filter(function(r) { return r.key === key; })[0] || null;
    }
    function isChanged(key) {
        return !!plugin && (plugin.changed || []).indexOf(key) >= 0;
    }
    function send(key, value) {
        var values = {};
        values[key] = value;
        page.changed(values);
    }

    ColumnLayout {
        anchors.fill: parent
        spacing: 8

        Text {
            Layout.fillWidth: true
            leftPadding: 2
            textFormat: Text.PlainText
            text: page.plugin ? page.plugin.title || page.plugin.name : ""
            color: page.kaiki.fg0
            font.family: page.kaiki.fontUI
            font.pixelSize: 14
            font.bold: true
            elide: Text.ElideRight
        }
        Text {
            visible: text !== ""
            Layout.fillWidth: true
            leftPadding: 2
            textFormat: Text.PlainText
            text: !page.plugin ? "" : page.plugin.error ? "It cannot be loaded: " + page.plugin.error : page.plugin.description || ""
            color: page.plugin && page.plugin.error ? page.kaiki.err : page.kaiki.fg1
            font.family: page.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: Text.Wrap
        }

        Flickable {
            id: pane
            Layout.fillWidth: true
            Layout.fillHeight: true
            contentHeight: list.implicitHeight
            clip: true

            ColumnLayout {
                id: list
                width: pane.width
                spacing: 6

                SettingToggle {
                    kaiki: page.kaiki
                    title: "Use this plugin"
                    note: "its bar cells and keybinds"
                    checked: !!page.plugin && page.plugin.state === "enabled"
                    onToggled: function(on) { page.turned(on); }
                }

                SettingHeading {
                    visible: page.rows.length > 0
                    Layout.topMargin: 6
                    kaiki: page.kaiki
                    title: "Settings"
                    note: page.plugin && page.plugin.settings_error ? page.plugin.settings_error : ""
                    warn: note !== ""
                    resetLabel: "Defaults"
                    resettable: !!page.plugin && ((page.plugin.changed || []).length > 0 || !!page.plugin.settings_error)
                    onResetRequested: {
                        var values = {};
                        page.rows.forEach(function(r) { values[r.key] = null; });
                        page.changed(values);
                    }
                }

                Repeater {
                    model: page.keys === "" ? [] : page.keys.split(" ")
                    delegate: Loader {
                        id: place
                        required property string modelData
                        readonly property var row: page.rowOf(modelData) || ({})
                        readonly property var value: page.plugin && page.plugin.values ? page.plugin.values[modelData] : undefined
                        readonly property bool own: page.isChanged(modelData)

                        Layout.fillWidth: true
                        // As wide as the rows of every section; only the
                        // buttons of a choice take the whole pane.
                        Layout.maximumWidth: row.type === "choice" ? pane.width : 520
                        sourceComponent: ({ "switch": switchRow, choice: choiceRow, number: numberRow, text: textRow })[row.type] || null

                        Component {
                            id: switchRow
                            SettingToggle {
                                kaiki: page.kaiki
                                title: place.row.title || ""
                                note: place.row.note || ""
                                sourceKey: place.modelData
                                overridden: place.own
                                checked: place.value === true
                                onToggled: function(on) { page.send(place.modelData, on); }
                            }
                        }
                        Component {
                            id: numberRow
                            SettingStepper {
                                kaiki: page.kaiki
                                title: place.row.title || ""
                                note: place.row.note || ""
                                sourceKey: place.modelData
                                overridden: place.own
                                value: place.value === undefined ? 0 : place.value
                                from: place.row.min || 0
                                to: place.row.max || 0
                                step: place.row.step || 1
                                bigStep: 5 * step
                                suffix: place.row.unit ? " " + place.row.unit : ""
                                defaultValue: place.row.default === undefined ? from - 1 : place.row.default
                                onMoved: function(v) { page.send(place.modelData, v); }
                                onResetRequested: page.send(place.modelData, null)
                            }
                        }
                        Component {
                            id: textRow
                            SettingText {
                                kaiki: page.kaiki
                                title: place.row.title || ""
                                note: place.row.note || ""
                                sourceKey: place.modelData
                                overridden: place.own
                                value: place.value === undefined ? "" : place.value
                                onTypingChanged: page.typing = typing
                                onEdited: function(text) { page.send(place.modelData, text); }
                            }
                        }
                        Component {
                            id: choiceRow
                            Column {
                                spacing: 4
                                SettingHeading {
                                    sub: true
                                    kaiki: page.kaiki
                                    title: place.row.title || ""
                                    note: place.row.note || ""
                                    overridden: place.own
                                }
                                SettingChoice {
                                    width: parent.width
                                    kaiki: page.kaiki
                                    options: (place.row.options || []).map(function(o) { return { id: o.value, label: o.title }; })
                                    value: place.value === undefined ? "" : place.value
                                    sourceKey: place.modelData
                                    onPicked: function(id) { page.send(place.modelData, id); }
                                }
                            }
                        }
                    }
                }

                SettingHeading {
                    visible: programs.text !== ""
                    Layout.topMargin: 6
                    kaiki: page.kaiki
                    title: "What it runs"
                    note: "as you, with no sandbox"
                }
                Text {
                    id: programs
                    visible: text !== ""
                    Layout.fillWidth: true
                    leftPadding: 2
                    textFormat: Text.PlainText
                    text: page.plugin ? (page.plugin.programs || []).join("\n") : ""
                    color: page.kaiki.noteColor
                    font.family: page.kaiki.fontUI
                    font.pixelSize: 11
                    lineHeight: 1.3
                    wrapMode: Text.Wrap
                }
            }
        }

        Row {
            spacing: 8
            SettingButton {
                id: back
                kaiki: page.kaiki
                label: "Back"
                onClicked: page.closed()
            }
            SettingButton {
                visible: !!page.plugin && !!page.plugin.panel && page.plugin.state === "enabled"
                kaiki: page.kaiki
                label: "Open its panel"
                onClicked: page.panelRequested()
            }
        }
    }
}
