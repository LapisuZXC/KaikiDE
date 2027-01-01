import QtQuick
import Quickshell
import Quickshell.Io

Scope {
    id: client

    property bool connected: sock.connected
    // The next kaikid counts its states from zero, and one with notifications
    // off sends none: an old state would then outrank all of its own.
    onConnectedChanged: if (!connected) notifyState = null
    // The window of a plugin follows the look and the plugins only. It must not
    // take the calls meant for the shell, which goes on in another process.
    property bool guest: false
    property string sockPath: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/kaiki.sock"

    // Reactive theme palette (defaults match kage dark until v1/theme.current loads)
    property string themeId: "kage"
    property string themeShort: "KGE"
    property string themeLabel: "Kage · Obsidian Monochrome"
    property string themeVariant: "dark"
    // "Kage", the name alone; the label is "Kage · Obsidian Monochrome".
    readonly property string themeName: nameOf({ id: themeId, label: themeLabel })
    function nameOf(theme) {
        return (theme.label || "").split(" · ")[0] || theme.id || "";
    }
    property string themeGlyph: "󰖔"
    property color bg0: "#09090b"
    property color bg1: "#111114"
    property color bg2: "#19191e"
    property color borderIn: "#27272e"
    property color fg0: "#ededf0"
    property color fg1: "#a4a4ae"
    property color muted: "#666670"
    property color accent1: "#dcdcde"
    property color accent2: "#8e9099"
    property color accent1Fg: "#09090b"
    property color ok: "#8fb89d"
    property color warn: "#cfc096"
    property color err: "#cf8c8c"
    // Notes, hints and descriptions: `muted`, moved towards the text colours
    // only as far as it takes to read small text (4.5:1, WCAG AA) on every
    // background they sit on. No theme promises that for `muted` itself,
    // which stays the colour of decoration.
    readonly property color noteColor: readable(muted, [fg1, fg0, "#ffffff", "#000000"], [bg0, bg1, bg2])
    // Text on a fill of `ok` or `err`. A theme promises accent1Fg on accent1 alone.
    readonly property color okFg: readable(accent1Fg, ["#000000", "#ffffff"], [ok])
    readonly property color errFg: readable(accent1Fg, ["#000000", "#ffffff"], [err])
    property int uiRadius: 14
    property int uiBorderWidth: 1
    property real uiGlowIntensity: 0.16
    property string uiLayout: "glass"
    // What the launcher key opens in this theme: rofi or eyes.
    property string uiLauncher: "rofi"
    property string fontUI: "JetBrainsMono Nerd Font"
    property string fontMono: "JetBrainsMono Nerd Font"
    property string fontCJK: "Noto Sans CJK JP"
    property int fontSize: 10
    // The theme lets the shell be a little wrong (an eye that watches you).
    property bool themeOddities: false
    property var themeClock: ({ style: "editorial", position: "top-center", size: "L", font: "" })
    property var themeAnim: ({})

    property var themes: []
    // The built-in parts that can be switched, as v1/features.list has them.
    // Empty while no kaikid has said: every part then counts as on.
    property var features: []
    property string featuresProblem: ""
    // kaikid has said which parts are on, or was given its time to. What
    // cannot be taken back once it was built waits for this.
    property bool featuresSettled: false
    Timer { interval: 5000; running: !client.featuresSettled; onTriggered: client.featuresSettled = true }
    property var pomodoro: ({ status: "idle", phase: "focus", remaining_sec: 1500, focus_min: 25, break_min: 5, sessions_today: 0 })
    property var animConfig: ({ engine: "auto", window_style: "liquid", intensity: "full", speed: "smooth", drag_enabled: true, native_wobble: true, border_shimmer: true, blur_enabled: true })
    property string animEffective: "hyprimate"

    // The shell's motion follows the theme's animation token (anim.intensity
    // and anim.speed, per theme in anim.json, set from SUPER + SHIFT + W):
    // "full" moves everything, "reduced" is shorter, "minimal" does not
    // animate; the speed scales every duration as it scales Hyprland's curves.
    readonly property string motion: (animConfig && animConfig.intensity) || "full"
    readonly property real motionSpeed: {
        const s = animConfig && animConfig.speed;
        return s === "fast" ? 0.7 : (s === "smooth" ? 1.35 : 1);
    }

    // The radius of a part of a panel: the theme's, up to what suits its size.
    // A theme with square corners gets square parts.
    function corner(max) {
        return Math.min(uiRadius, max);
    }

    function luminance(c) {
        function lin(v) { return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }
        return 0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b);
    }

    function contrast(a, b) {
        var x = luminance(a), y = luminance(b);
        return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
    }

    // `from`, or the first mix of it with one of `towards`, in their order,
    // that reads on all `grounds`. When none does, the mix that reads best.
    function readable(from, towards, grounds) {
        var best = from, bestRatio = 0;
        for (var i = 0; i < towards.length; i++) {
            var to = Qt.color(towards[i]);
            for (var t = 0; t <= 10; t++) {
                var k = t / 10;
                var mix = Qt.rgba(from.r + (to.r - from.r) * k, from.g + (to.g - from.g) * k, from.b + (to.b - from.b) * k, 1);
                var ratio = Math.min.apply(null, grounds.map(function(g) { return contrast(mix, g); }));
                if (ratio >= 4.5) return mix;
                if (ratio > bestRatio) { best = mix; bestRatio = ratio; }
            }
        }
        return best;
    }

    // The letter keys by where they are on the keyboard: XKB keycodes, which
    // are the kernel's plus 8.
    readonly property var letterKeys: ({
        24: Qt.Key_Q, 25: Qt.Key_W, 26: Qt.Key_E, 27: Qt.Key_R, 28: Qt.Key_T, 29: Qt.Key_Y, 30: Qt.Key_U, 31: Qt.Key_I, 32: Qt.Key_O, 33: Qt.Key_P,
        34: Qt.Key_BracketLeft, 35: Qt.Key_BracketRight,
        38: Qt.Key_A, 39: Qt.Key_S, 40: Qt.Key_D, 41: Qt.Key_F, 42: Qt.Key_G, 43: Qt.Key_H, 44: Qt.Key_J, 45: Qt.Key_K, 46: Qt.Key_L,
        52: Qt.Key_Z, 53: Qt.Key_X, 54: Qt.Key_C, 55: Qt.Key_V, 56: Qt.Key_B, 57: Qt.Key_N, 58: Qt.Key_M
    })

    // The key of an event for a panel's letter shortcuts. A layout that is not
    // Latin (Russian) gives its own letter as `event.key`, and Qt looks for a
    // Latin one only with Ctrl held (qxkbcommon.cpp). Such a letter counts as
    // the Latin one printed on the same key: on Wayland `nativeScanCode` is
    // the XKB keycode (qwaylandinputdevice.cpp). Latin layouts are left alone.
    function shortcutKey(event) {
        if (event.key <= 0xff || event.key >= Qt.Key_Escape) return event.key;
        return letterKeys[event.nativeScanCode] || event.key;
    }

    // A path as a URL an Image loads: a name may hold a space, "#", "?" or "%".
    function fileUrl(path) {
        return "file://" + path.split("/").map(encodeURIComponent).join("/");
    }

    // A duration in milliseconds at the current motion level.
    function ms(base) {
        if (motion === "minimal") return 0;
        return Math.round(base * motionSpeed * (motion === "reduced" ? 0.7 : 1));
    }
    // How long a hover or selection colour takes to ease.
    readonly property int hoverMs: ms(100)

    property string animFallbackReason: ""
    property bool pluginLoaded: false
    // Where each value of the two configs comes from, as `sources` of the
    // status replies: field name to { layer, file, theme }. Only a status
    // reply carries it, so a write's reply and the events leave it alone.
    property var animSources: ({})
    property var overlaySources: ({})
    // Why kaikid could not read anim.json or overlay.json, or "". The config
    // above then holds older or placeholder values: keep moving and drawing by
    // them, but do not show them as the user's settings.
    property string animError: ""
    property string overlayError: ""
    property var overlayConfig: ({ clock: { enabled: true, style: "editorial", position: "top-center", size: "L" } })
    // v1/desktop.status: idle times, key steps, how long the OSD stays. Null
    // until kaikid answers.
    property var desktopStatus: null
    // The style in force, "kaiki" or "plain".
    readonly property string style: desktopStatus && desktopStatus.values.style === "plain" ? "plain" : "kaiki"
    property var vaults: []
    property var activeVault: ({ name: "", source: "", path: "", daily_folder: "" })
    // kaikid's notification state (ADR-0010); NotificationCenter mirrors it.
    property var notifyState: null
    // The System tab's report: failed units and .pacnew files.
    property var notifySystem: ({ broken: [], repairing: false, failed: [], pacnew: [], unanswered: [] })
    // What v1/notify.settings answers (notifications.json): the popups follow
    // it and the settings hub edits it. These are kaikid's defaults, in
    // force until it answers.
    property var notifySettings: ({
        layout: "talismans", layout_choice: "follow", history: true, popup: { low_ms: 4000, normal_ms: 7000, max: 4, fullscreen: false },
        defaults: { layout: "talismans", history: true, popup: { low_ms: 4000, normal_ms: 7000, max: 4, fullscreen: false } },
        layouts: ["follow", "talismans", "stacks"],
        ranges: { popup_ms: { min: 1000, max: 60000 }, popup_max: { min: 1, max: 6 } }
    })

    property int _nextId: 1
    property var _pending: ({})
    // kaikid answers one connection's calls in order, so a call that takes
    // seconds would hold every other panel, notifications included. These
    // have a connection of their own, opened by the first of them.
    readonly property var slowMethods: ["v1/theme.fonts_import", "v1/theme.fonts_delete", "v1/assets.import", "v1/clip.thumb", "v1/packs.plan", "v1/packs.run"]
    property var _slowPending: ({})
    property string _slowQueue: ""

    signal eventReceived(string topic, string eventType, var data)

    function call(method, params, cb) {
        if (!sock.connected) {
            if (cb) cb(null, { message: "kaiki.sock disconnected" });
            return;
        }
        var id = client._nextId;
        client._nextId = id + 1;
        var slow = slowMethods.indexOf(method) >= 0;
        if (cb) {
            (slow ? client._slowPending : client._pending)[id] = cb;
        }
        var payload = { jsonrpc: "2.0", id: id, method: method };
        if (params !== undefined && params !== null) {
            payload.params = params;
        }
        var line = JSON.stringify(payload) + "\n";
        if (!slow) {
            sock.write(line);
            sock.flush();
        } else if (slowSock.connected) {
            slowSock.write(line);
            slowSock.flush();
        } else {
            client._slowQueue += line;
            slowSock.connected = true;
        }
    }

    // The run of a pack that is under way, { name, action, words, notes }, or
    // null. It is kept here, since the settings hub may close before it ends.
    // `words` say what is being done, `notes` are those of the plan.
    property var packRun: null
    // Whoever tells the user of the end sets run.told.
    signal packRunEnded(var run, var res, var err)

    function runPack(run, plan) {
        if (packRun) return;
        packRun = run;
        call("v1/packs.run", { name: run.name, action: run.action, plan: plan }, function(res, err) {
            packRun = null;
            packRunEnded(run, res, err);
            if (run.told) return;
            // Nobody sees a status line: a failure must not pass in silence, nor
            // what the plan did not say.
            var news = err ? "This failed: " + err.message : newNotes(run, res).join("\n");
            if (news !== "") Quickshell.execDetached(["notify-send", "-a", "kaiki", run.words, news]);
        });
    }

    // What came up only while a pack was being changed.
    function newNotes(run, res) {
        return (res.report.notes || []).filter(function(n) { return run.notes.indexOf(n) < 0; });
    }

    // The connection went with calls still open: each caller hears that no
    // answer will come. The map is emptied first, since a callback may call.
    function failPending() {
        const calls = client._pending;
        client._pending = ({});
        failCalls(calls);
    }

    function failSlow() {
        const calls = client._slowPending;
        client._slowPending = ({});
        client._slowQueue = "";
        failCalls(calls);
    }

    function failCalls(calls) {
        for (const id in calls) {
            try {
                calls[id](null, { message: "kaikid went away before it answered" });
            } catch (e) {
                // The panel that asked is closed; the others still wait.
                console.warn("kaiki.sock: " + e);
            }
        }
    }

    function refreshAll() {
        if (guest) {
            refreshTheme();
            refreshAnim();
            refreshDesktop();
            return;
        }
        refreshTheme();
        refreshThemes();
        refreshPomodoro();
        refreshAnim();
        refreshOverlay();
        refreshVaults();
        refreshNotify();
        refreshDesktop();
        refreshFeatures();
    }

    // Reads again what the shell mirrors of one topic. Panels that keep data of
    // their own follow the same event through eventReceived.
    function refreshTopic(topic) {
        switch (topic) {
        case "theme":
            refreshTheme();
            refreshThemes();
            refreshOverlay();
            refreshAnim();
            break;
        case "pomodoro": refreshPomodoro(); break;
        case "anim": refreshAnim(); break;
        case "overlay": refreshOverlay(); break;
        case "desktop": refreshDesktop(); break;
        case "notify": refreshNotify(); break;
        case "calendar": refreshVaults(); break;
        case "features": refreshFeatures(); break;
        }
    }

    function refreshTheme() {
        call("v1/theme.current", null, function(res) {
            if (!res) return;
            themeId = res.id || "";
            themeShort = res.short || "";
            themeLabel = res.label || themeId;
            themeVariant = res.variant || "dark";
            themeGlyph = res.icon_glyph || "";
            var c = res.colors;
            if (c) {
                if (c.bg0) bg0 = c.bg0;
                if (c.bg1) bg1 = c.bg1;
                if (c.bg2) bg2 = c.bg2;
                if (c.border_in) borderIn = c.border_in;
                if (c.fg0) fg0 = c.fg0;
                if (c.fg1) fg1 = c.fg1;
                if (c.muted) muted = c.muted;
                if (c.accent1) accent1 = c.accent1;
                if (c.accent2) accent2 = c.accent2;
                if (c.accent1_fg) accent1Fg = c.accent1_fg;
                if (c.ok) ok = c.ok;
                if (c.warn) warn = c.warn;
                if (c.err) err = c.err;
            }
            if (res.ui) {
                if (res.ui.radius !== undefined) uiRadius = res.ui.radius;
                if (res.ui.border_width !== undefined) uiBorderWidth = res.ui.border_width;
                if (res.ui.glow_intensity !== undefined) uiGlowIntensity = res.ui.glow_intensity;
                if (res.ui.layout) uiLayout = res.ui.layout;
                uiLauncher = res.ui.launcher || "rofi";
            }
            if (res.clock) {
                themeClock = {
                    style: res.clock.style || "editorial",
                    position: res.clock.position || "top-center",
                    size: res.clock.size || "L",
                    font: res.clock.font || ""
                };
            }
            if (res.fonts) {
                if (res.fonts.ui) fontUI = res.fonts.ui;
                if (res.fonts.mono) fontMono = res.fonts.mono;
                if (res.fonts.cjk) fontCJK = res.fonts.cjk;
                if (res.fonts.size !== undefined) fontSize = res.fonts.size;
            }
            themeAnim = res.anim || ({});
            themeOddities = res.oddities === true;
        });
    }

    function refreshThemes() {
        call("v1/theme.list", null, function(res) {
            if (res) themes = res;
        });
    }

    function refreshPomodoro() {
        call("v1/pomodoro.status", null, function(res) {
            if (res) pomodoro = res;
        });
    }

    function refreshAnim() {
        call("v1/anim.status", null, function(res, err) {
            if (err && connected) animError = err.message;
            if (!res) return;
            animError = "";
            if (res.config) animConfig = res.config;
            animSources = res.sources || ({});
            if (res.resolution && res.resolution.effective_engine) {
                animEffective = res.resolution.effective_engine;
            }
            animFallbackReason = (res.resolution && res.resolution.fallback_reason) ? res.resolution.fallback_reason : "";
            pluginLoaded = !!res.plugin_loaded;
        });
    }

    function refreshOverlay() {
        call("v1/overlay.status", null, function(res, err) {
            if (err && connected) overlayError = err.message;
            if (!res) return;
            overlayError = "";
            overlayConfig = res;
            overlaySources = res.sources || ({});
        });
    }

    function refreshDesktop() {
        call("v1/desktop.status", null, function(res) {
            if (res) desktopStatus = res;
        });
    }

    function refreshNotify() {
        call("v1/notify.state", null, function(res) {
            if (res) notifyState = res;
        });
        call("v1/notify.system", null, function(res) {
            if (res) notifySystem = res;
        });
        // A notifications.json kaikid cannot follow answers with an error:
        // the settings in force stay.
        call("v1/notify.settings", null, function(res) {
            if (res) notifySettings = res;
        });
    }

    function refreshFeatures() {
        call("v1/features.list", null, function(res, err) {
            if (res) takeFeatures(res);
            // A kaikid from before the switches has every part on.
            else if (err && err.code === -32601) takeFeatures({ features: [] });
        });
    }

    function takeFeatures(reply) {
        features = reply.features;
        featuresProblem = reply.problem || "";
        featuresSettled = true;
    }

    function refreshVaults() {
        call("v1/calendar.vaults", null, function(res) {
            if (!res) return;
            if (res.vaults) vaults = res.vaults;
            if (res.active) activeVault = res.active;
        });
    }

    function handleLine(line) {
        if (!line || !line.trim()) return;
        var msg;
        try {
            msg = JSON.parse(line);
        } catch (e) {
            return;
        }
        if (msg.id !== undefined && msg.id !== null) {
            var calls = client._pending[msg.id] ? client._pending : client._slowPending;
            var cb = calls[msg.id];
            if (cb) {
                delete calls[msg.id];
                cb(msg.result !== undefined ? msg.result : null, msg.error || null);
            }
            return;
        }
        if (msg.method === "v1/event" && msg.params) {
            var ev = msg.params;
            if (ev.type === "resync") {
                // kaikid dropped events of this topic because the shell read
                // too slowly: what it mirrors may be old.
                client.refreshTopic(ev.topic);
            } else if (ev.topic === "theme") {
                refreshTopic("theme");
            } else if (ev.topic === "pomodoro") {
                refreshPomodoro();
            } else if (ev.topic === "anim") {
                refreshAnim();
            } else if (ev.topic === "overlay") {
                refreshOverlay();
            } else if (ev.topic === "features" && ev.data) {
                takeFeatures(ev.data);
            } else if (ev.topic === "desktop" && ev.data) {
                desktopStatus = ev.data;
            } else if (ev.topic === "notify" && ev.type === "state" && ev.data) {
                notifyState = ev.data;
            } else if (ev.topic === "notify" && ev.type === "system" && ev.data) {
                notifySystem = ev.data;
            } else if (ev.topic === "notify" && ev.type === "settings" && ev.data) {
                notifySettings = ev.data;
            } else if (ev.topic === "calendar" && ev.type === "vault_changed") {
                refreshVaults();
            }
            client.eventReceived(ev.topic || "", ev.type || "", ev.data || null);
        }
    }

    Socket {
        id: sock
        path: client.sockPath
        connected: true

        parser: SplitParser {
            splitMarker: "\n"
            onRead: function(line) {
                client.handleLine(line);
            }
        }

        onConnectionStateChanged: {
            if (sock.connected) {
                if (client.guest) {
                    client.call("v1/subscribe", { topics: ["theme", "anim", "desktop"] }, function() {
                        if (sock.connected) client.refreshAll();
                    });
                    client.call("v1/subscribe", { topics: ["packs"] });
                    return;
                }
                client.call("v1/subscribe", {
                    topics: ["theme", "pomodoro", "calendar", "assets", "anim", "overlay", "notify", "sound", "desktop"]
                }, function() {
                    if (sock.connected) client.refreshAll();
                });
                // On their own: a kaikid from before an update, still running,
                // refuses a whole request over one topic it does not know.
                client.call("v1/subscribe", { topics: ["packs"] });
                client.call("v1/subscribe", { topics: ["features"] });
                client.call("v1/subscribe", { topics: ["shell"] });
                // The login sound. kaikid plays it once per login session,
                // so a restarted shell or a reconnect stays quiet.
                client.call("v1/sound.play", { event: "desktop-login", once: true });
            } else {
                client.failPending();
            }
        }
    }

    Socket {
        id: slowSock
        path: client.sockPath

        parser: SplitParser {
            splitMarker: "\n"
            onRead: function(line) {
                client.handleLine(line);
            }
        }

        onConnectionStateChanged: {
            if (!slowSock.connected) {
                client.failSlow();
            } else if (client._slowQueue !== "") {
                slowSock.write(client._slowQueue);
                slowSock.flush();
                client._slowQueue = "";
            }
        }
        // A connection that never opened changes no state.
        onError: if (!slowSock.connected) client.failSlow()
    }

    Timer {
        interval: 1500
        running: !sock.connected
        repeat: true
        onTriggered: sock.connected = true
    }
}
