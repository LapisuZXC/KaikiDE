import QtQuick

// What the panel of a plugin gets as `kaiki`: the look of the theme, the
// plugin's own settings and kaikid. docs/plugins.md lists it, and a plugin
// relies on these names: the rest of KaikiClient is the shell's own.
QtObject {
    id: api

    required property var client
    required property var request

    readonly property string pluginDir: request.dir || ""
    // Every setting of the manifest with its value, as the programs get it.
    property var settings: ({})

    readonly property color bg0: client.bg0
    readonly property color bg1: client.bg1
    readonly property color bg2: client.bg2
    readonly property color borderIn: client.borderIn
    readonly property color fg0: client.fg0
    readonly property color fg1: client.fg1
    readonly property color noteColor: client.noteColor
    readonly property color accent1: client.accent1
    readonly property color accent1Fg: client.accent1Fg
    readonly property color accent2: client.accent2
    readonly property color ok: client.ok
    readonly property color warn: client.warn
    readonly property color err: client.err
    readonly property string fontUI: client.fontUI
    readonly property string fontMono: client.fontMono
    readonly property string fontCJK: client.fontCJK
    readonly property bool connected: client.connected

    signal closeRequested()

    // The theme's corner radius, up to max.
    function corner(max) { return client.corner(max); }
    // A duration under the user's animation settings; 0 with animations off.
    function ms(base) { return client.ms(base); }
    // The key of a letter in any keyboard layout, as Qt.Key_J.
    function shortcutKey(event) { return client.shortcutKey(event); }
    // A call to kaikid; cb gets (result, error).
    function call(method, params, cb) { return client.call(method, params, cb); }
    function close() { closeRequested(); }
}
