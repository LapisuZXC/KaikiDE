import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Services.Notifications

// KaikiDE's notification daemon. The shell holds org.freedesktop.Notifications
// itself, so popups, the history and Do Not Disturb are one state: the hub and
// the popups draw it, `kaiki notify` and the Waybar bell drive it over IPC.
Scope {
    id: center

    required property var kaiki

    property bool dnd: false
    // "talismans" (the paranormal board) or "stacks" (plain cards), from
    // ~/.config/kaiki/notifications.json; `kaiki notify layout` writes it.
    readonly property string layout: {
        try {
            const s = JSON.parse(settingsFile.text() || "{}");
            return s.layout === "stacks" ? "stacks" : "talismans";
        } catch (e) {
            return "talismans";
        }
    }
    property bool hubOpen: false
    // Bumped on every history change so bindings over the plain JS list update.
    property int revision: 0

    // Newest first. Each entry is a plain object, so it outlives the
    // Notification it came from; `notif` is null once the sender is gone.
    property var history: []
    readonly property int unread: {
        revision;
        return history.filter(e => !e.read).length;
    }
    readonly property bool criticalUnread: {
        revision;
        return history.some(e => !e.read && e.urgency === "critical");
    }

    // Motion follows the system animation level set in the configuration hub
    // (SUPER + SHIFT + W, Animations): "full" moves everything, "reduced" is
    // shorter and swaps glitch and fire for ink, "minimal" does not animate.
    // The speed scales every duration as it scales Hyprland's curves.
    readonly property string motion: (kaiki.animConfig && kaiki.animConfig.intensity) || "full"
    readonly property real motionSpeed: {
        const s = kaiki.animConfig && kaiki.animConfig.speed;
        return s === "fast" ? 0.7 : (s === "smooth" ? 1.35 : 1);
    }
    readonly property bool ink: kaiki.themeVariant === "light" || motion === "reduced"

    // A duration in milliseconds at the current motion level.
    function ms(base) {
        if (motion === "minimal") return 0;
        return Math.round(base * motionSpeed * (motion === "reduced" ? 0.7 : 1));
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

    function urgencyName(u) {
        if (u === NotificationUrgency.Critical) return "critical";
        if (u === NotificationUrgency.Low) return "low";
        return "normal";
    }

    function appKey(n) {
        return (n.desktopEntry || n.appName || "unknown").toLowerCase();
    }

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
        return { nid: nid, app: app, appName: "", appIcon: "", kanji: "札", summary: "", body: "", image: "", urgency: "normal", time: new Date(), read: true, notif: null };
    }

    // A transient notification pops up but is never kept: it lives here, out
    // of the history, until its popup goes.
    property var transients: ({})

    function find(nid) {
        return history.find(e => e.nid === nid) || transients[nid] || null;
    }

    // Its popup went: a transient notification is done with, the others stay
    // in the history.
    function release(nid) {
        const t = transients[nid];
        if (t && t.notif) t.notif.dismiss();
        delete transients[nid];
    }

    function touch() {
        revision++;
        signalBar();
    }

    function remove(nid) {
        removeMany([nid]);
    }

    // Removes exactly these notifications, so a clear that waits for its
    // animation spares whatever arrived meanwhile. Their popups go too.
    function removeMany(nids) {
        const gone = [];
        for (const nid of nids) {
            const i = history.findIndex(e => e.nid === nid);
            if (i < 0) continue;
            gone.push(history[i]);
            history.splice(i, 1);
        }
        if (gone.length === 0) return;
        for (const e of gone) {
            if (e.notif) e.notif.dismiss();
            retracted(e.nid);
        }
        touch();
    }

    function allIds() {
        return history.map(e => e.nid);
    }

    function clearAll() {
        removeMany(allIds());
    }

    function markAllRead() {
        let changed = false;
        for (const e of history) {
            if (!e.read) {
                e.read = true;
                changed = true;
            }
        }
        if (changed) touch();
    }

    // Clicking a talisman runs the sender's default action when it has one.
    function activate(nid) {
        const e = find(nid);
        if (!e || !e.notif) return false;
        const def = e.notif.actions.find(a => a.identifier === "default");
        if (!def) return false;
        def.invoke();
        return true;
    }

    function invokeAction(nid, identifier) {
        const e = find(nid);
        if (!e || !e.notif) return;
        const a = e.notif.actions.find(x => x.identifier === identifier);
        if (a) a.invoke();
        if (e.notif && !e.notif.resident) remove(nid);
    }

    function reply(nid, text) {
        const e = find(nid);
        if (!e || !e.notif || !e.notif.hasInlineReply) return;
        e.notif.sendInlineReply(text);
        remove(nid);
    }

    // The bar shows Do Not Disturb, so every change tells it.
    function setDnd(on) {
        dnd = on;
        signalBar();
    }

    function setHub(open) {
        if (hubOpen && !open) markAllRead();
        hubOpen = open;
    }

    function barStatus() {
        const n = unread;
        const glyph = dnd ? "󰂛" : (n > 0 ? "󱅫" : "󰂚");
        const cls = [];
        if (dnd) cls.push("dnd");
        if (n > 0) cls.push("unread");
        if (criticalUnread) cls.push("critical");
        let tip = n === 0 ? "No new notifications" : (n + " unread" + (criticalUnread ? " · critical" : ""));
        if (dnd) tip += " · Do Not Disturb";
        tip += "\nClick: open · Right click: Do Not Disturb";
        return JSON.stringify({
            text: n > 0 ? glyph + " " + n : glyph,
            alt: dnd ? "dnd" : (n > 0 ? "unread" : "none"),
            class: cls,
            tooltip: tip
        });
    }

    // Waybar reads the bell once at login, usually before this shell answers,
    // and keeps the last count across a restart: tell it the shell is here.
    Component.onCompleted: signalBar()

    // Waybar reruns `kaiki waybar notify` on SIGRTMIN+11.
    function signalBar() {
        barSignal.running = false;
        barSignal.running = true;
    }

    FileView {
        id: settingsFile
        path: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/kaiki/notifications.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
    }

    Process {
        id: barSignal
        command: ["pkill", "-RTMIN+11", "-x", "waybar"]
    }

    NotificationServer {
        id: server

        keepOnReload: true
        persistenceSupported: true
        bodySupported: true
        bodyMarkupSupported: true
        bodyHyperlinksSupported: true
        actionsSupported: true
        imageSupported: true
        inlineReplySupported: true

        onNotification: n => {
            n.tracked = true;
            const app = center.appKey(n);
            let entry = {
                nid: n.id,
                notif: n,
                app: app,
                appName: n.appName || n.desktopEntry || "unknown",
                appIcon: n.appIcon || "",
                kanji: center.kanjiFor(app),
                summary: n.summary || "",
                body: n.body || "",
                image: n.image || "",
                urgency: center.urgencyName(n.urgency),
                expire: n.expireTimeout,
                time: new Date(),
                read: center.hubOpen
            };
            // A sender replacing its notification (same id, a download's
            // progress, say) updates this one in place: Quickshell does not
            // announce it again. Several fields change at once, so the update
            // runs once, later, and pops the notification up again.
            // The entry is replaced by a new object, not changed in place: the
            // views hold entries and only see a different one.
            const update = () => {
                if (!entry.notif) return;
                const next = Object.assign({}, entry, {
                    summary: n.summary || "",
                    body: n.body || "",
                    image: n.image || "",
                    appIcon: n.appIcon || "",
                    urgency: center.urgencyName(n.urgency),
                    expire: n.expireTimeout,
                    read: center.hubOpen
                });
                const i = center.history.indexOf(entry);
                if (i >= 0) center.history[i] = next;
                if (center.transients[entry.nid] === entry) center.transients[entry.nid] = next;
                entry = next;
                center.touch();
                if (!center.dnd || entry.urgency === "critical") center.arrived(entry);
            };
            for (const sig of [n.summaryChanged, n.bodyChanged, n.imageChanged, n.appIconChanged, n.urgencyChanged])
                sig.connect(() => Qt.callLater(update));
            if (n.transient) center.transients[n.id] = entry;
            else center.history.unshift(entry);
            n.closed.connect(reason => {
                entry.notif = null;
                if (center.transients[entry.nid] === entry) delete center.transients[entry.nid];
                // The sender withdrew it: it is gone everywhere, as in SwayNC.
                if (reason === NotificationCloseReason.CloseRequested) {
                    const i = center.history.indexOf(entry);
                    if (i >= 0) center.history.splice(i, 1);
                    center.retracted(entry.nid);
                    center.touch();
                } else {
                    // Views read entry.notif through the revision; the sender's
                    // buttons go with it.
                    center.revision++;
                }
            });
            center.touch();
            if (!center.dnd || entry.urgency === "critical") center.arrived(entry);
        }
    }

    IpcHandler {
        target: "notify"

        function toggle(): void {
            center.setHub(!center.hubOpen);
        }

        function open(): void {
            center.setHub(true);
        }

        function close(): void {
            center.setHub(false);
        }

        function clear(): void {
            center.clearAll();
        }

        function dnd(mode: string): void {
            center.setDnd(mode === "on" ? true : (mode === "off" ? false : !center.dnd));
        }

        function bar(): string {
            return center.barStatus();
        }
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
