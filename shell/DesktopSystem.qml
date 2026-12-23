import QtQuick

// The half of the Desktop section that belongs to no theme (desktop.json):
// when the idle session locks, blanks and suspends, and the on-screen display
// of the volume and brightness keys. It shows `v1/desktop.status`, which the
// client keeps, and sends each change as a patch of the fields that changed.
Column {
    id: sys

    required property var kaiki
    readonly property var status: kaiki.desktopStatus
    // Values the user set that kaikid has not confirmed, by field name
    // ("idle.lock"): `queued` waits for the timer, `sent` is in flight.
    property var queued: ({})
    property var sent: ({})
    readonly property bool ready: status !== null
    // A hypridle.conf or template the user wrote decides the idle times:
    // the rows show KaikiDE's values but cannot change what hypridle does.
    readonly property string managedBy: ready && status.hypridle.managed_by ? status.hypridle.managed_by : ""

    // Where each value comes from, for the section's hint: `sources` of the status.
    readonly property var sources: (status && status.sources) || ({})

    signal statusMessage(string msg, bool isError)

    spacing: 8

    function pick(obj, field) {
        var parts = field.split(".");
        return obj[parts[0]][parts[1]];
    }

    function value(field) {
        if (queued[field] !== undefined) return queued[field];
        if (sent[field] !== undefined) return sent[field];
        return status ? pick(status.values, field) : 0;
    }

    // desktop.json holds this field, and its value is the one in force: an
    // idle time the user's own hypridle.conf decides carries no mark.
    function overridden(field) {
        return ready && status.overridden.indexOf(field) >= 0 && !(isIdle(field) && managedBy !== "");
    }

    function changed(field) {
        return ready && value(field) !== pick(status.defaults, field);
    }

    function isIdle(field) {
        return field.indexOf("idle.") === 0;
    }

    function idleText(sec) {
        if (sec === 0) return "never";
        if (sec < 60) return sec + " s";
        return Math.floor(sec / 60) + " min" + (sec % 60 ? " " + (sec % 60) + " s" : "");
    }

    function show(field, v) {
        if (isIdle(field)) return idleText(v);
        return field === "osd.timeout_ms" ? (v / 1000).toFixed(1) + " s" : v + "%";
    }

    function note(field) {
        if (isIdle(field) && managedBy !== "") return "not applied";
        return changed(field) ? "default: " + show(field, pick(status.defaults, field)) : "";
    }

    function name(field) {
        return field.replace(".", " ").replace(/_/g, " ");
    }

    // The user's file opens in their editor. kaikid starts it, for the id
    // under which the file is listed (v1/config.open takes an id, never a
    // path): opening the path from here would hand a .conf to whatever
    // xdg-open maps it to.
    function openManaged() {
        var id = ready ? status.hypridle.open_id : "";
        if (!id) {
            sys.statusMessage("Open " + managedBy + " in your editor", true);
            return;
        }
        kaiki.call("v1/config.open", { id: id }, function(res, err) {
            if (err) {
                sys.statusMessage(err.message, true);
                return;
            }
            sys.statusMessage("Opened " + id + " with " + res.opens_with, false);
        });
    }

    function refuseManaged() {
        sys.statusMessage("The idle times are managed by your " + managedBy + ": open it to change them", true);
    }

    // Steps wait a moment before they are sent: an idle change rewrites
    // hypridle.conf and restarts hypridle, and holding a key down must not do
    // that once per step.
    function set(field, v) {
        if (!ready || v === value(field)) return;
        var next = Object.assign({}, queued);
        next[field] = v;
        queued = next;
        sendTimer.restart();
    }

    function step(field, delta, size, lim) {
        set(field, Math.max(lim.min, Math.min(lim.max, value(field) + delta * size)));
    }

    // Short times move in half minutes, long ones in bigger steps, so both
    // "lock after 90 s" and "suspend after 2 h" are a few presses away.
    function idleStep(sec) {
        if (sec < 600) return 30;
        if (sec < 3600) return 60;
        return sec < 10800 ? 300 : 1800;
    }

    // "never" sits below the shortest time. Stepping up from it returns to
    // the default, not to the shortest time: nobody wants a suspend after 30
    // seconds by pressing + once.
    function stepIdle(field, delta) {
        if (managedBy !== "") { refuseManaged(); return; }
        var lim = status.limits.idle;
        var v = value(field);
        if (v === 0) {
            if (delta > 0) set(field, pick(status.defaults, field));
            return;
        }
        var next = delta > 0 ? v + idleStep(v) : v - idleStep(v - 1);
        set(field, next < lim.min ? 0 : Math.min(lim.max, next));
    }

    function send(params, doing, done) {
        sys.statusMessage(doing + "...", false);
        kaiki.call("v1/desktop.set", params, function(res, err) {
            sys.sent = ({});
            if (err) {
                // What the rows showed did not land: show the file again.
                sys.statusMessage("Desktop error: " + err.message, true);
                sys.kaiki.refreshDesktop();
                return;
            }
            sys.kaiki.desktopStatus = res;
            var kept = res.hypridle.backup ? " · your edited hypridle.conf is kept as " + res.hypridle.backup : "";
            sys.statusMessage(done + kept, false);
        });
    }

    function flush() {
        var fields = Object.keys(queued);
        if (fields.length === 0) return;
        var patch = {};
        var parts = [];
        for (var i = 0; i < fields.length; i++) {
            var p = fields[i].split(".");
            if (!patch[p[0]]) patch[p[0]] = {};
            patch[p[0]][p[1]] = queued[fields[i]];
            parts.push(name(fields[i]) + " " + show(fields[i], queued[fields[i]]));
        }
        sent = queued;
        queued = ({});
        send(patch, "Saving " + parts.join(", "), "Saved " + parts.join(", "));
    }

    function reset(fields, what) {
        if (!ready) return;
        if (managedBy !== "" && fields.some(isIdle)) { refuseManaged(); return; }
        var next = Object.assign({}, queued);
        for (var i = 0; i < fields.length; i++) delete next[fields[i]];
        queued = next;
        send({ reset: fields }, "Resetting " + what, "Restored the default " + what);
    }

    function anyChanged(prefix) {
        return ready && status.overridden.some(function(f) { return f.indexOf(prefix) === 0; });
    }

    onVisibleChanged: if (visible) kaiki.refreshDesktop()
    Component.onCompleted: if (visible) kaiki.refreshDesktop()

    Timer {
        id: sendTimer
        interval: 350
        onTriggered: sys.flush()
    }

    Row {
        spacing: 12

        SettingHeading {
            anchors.verticalCenter: parent.verticalCenter
            kaiki: sys.kaiki
            title: "When idle"
            note: "saved in desktop.json, applied through hypridle"
        }
        SettingButton {
            kaiki: sys.kaiki
            label: "Defaults"
            textColor: sys.kaiki.accent1
            dim: sys.managedBy !== "" || !sys.anyChanged("idle.")
            onClicked: sys.reset(["idle.lock", "idle.dpms", "idle.suspend"], "idle times")
        }
    }

    Text {
        visible: sys.kaiki.connected && sys.ready && !!sys.status.file_error
        width: sys.width
        wrapMode: Text.Wrap
        text: sys.ready && sys.status.file_error ? "Not in effect, the defaults are used: " + sys.status.file_error : ""
        color: sys.kaiki.err
        font.family: sys.kaiki.fontUI
        font.pixelSize: 11
    }

    Row {
        visible: sys.managedBy !== ""
        spacing: 12

        Text {
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, sys.width - openButton.width - 12)
            elide: Text.ElideMiddle
            text: "Managed by your " + sys.managedBy + ". KaikiDE does not change it."
            color: sys.kaiki.warn
            font.family: sys.kaiki.fontUI
            font.pixelSize: 11
        }
        SettingButton {
            id: openButton
            kaiki: sys.kaiki
            label: "Open"
            onClicked: sys.openManaged()
        }
    }

    Repeater {
        model: [
            { field: "idle.lock", label: "Lock" },
            { field: "idle.dpms", label: "Screen off" },
            { field: "idle.suspend", label: "Suspend" }
        ]

        SettingRow {
            required property var modelData

            kaiki: sys.kaiki
            visible: sys.ready
            label: modelData.label
            note: sys.ready ? sys.note(modelData.field) : ""
            sourceKey: modelData.field
            overridden: sys.overridden(modelData.field)
            onResetRequested: sys.reset([modelData.field], sys.name(modelData.field))

            SettingStepper {
                kaiki: sys.kaiki
                valueWidth: 110
                dim: sys.managedBy !== ""
                valueText: sys.ready ? sys.idleText(sys.value(modelData.field)) : ""
                canDecrease: sys.ready && sys.value(modelData.field) > 0
                canIncrease: sys.ready && sys.value(modelData.field) < sys.status.limits.idle.max
                onStepped: function(delta) { sys.stepIdle(modelData.field, delta); }
            }
        }
    }

    Item { width: 1; height: 6 }

    Row {
        spacing: 12

        SettingHeading {
            anchors.verticalCenter: parent.verticalCenter
            kaiki: sys.kaiki
            title: "Volume and brightness keys"
            note: "saved in desktop.json"
        }
        SettingButton {
            kaiki: sys.kaiki
            label: "Defaults"
            textColor: sys.kaiki.accent1
            dim: !sys.anyChanged("osd.")
            onClicked: sys.reset(["osd.volume_step", "osd.brightness_step", "osd.timeout_ms"], "key steps")
        }
    }

    Repeater {
        model: [
            { field: "osd.volume_step", label: "Volume step", size: 1, limit: "step" },
            { field: "osd.brightness_step", label: "Brightness step", size: 1, limit: "step" },
            { field: "osd.timeout_ms", label: "Display stays", size: 100, limit: "timeout_ms" }
        ]

        SettingRow {
            required property var modelData
            readonly property var lim: sys.ready ? sys.status.limits[modelData.limit] : ({ min: 0, max: 0 })

            kaiki: sys.kaiki
            visible: sys.ready
            label: modelData.label
            note: sys.ready ? sys.note(modelData.field) : ""
            sourceKey: modelData.field
            overridden: sys.overridden(modelData.field)
            onResetRequested: sys.reset([modelData.field], sys.name(modelData.field))

            SettingStepper {
                kaiki: sys.kaiki
                valueText: sys.ready ? sys.show(modelData.field, sys.value(modelData.field)) : ""
                canDecrease: sys.ready && sys.value(modelData.field) > lim.min
                canIncrease: sys.ready && sys.value(modelData.field) < lim.max
                onStepped: function(delta) { sys.step(modelData.field, delta, modelData.size, lim); }
            }
        }
    }
}
