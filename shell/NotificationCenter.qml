import QtQuick
import Quickshell

// The shell's side of KaikiDE's notifications. kaikid is the daemon
// (ADR-0010): it owns org.freedesktop.Notifications and keeps the history, Do
// Not Disturb and the hub's open state, and pushes them over kaiki.sock (the
// "notify" topic). This file mirrors that state for the hub and the popups and
// sends what the user does back as v1/notify.* calls.
Scope {
    id: center

    required property var kaiki

    property bool dnd: false
    // "talismans" (the paranormal board) or "stacks" (plain cards), from
    // kaikid like every other notification setting: a notifications.json it
    // refuses must not change the hub while the settings tab says otherwise.
    readonly property string layout: kaiki.notifySettings.layout === "stacks" ? "stacks" : "talismans"
    property bool hubOpen: false
    // The hub's tab: "board" (the notifications), "rules" or "system".
    property string tab: "board"
    // Per-app rules from kaikid, by app key: { mute, popup, sound }.
    property var rules: ({})
    // Bumped on every history change so bindings over the plain JS list update.
    property int revision: 0

    // Newest first, mirrored from kaikid. Each entry is a plain object, so a
    // view can hold one through its leave animation after it left.
    property var history: []
    // kaikid counts; the shell shows its count.
    property int unread: 0
    // The last state's sequence number: an older state (a reply racing an
    // event) is dropped. A new kaikid starts again from zero.
    property real seq: -1

    // Motion and its durations come from KaikiClient; here "reduced" also
    // swaps glitch and fire for ink.
    readonly property string motion: kaiki.motion
    readonly property bool ink: kaiki.themeVariant === "light" || motion === "reduced"

    // A duration in milliseconds at the current motion level (KaikiClient).
    function ms(base) {
        return kaiki.ms(base);
    }

    // Brings a ListModel in line with `keys` in place: removes, moves and
    // inserts rows instead of rebuilding, so delegates that stay keep their
    // state and the views can animate what changed. With `leave`, a row that
    // goes is handed to it (to animate out and remove itself) instead.
    function syncModel(model, keys, keyName, make, leave) {
        for (let i = model.count - 1; i >= 0; i--) {
            const row = model.get(i);
            if (!keys.includes(row[keyName])) {
                if (leave) leave(i, row);
                else model.remove(i);
            }
        }
        for (let i = 0; i < keys.length; i++) {
            if (i < model.count && model.get(i)[keyName] === keys[i]) continue;
            let j = -1;
            for (let k = i + 1; k < model.count; k++) {
                if (model.get(k)[keyName] === keys[i]) {
                    j = k;
                    break;
                }
            }
            if (j >= 0) model.move(j, i, 1);
            else model.insert(i, make(keys[i]));
        }
    }

    // The per-app rows both hub layouts keep (a rope, a pile): a row whose last
    // notification went is marked gone, so the view can fold it away and then
    // drop it with dropGone.
    function syncApps(model) {
        const order = appOrder();
        syncModel(model, order, "app",
            app => ({ app: app, gone: false }),
            (i, row) => { if (!row.gone) model.setProperty(i, "gone", true); });
        // An app that came back before its row finished folding.
        for (let i = 0; i < model.count; i++) {
            const row = model.get(i);
            if (row.gone && order.includes(row.app)) model.setProperty(i, "gone", false);
        }
    }

    function dropGone(model, app) {
        for (let i = 0; i < model.count; i++) {
            if (model.get(i).app === app && model.get(i).gone) {
                model.remove(i);
                return;
            }
        }
    }

    // The order of apps (newest first) and the ids of one app's notifications.
    function appOrder() {
        const order = [];
        for (const e of history) {
            if (!order.includes(e.app)) order.push(e.app);
        }
        return order;
    }

    function idsOf(app) {
        return history.filter(e => e.app === app).map(e => e.nid);
    }

    signal arrived(var entry)
    signal retracted(int nid)
    // A dismissal did not go through: the views that already animated these
    // away show them again, since they are still in the history.
    signal kept(var nids)

    // One kanji per app sits on the talisman's side strip.
    function kanjiFor(key) {
        const table = [
            [/telegram|signal|whatsapp|element|message/, "信"],
            [/discord|slack|chat|vesktop/, "談"],
            [/firefox|chrom|browser|zen|brave/, "網"],
            [/thunderbird|mail|evolution/, "文"],
            [/screenshot|grim|hyprshot|flameshot|satty|swappy/, "写"],
            [/systemd|journal/, "祟"],
            [/pacman|update|yay|paru/, "包"],
            [/battery|power|upower/, "電"],
            [/spotify|music|mpd|player|mpv/, "音"],
            [/kaiki/, "怪"]
        ];
        for (const [re, k] of table) {
            if (re.test(key)) return k;
        }
        return "札";
    }

    // Stands in for an entry that already left the history while its view is
    // still animating out, so the views need not know the entry's fields.
    function blankEntry(nid, app) {
        return { nid: nid, app: app, appName: "", appIcon: "", kanji: "札", summary: "", body: "", bodyHtml: "", image: "", urgency: "normal", expire: -1, time: new Date(), read: true, actions: [], hasReply: false, replyPlaceholder: "", transient: false, muted: false };
    }

    // One notification as kaikid sends it, in the shape the views use.
    function fromWire(n) {
        return {
            nid: n.id,
            app: n.app,
            appName: n.app_name,
            appIcon: n.app_icon || "",
            kanji: kanjiFor(n.app),
            summary: n.summary || "",
            body: n.body || "",
            bodyHtml: n.body_html || "",
            image: n.image || "",
            urgency: n.urgency || "normal",
            // Seconds, as the popups count; -1 is "the server's default".
            expire: n.expire_ms < 0 ? -1 : n.expire_ms / 1000,
            time: new Date(n.time),
            read: !!n.read,
            actions: n.actions || [],
            hasReply: !!n.has_reply,
            replyPlaceholder: n.reply_placeholder || "",
            transient: !!n.transient,
            muted: !!n.muted,
            wire: n
        };
    }

    // Whether kaikid sent the same notification again. Every change brings the
    // whole history, nearly all of it unchanged.
    function sameWire(a, b) {
        const keys = Object.keys(a);
        return keys.length === Object.keys(b).length && keys.every(k =>
            a[k] === b[k] || (typeof a[k] === "object" && JSON.stringify(a[k]) === JSON.stringify(b[k])));
    }

    // Go writes a rule's "popup" only when it is off.
    function fromWireRules(raw) {
        const out = {};
        for (const app of Object.keys(raw)) {
            const r = raw[app];
            out[app] = { mute: !!r.mute, popup: r.popup !== false, sound: r.sound || "" };
        }
        return out;
    }

    function setRule(app, change) {
        rpc("v1/notify.rule", Object.assign({ app: app }, change));
    }

    // What an update broke, failed units and .pacnew files, from kaikid.
    readonly property var system: kaiki.notifySystem
    readonly property int problems: (system.broken || []).length + (system.failed || []).length + (system.pacnew || []).length

    // Opens a terminal: { show: id }, { unit, scope } or { pacnew: path }.
    function openTerminal(what) {
        rpc("v1/notify.terminal", what);
    }

    // Repairs everything kaikid can repair; it says how that went.
    function repair() {
        rpc("v1/notify.repair", {});
    }

    function refreshSystem() {
        rpc("v1/notify.system", { refresh: true });
    }

    // Notifications about the system get "terminal": the full text and the
    // journal around that moment.
    function isSystemEntry(e) {
        return e.urgency === "critical" || /^(kaiki-system|systemd.*|journald?|pacman|.*-?updates?|yay|paru|upower|udiskie|udisks.*|kernel)$/i.test(e.app);
    }

    function previewSound(sound) {
        if (sound) rpc("v1/notify.sound", { sound: sound });
    }

    // kaikid's state replaces the mirror. An entry that changed is a new
    // object, so the views holding it see the change; one that did not stays
    // the same object, so its view has nothing to redo. What left the history
    // leaves the popups too.
    function applyState(st) {
        if (!st) return;
        if (st.seq !== undefined) {
            if (st.seq < seq) return;
            seq = st.seq;
        }
        const before = byId;
        history = (st.history || []).map(n => {
            const old = before[n.id];
            return old && sameWire(old.wire, n) ? old : fromWire(n);
        });
        const now = {};
        for (const e of history) now[e.nid] = e;
        byId = now;
        dnd = !!st.dnd;
        hubOpen = !!st.hub_open;
        unread = st.unread || 0;
        rules = fromWireRules(st.rules || {});
        revision++;
        for (const nid of Object.keys(before)) {
            if (!now[nid]) retracted(Number(nid));
        }
        // A transient the sender withdrew (or that went elsewhere) leaves its popup.
        const live = st.popups || [];
        for (const key of Object.keys(transients)) {
            const nid = Number(key);
            if (!live.includes(nid)) {
                delete transients[nid];
                retracted(nid);
            }
        }
    }

    Connections {
        target: center.kaiki
        function onNotifyStateChanged() { center.applyState(center.kaiki.notifyState); }
        function onConnectedChanged() { if (!center.kaiki.connected) center.seq = -1; }
        function onEventReceived(topic, eventType, data) {
            if (topic !== "notify" || eventType !== "popup" || !data) return;
            const e = center.fromWire(data);
            if (e.transient) center.transients[e.nid] = e;
            center.arrived(e);
        }
    }

    // While the part was off kaikid answered none of this.
    Component.onCompleted: {
        applyState(kaiki.notifyState);
        if (kaiki.connected) kaiki.refreshNotify();
    }

    // An image or icon as a source: a path (kaikid accepts only paths and
    // icon names), encoded, since names like "Track #1" break a raw URL.
    function iconSource(s) {
        if (!s) return "";
        if (s.startsWith("/")) return kaiki.fileUrl(s);
        if (s.includes("://")) return "";
        return Quickshell.iconPath(s, true);
    }

    function rpc(method, params) {
        kaiki.call(method, params, null);
    }

    function openFile(link) {
        kaiki.call("v1/notify.open", { link: link }, (res, err) => {
            if (err) console.warn("notification link: " + err.message);
        });
    }

    // A transient notification pops up but is never kept: it lives here, out
    // of the history, until its popup goes.
    property var transients: ({})

    // The history's entries by id.
    property var byId: ({})

    function find(nid) {
        return byId[nid] || transients[nid] || null;
    }

    // Its popup went: a transient notification is done with, the others stay
    // in the history.
    function release(nid) {
        if (!transients[nid]) return;
        delete transients[nid];
        rpc("v1/notify.release", { id: nid });
    }

    function remove(nid) {
        removeMany([nid]);
    }

    // Removes exactly these notifications, so a clear that waits for its
    // animation spares whatever arrived meanwhile. kaikid tells the senders
    // and sends the new state.
    function removeMany(nids) {
        if (nids.length === 0) return;
        kaiki.call("v1/notify.dismiss", { ids: nids }, (res, err) => {
            if (err) kept(nids);
        });
    }

    function allIds() {
        return history.map(e => e.nid);
    }

    function clearAll() {
        rpc("v1/notify.clear", null);
    }

    // Clicking a talisman runs the sender's default action when it has one.
    function activate(nid) {
        const e = find(nid);
        if (!e || !e.actions.some(a => a.id === "default")) return false;
        rpc("v1/notify.invoke", { id: nid, action: "default" });
        return true;
    }

    function invokeAction(nid, id) {
        rpc("v1/notify.invoke", { id: nid, action: id });
    }

    function reply(nid, text) {
        rpc("v1/notify.reply", { id: nid, text: text });
    }

    function setDnd(on) {
        dnd = on;
        rpc("v1/notify.dnd", { mode: on ? "on" : "off" });
    }

    // Opening is drawn at once; kaikid's state confirms it (and marks
    // everything read when the hub closes).
    function setHub(open) {
        hubOpen = open;
        rpc("v1/notify.hub", { mode: open ? "open" : "close" });
    }

    // The header's link to the settings hub's Notifications section; the
    // shell root, which owns the panels, opens it.
    signal settingsRequested()

    function openSettings() {
        setHub(false);
        settingsRequested();
    }

    // The settings hub's link back: the hub on one of its tabs.
    function showTab(name) {
        tab = name;
        setHub(true);
    }

    // `qs ipc call notify …` still works; kaiki notify goes to kaikid.
    NotificationIpc {
        center: center
    }

    NotificationPopups {
        center: center
        kaiki: center.kaiki
    }

    NotificationHub {
        center: center
        kaiki: center.kaiki
    }

    NotificationStacks {
        center: center
        kaiki: center.kaiki
    }
}
