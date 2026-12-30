import QtQuick

// The half of the Desktop section that belongs to no theme (desktop.json):
// when the idle session locks, blanks and suspends, and the on-screen display
// of the volume and brightness keys. It shows `v1/desktop.status`, which the
// client keeps, and sends each change as a patch of the one field that changed.
Column {
    id: sys

    required property var kaiki
    readonly property var status: kaiki.desktopStatus
    readonly property bool ready: status !== null
    // A hypridle.conf or template the user wrote decides the idle times:
    // the rows show KaikiDE's values but cannot change what hypridle does.
    readonly property string managedBy: ready && status.hypridle.managed_by ? status.hypridle.managed_by : ""

    // Where each value comes from, for the section's hint: `sources` of the status.
    readonly property var sources: (status && status.sources) || ({})

    signal statusMessage(string msg, bool isError)

    spacing: 6

    function pick(obj, field) {
        var parts = field.split(".");
        return obj[parts[0]][parts[1]];
    }

    function value(field) {
        return status ? pick(status.values, field) : 0;
    }

    // desktop.json holds this field, and its value is the one in force: an
    // idle time the user's own hypridle.conf decides carries no mark.
    function overridden(field) {
        return ready && status.overridden.indexOf(field) >= 0 && !(isIdle(field) && managedBy !== "");
    }

    // A kaikid from before this setting always shows the level.
    readonly property bool knowsShow: ready && status.values.osd.show !== undefined
    readonly property bool showsLevel: !knowsShow || status.values.osd.show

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
        if (field === "osd.show") return v ? "on" : "off";
        return field === "osd.timeout_ms" ? (v / 1000).toFixed(1) + " s" : v + "%";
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

    // Short times move in half minutes, long ones in bigger steps, so both
    // "lock after 90 s" and "suspend after 2 h" are a few presses away.
    function idleStep(sec) {
        if (sec < 600) return 30;
        if (sec < 3600) return 60;
        return sec < 10800 ? 300 : 1800;
    }

    // The idle times a row steps through, by their place in this list:
    // "never" (0) sits below the shortest time.
    readonly property var idleStops: {
        var stops = [0];
        if (!ready) return stops;
        var lim = status.limits.idle;
        for (var v = lim.min; v < lim.max; v += idleStep(v)) stops.push(v);
        stops.push(lim.max);
        return stops;
    }

    // The place of a time in `idleStops`; a time between two stops (set from
    // a terminal) takes the place of the next one.
    function idleIndex(sec) {
        if (sec === 0) return 0;
        for (var i = 1; i < idleStops.length; i++) {
            if (idleStops[i] >= sec) return i;
        }
        return idleStops.length - 1;
    }

    // One field per call. A number comes here once its stepping pauses
    // (SettingStepper): an idle change rewrites hypridle.conf and restarts
    // hypridle, and holding a key down must not do that once per step.
    function set(field, v) {
        if (!ready) return;
        var p = field.split(".");
        var patch = {};
        patch[p[0]] = {};
        patch[p[0]][p[1]] = v;
        var what = name(field) + " " + show(field, v);
        send(patch, "Saving " + what, "Saved " + what);
    }

    // One step up from "never" returns to the default, not to the shortest
    // time: nobody wants a suspend after 30 seconds by pressing + once.
    function setIdle(field, index) {
        var fromNever = value(field) === 0 && index === 1;
        set(field, fromNever ? pick(status.defaults, field) : idleStops[index]);
    }

    function send(params, doing, done) {
        sys.statusMessage(doing + "...", false);
        kaiki.call("v1/desktop.set", params, function(res, err) {
            // The hub closed while a number's last step was on its way.
            if (!sys) return;
            if (err) {
                // The change did not land: show the file again.
                sys.statusMessage("Desktop error: " + err.message, true);
                sys.kaiki.refreshDesktop();
                return;
            }
            sys.kaiki.desktopStatus = res;
            var kept = res.hypridle.backup ? " · your edited hypridle.conf is kept as " + res.hypridle.backup : "";
            sys.statusMessage(done + kept, false);
        });
    }

    function reset(fields, what) {
        if (!ready) return;
        if (managedBy !== "" && fields.some(isIdle)) { refuseManaged(); return; }
        send({ reset: fields }, "Resetting " + what, "Restored the default " + what);
    }

    function anyChanged(prefix) {
        return ready && status.overridden.some(function(f) { return f.indexOf(prefix) === 0; });
    }

    onVisibleChanged: if (visible) kaiki.refreshDesktop()
    Component.onCompleted: if (visible) kaiki.refreshDesktop()

    SettingHeading {
        kaiki: sys.kaiki
        title: "When idle"
        note: "For every theme"
        resetLabel: "Defaults"
        resettable: sys.managedBy === "" && sys.anyChanged("idle.")
        onResetRequested: sys.reset(["idle.lock", "idle.dpms", "idle.suspend"], "idle times")
    }

    Text {
        visible: sys.kaiki.connected && sys.ready && !!sys.status.file_error
        width: sys.width
        wrapMode: Text.Wrap
        textFormat: Text.PlainText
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
            textFormat: Text.PlainText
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

        SettingStepper {
            required property var modelData
            readonly property int seconds: sys.value(modelData.field)

            kaiki: sys.kaiki
            visible: sys.ready
            title: modelData.label
            sourceKey: modelData.field
            overridden: sys.overridden(modelData.field)
            // The user's own hypridle.conf decides: the row only shows.
            enabled: sys.managedBy === ""
            opacity: enabled ? 1 : 0.55
            value: sys.idleIndex(seconds)
            from: 0
            to: sys.idleStops.length - 1
            // The row's own place shows the time itself, which may sit
            // between two stops.
            format: function(i) { return sys.idleText(i === value ? seconds : sys.idleStops[i]); }
            defaultValue: sys.ready ? sys.idleIndex(sys.pick(sys.status.defaults, modelData.field)) : -1
            onMoved: function(i) { sys.setIdle(modelData.field, i); }
            onResetRequested: sys.reset([modelData.field], sys.name(modelData.field))
        }
    }

    Item { width: 1; height: 1 }

    SettingHeading {
        kaiki: sys.kaiki
        title: "Volume and brightness keys"
        note: "For every theme"
        resetLabel: "Defaults"
        resettable: sys.anyChanged("osd.")
        onResetRequested: sys.reset(["osd.volume_step", "osd.brightness_step", "osd.timeout_ms"].concat(sys.knowsShow ? ["osd.show"] : []), "key steps")
    }

    SettingToggle {
        visible: sys.knowsShow
        kaiki: sys.kaiki
        title: "Show the level on screen"
        checked: sys.showsLevel
        sourceKey: "osd.show"
        overridden: sys.overridden("osd.show")
        onToggled: function(checked) { sys.set("osd.show", checked); }
    }

    Repeater {
        model: [
            { field: "osd.volume_step", label: "Volume step", size: 1, limit: "step" },
            { field: "osd.brightness_step", label: "Brightness step", size: 1, limit: "step" },
            { field: "osd.timeout_ms", label: "Level stays on screen", size: 100, limit: "timeout_ms" }
        ]

        SettingStepper {
            required property var modelData
            readonly property var lim: sys.ready ? sys.status.limits[modelData.limit] : ({ min: 0, max: 0 })

            kaiki: sys.kaiki
            visible: sys.ready && (modelData.field !== "osd.timeout_ms" || sys.showsLevel)
            title: modelData.label
            sourceKey: modelData.field
            overridden: sys.overridden(modelData.field)
            value: sys.value(modelData.field)
            from: lim.min
            to: lim.max
            step: modelData.size
            bigStep: modelData.size * 5
            format: function(v) { return sys.show(modelData.field, v); }
            defaultValue: sys.ready ? sys.pick(sys.status.defaults, modelData.field) : from - 1
            onMoved: function(v) { sys.set(modelData.field, v); }
            onResetRequested: sys.reset([modelData.field], sys.name(modelData.field))
        }
    }
}
