import QtQuick

// The per-theme half of the Desktop section: the look of the active theme
// (ui.json). It shows what `v1/theme.ui_status` reports and sends each change
// as a patch of the one field that changed.
Column {
    id: look

    required property var kaiki
    // v1/theme.ui_status; null until the first reply.
    property var status: null
    readonly property bool ready: status !== null
    // Where each value comes from, for the section's hint: `sources` of the status.
    readonly property var sources: (status && status.sources) || ({})
    readonly property string themeTag: kaiki.themeShort || kaiki.themeId || "theme"
    // The item the cursor list opens over: the section, above the pane that scrolls.
    required property Item popupHost
    // v1/theme.cursors by theme name: the PNGs kaikid renders of each
    // installed cursor theme. Null until the first reply.
    property var cursorPreviews: null
    readonly property bool pickerOpen: cursorPicker.open

    signal statusMessage(string msg, bool isError)

    spacing: 8

    function refresh() {
        kaiki.call("v1/theme.ui_status", null, function(res, err) {
            if (err) {
                look.statusMessage("Look error: " + err.message, true);
                return;
            }
            look.status = res;
        });
        // A theme installed since shows with its pictures; what is already
        // rendered costs kaikid a look at the files.
        kaiki.call("v1/theme.cursors", null, function(res, err) {
            if (!look) return;
            if (err) {
                // The list still works by name.
                look.statusMessage("Cursor previews: " + err.message, true);
                return;
            }
            var byName = {};
            res.cursors.forEach(function(c) { byName[c.name] = c; });
            look.cursorPreviews = byName;
        });
    }

    // A path as a URL an Image loads: a theme's name may hold a space or a "#".
    function fileUrl(path) {
        return "file://" + path.split("/").map(encodeURIComponent).join("/");
    }

    function value(field) {
        return status ? status.values[field] : undefined;
    }

    // The user's ui.json holds this field for the theme.
    function overridden(field) {
        return ready && status.overridden.indexOf(field) >= 0;
    }

    function send(patch, doing, done) {
        var themeTag = look.themeTag;
        look.statusMessage(doing + " for " + themeTag + "...", false);
        kaiki.call("v1/theme.ui_set", patch, function(res, err) {
            // The hub closed while a number's last step was on its way.
            if (!look) return;
            if (err) {
                // The change did not land: show the file again.
                look.statusMessage("Look error: " + err.message, true);
                look.refresh();
                return;
            }
            look.status = res;
            look.statusMessage(done + " for " + themeTag, false);
        });
    }

    // One field per call. A number comes here once its stepping pauses
    // (SettingStepper): every change re-renders the Hyprland config and
    // reloads it, and holding a key down must not do that once per step.
    function set(field, v) {
        if (!ready || v === value(field)) return;
        var patch = {};
        patch[field] = v;
        var what = field.replace(/_/g, " ") + " " + v;
        send(patch, "Saving " + what, "Saved " + what);
    }

    function reset(field) {
        if (!ready) return;
        var name = field.replace(/_/g, " ");
        send({ reset: [field] }, "Resetting " + name, "Restored the theme's " + name);
    }

    function resetAll() {
        send({ reset_theme: true }, "Resetting the look", "Restored the theme's own look");
    }

    onVisibleChanged: if (visible) refresh()
    Component.onCompleted: if (visible) refresh()

    Connections {
        target: look.kaiki
        // A theme switch, `kaiki theme ui set` from a terminal, another hub.
        function onEventReceived(topic, eventType, data) {
            if (topic === "theme" && look.visible) look.refresh();
        }
        function onConnectedChanged() {
            if (look.kaiki.connected && look.visible) look.refresh();
        }
    }

    Row {
        spacing: 12

        SettingHeading {
            anchors.verticalCenter: parent.verticalCenter
            kaiki: look.kaiki
            title: "Look of " + look.themeTag
            note: "saved per theme in ui.json"
        }
        SettingButton {
            kaiki: look.kaiki
            label: "Theme Default"
            textColor: look.kaiki.accent1
            dim: !look.ready || look.status.overridden.length === 0
            onClicked: look.resetAll()
        }
    }

    Text {
        visible: !look.kaiki.connected || !look.ready
        text: look.kaiki.connected ? "Reading the settings..." : "kaikid is not running: the settings cannot be read or changed."
        color: look.kaiki.connected ? look.kaiki.muted : look.kaiki.warn
        font.family: look.kaiki.fontUI
        font.pixelSize: 11
    }

    Text {
        visible: look.ready && !!look.status.file_error
        width: look.width
        wrapMode: Text.Wrap
        text: look.ready && look.status.file_error ? "Not in effect, the theme's own look is used: " + look.status.file_error : ""
        color: look.kaiki.err
        font.family: look.kaiki.fontUI
        font.pixelSize: 11
    }

    SettingStepper {
        kaiki: look.kaiki
        visible: look.ready
        title: "Corner radius"
        sourceKey: "radius"
        overridden: look.overridden("radius")
        value: look.ready ? look.value("radius") : 0
        from: look.ready ? look.status.limits.radius.min : 0
        to: look.ready ? look.status.limits.radius.max : 0
        suffix: " px"
        defaultValue: look.ready ? look.status.defaults.radius : from - 1
        onMoved: function(v) { look.set("radius", v); }
        onResetRequested: look.reset("radius")
    }

    SettingStepper {
        kaiki: look.kaiki
        visible: look.ready
        title: "Border width"
        sourceKey: "border_width"
        overridden: look.overridden("border_width")
        value: look.ready ? look.value("border_width") : 0
        from: look.ready ? look.status.limits.border_width.min : 0
        to: look.ready ? look.status.limits.border_width.max : 0
        bigStep: 2
        suffix: " px"
        defaultValue: look.ready ? look.status.defaults.border_width : from - 1
        onMoved: function(v) { look.set("border_width", v); }
        onResetRequested: look.reset("border_width")
    }

    SettingStepper {
        kaiki: look.kaiki
        visible: look.ready
        title: "Glow"
        sourceKey: "glow_intensity"
        overridden: look.overridden("glow_intensity")
        // The file holds a share of one; the row counts in percent.
        value: look.ready ? Math.round(look.value("glow_intensity") * 100) : 0
        from: look.ready ? Math.round(look.status.limits.glow_intensity.min * 100) : 0
        to: look.ready ? Math.round(look.status.limits.glow_intensity.max * 100) : 0
        step: 5
        bigStep: 20
        suffix: "%"
        defaultValue: look.ready ? Math.round(look.status.defaults.glow_intensity * 100) : from - 1
        onMoved: function(v) { look.set("glow_intensity", v / 100); }
        onResetRequested: look.reset("glow_intensity")
    }

    SettingChoice {
        kaiki: look.kaiki
        visible: look.ready
        caption: "Card layout"
        options: look.ready ? look.status.layouts : []
        value: look.ready ? look.value("layout") : ""
        sourceKey: "layout"
        overridden: look.overridden("layout")
        onPicked: function(id) { look.set("layout", id); }
    }

    SettingDropdown {
        id: cursorPicker
        kaiki: look.kaiki
        popupHost: look.popupHost
        visible: look.ready
        title: "Cursor"
        sourceKey: "cursor"
        overridden: look.overridden("cursor")
        // The names are the status's: the installed themes and the one in
        // use, which may not be installed. The pictures are found by name.
        options: (look.ready ? look.status.cursors : []).map(function(name) {
            var preview = look.cursorPreviews ? look.cursorPreviews[name] : null;
            return {
                id: name,
                label: name,
                images: preview ? preview.shapes.map(function(shape) { return look.fileUrl(shape.path); }) : [],
                note: look.cursorPreviews && !preview ? "not installed" : ""
            };
        })
        value: look.ready ? look.value("cursor") : ""
        defaultValue: look.ready ? look.status.defaults.cursor : ""
        enabled: options.length > 0
        onPicked: function(name) { look.set("cursor", name); }
    }

    SettingStepper {
        kaiki: look.kaiki
        visible: look.ready
        title: "Cursor size"
        sourceKey: "cursor_size"
        overridden: look.overridden("cursor_size")
        value: look.ready ? look.value("cursor_size") : 0
        from: look.ready ? look.status.limits.cursor_size.min : 0
        to: look.ready ? look.status.limits.cursor_size.max : 0
        step: 4
        bigStep: 8
        suffix: " px"
        defaultValue: look.ready ? look.status.defaults.cursor_size : from - 1
        onMoved: function(v) { look.set("cursor_size", v); }
        onResetRequested: look.reset("cursor_size")
    }
}
