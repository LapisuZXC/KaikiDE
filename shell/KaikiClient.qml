import QtQuick
import Quickshell
import Quickshell.Io

Scope {
    id: client

    property bool connected: sock.connected
    property string sockPath: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/kaiki.sock"

    // Reactive theme palette (defaults match kage dark until v1/theme.current loads)
    property string themeId: "kage"
    property string themeShort: "KGE"
    property string themeLabel: "Kage · Obsidian Monochrome"
    property string themeVariant: "dark"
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
    property int uiRadius: 14
    property int uiBorderWidth: 1
    property real uiGlowIntensity: 0.16
    property string uiLayout: "glass"
    property string fontUI: "JetBrainsMono Nerd Font"
    property string fontMono: "JetBrainsMono Nerd Font"
    property string fontCJK: "Noto Sans CJK JP"
    property int fontSize: 10
    property var themeClock: ({ style: "editorial", position: "top-center", size: "L", font: "" })
    property var themeAnim: ({})

    property var themes: []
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
    property var vaults: []
    property var activeVault: ({ name: "", source: "", path: "", daily_folder: "" })
    // kaikid's notification state (ADR-0010); NotificationCenter mirrors it.
    property var notifyState: null
    // The System tab's report: failed units and .pacnew files.
    property var notifySystem: ({ failed: [], pacnew: [], unanswered: [] })
    // What v1/notify.settings answers (notifications.json): the popups follow
    // it and the settings hub edits it. These are kaikid's defaults, in
    // force until it answers.
    property var notifySettings: ({
        layout: "talismans", history: true, popup: { low_ms: 4000, normal_ms: 7000, max: 4 },
        defaults: { layout: "talismans", history: true, popup: { low_ms: 4000, normal_ms: 7000, max: 4 } },
        layouts: ["talismans", "stacks"],
        ranges: { popup_ms: { min: 1000, max: 60000 }, popup_max: { min: 1, max: 6 } }
    })

    property int _nextId: 1
    property var _pending: ({})

    signal eventReceived(string topic, string eventType, var data)

    function call(method, params, cb) {
        if (!sock.connected) {
            if (cb) cb(null, { message: "kaiki.sock disconnected" });
            return;
        }
        var id = client._nextId;
        client._nextId = id + 1;
        if (cb) {
            client._pending[id] = cb;
        }
        var payload = { jsonrpc: "2.0", id: id, method: method };
        if (params !== undefined && params !== null) {
            payload.params = params;
        }
        sock.write(JSON.stringify(payload) + "\n");
        sock.flush();
    }

    // The connection went with calls still open: each caller hears that no
    // answer will come. The map is emptied first, since a callback may call.
    function failPending() {
        const calls = client._pending;
        client._pending = ({});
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
        refreshTheme();
        refreshThemes();
        refreshPomodoro();
        refreshAnim();
        refreshOverlay();
        refreshVaults();
        refreshNotify();
        refreshDesktop();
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
            var cb = client._pending[msg.id];
            if (cb) {
                delete client._pending[msg.id];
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
                client.call("v1/subscribe", {
                    topics: ["theme", "pomodoro", "calendar", "assets", "anim", "overlay", "notify", "sound", "desktop"]
                }, function() {
                    if (sock.connected) client.refreshAll();
                });
                // The login sound. kaikid plays it once per login session,
                // so a restarted shell or a reconnect stays quiet.
                client.call("v1/sound.play", { event: "desktop-login", once: true });
            } else {
                client.failPending();
            }
        }
    }

    Timer {
        interval: 1500
        running: !sock.connected
        repeat: true
        onTriggered: sock.connected = true
    }
}
