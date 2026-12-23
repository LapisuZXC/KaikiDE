import QtQuick

// The per-theme half of the Desktop section: the look of the active theme
// (ui.json). It shows what `v1/theme.ui_status` reports and sends each change
// as a patch of the fields that changed.
Column {
    id: look

    required property var kaiki
    // v1/theme.ui_status; null until the first reply.
    property var status: null
    // Values the user set that kaikid has not confirmed: `queued` waits for
    // the timer, `sent` is in flight. The rows show them at once.
    property var queued: ({})
    property var sent: ({})
    readonly property bool ready: status !== null
    // Where each value comes from, for the section's hint: `sources` of the status.
    readonly property var sources: (status && status.sources) || ({})
    readonly property string themeTag: kaiki.themeShort || kaiki.themeId || "theme"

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
    }

    function value(field) {
        if (queued[field] !== undefined) return queued[field];
        if (sent[field] !== undefined) return sent[field];
        return status ? status.values[field] : undefined;
    }

    // The user's ui.json holds this field for the theme.
    function overridden(field) {
        return ready && status.overridden.indexOf(field) >= 0;
    }

    function changed(field) {
        return ready && value(field) !== status.defaults[field];
    }

    function note(field, unit) {
        return changed(field) ? "theme: " + status.defaults[field] + (unit || "") : "";
    }

    // Steps wait a moment before they are sent: every change re-renders the
    // Hyprland config and reloads it, and holding a key down must not do that
    // once per step.
    function set(field, v) {
        if (!ready || v === value(field)) return;
        var next = Object.assign({}, queued);
        next[field] = v;
        queued = next;
        sendTimer.restart();
    }

    function step(field, delta, size) {
        var lim = status.limits[field];
        var v = Math.round((value(field) + delta * size) * 100) / 100;
        set(field, Math.max(lim.min, Math.min(lim.max, v)));
    }

    function stepCursor(delta) {
        var list = status.cursors || [];
        if (list.length === 0) return;
        var i = list.indexOf(value("cursor"));
        set("cursor", list[(Math.max(i, 0) + delta + list.length) % list.length]);
    }

    function send(patch, doing, done) {
        var themeTag = look.themeTag;
        look.statusMessage(doing + " for " + themeTag + "...", false);
        kaiki.call("v1/theme.ui_set", patch, function(res, err) {
            look.sent = ({});
            if (err) {
                // What the rows showed did not land: show the file again.
                look.statusMessage("Look error: " + err.message, true);
                look.refresh();
                return;
            }
            look.status = res;
            look.statusMessage(done + " for " + themeTag, false);
        });
    }

    function flush() {
        var patch = queued;
        if (Object.keys(patch).length === 0) return;
        queued = ({});
        sent = patch;
        var parts = Object.keys(patch).map(function(k) { return k.replace(/_/g, " ") + " " + patch[k]; });
        send(patch, "Saving " + parts.join(", "), "Saved " + parts.join(", "));
    }

    function reset(field) {
        if (!ready) return;
        var next = Object.assign({}, queued);
        delete next[field];
        queued = next;
        var name = field.replace(/_/g, " ");
        send({ reset: [field] }, "Resetting " + name, "Restored the theme's " + name);
    }

    function resetAll() {
        queued = ({});
        sendTimer.stop();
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

    Timer {
        id: sendTimer
        interval: 350
        onTriggered: look.flush()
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

    SettingRow {
        kaiki: look.kaiki
        visible: look.ready
        label: "Corner radius"
        note: look.note("radius", " px")
        sourceKey: "radius"
        overridden: look.overridden("radius")
        onResetRequested: look.reset("radius")

        SettingStepper {
            kaiki: look.kaiki
            valueText: look.ready ? look.value("radius") + " px" : ""
            canDecrease: look.ready && look.value("radius") > look.status.limits.radius.min
            canIncrease: look.ready && look.value("radius") < look.status.limits.radius.max
            onStepped: function(delta) { look.step("radius", delta, 1); }
        }
    }

    SettingRow {
        kaiki: look.kaiki
        visible: look.ready
        label: "Border width"
        note: look.note("border_width", " px")
        sourceKey: "border_width"
        overridden: look.overridden("border_width")
        onResetRequested: look.reset("border_width")

        SettingStepper {
            kaiki: look.kaiki
            valueText: look.ready ? look.value("border_width") + " px" : ""
            canDecrease: look.ready && look.value("border_width") > look.status.limits.border_width.min
            canIncrease: look.ready && look.value("border_width") < look.status.limits.border_width.max
            onStepped: function(delta) { look.step("border_width", delta, 1); }
        }
    }

    SettingRow {
        kaiki: look.kaiki
        visible: look.ready
        label: "Glow"
        note: look.changed("glow_intensity") ? "theme: " + Math.round(look.status.defaults.glow_intensity * 100) + "%" : ""
        sourceKey: "glow_intensity"
        overridden: look.overridden("glow_intensity")
        onResetRequested: look.reset("glow_intensity")

        SettingStepper {
            kaiki: look.kaiki
            valueText: look.ready ? Math.round(look.value("glow_intensity") * 100) + "%" : ""
            canDecrease: look.ready && look.value("glow_intensity") > look.status.limits.glow_intensity.min
            canIncrease: look.ready && look.value("glow_intensity") < look.status.limits.glow_intensity.max
            onStepped: function(delta) { look.step("glow_intensity", delta, 0.05); }
        }
    }

    SettingRow {
        kaiki: look.kaiki
        visible: look.ready
        label: "Card layout"
        note: look.note("layout")
        sourceKey: "layout"
        overridden: look.overridden("layout")
        onResetRequested: look.reset("layout")

        SettingChoice {
            kaiki: look.kaiki
            options: look.ready ? look.status.layouts : []
            value: look.ready ? look.value("layout") : ""
            onPicked: function(id) { look.set("layout", id); }
        }
    }

    SettingRow {
        kaiki: look.kaiki
        visible: look.ready
        label: "Cursor"
        note: look.note("cursor")
        sourceKey: "cursor"
        overridden: look.overridden("cursor")
        onResetRequested: look.reset("cursor")

        SettingStepper {
            kaiki: look.kaiki
            decreaseLabel: "‹"
            increaseLabel: "›"
            valueWidth: 220
            valueText: look.ready ? look.value("cursor") : ""
            dim: look.ready && look.status.cursors.length < 2
            onStepped: function(delta) { look.stepCursor(delta); }
        }
    }

    SettingRow {
        kaiki: look.kaiki
        visible: look.ready
        label: "Cursor size"
        note: look.note("cursor_size", " px")
        sourceKey: "cursor_size"
        overridden: look.overridden("cursor_size")
        onResetRequested: look.reset("cursor_size")

        SettingStepper {
            kaiki: look.kaiki
            valueText: look.ready ? look.value("cursor_size") + " px" : ""
            canDecrease: look.ready && look.value("cursor_size") > look.status.limits.cursor_size.min
            canIncrease: look.ready && look.value("cursor_size") < look.status.limits.cursor_size.max
            onStepped: function(delta) { look.step("cursor_size", delta, 4); }
        }
    }
}
