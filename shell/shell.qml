import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Io

ShellRoot {
    id: root

    property string activePanel: ""
    readonly property alias kaikiClient: kaiki

    // The windows and settings sections of the parts that are on.
    readonly property Slots slots: Slots { kaiki: root.kaikiClient }
    readonly property var panelMeta: slots.panels
    // A part that is switched off takes its open window along.
    onPanelMetaChanged: if (activePanel !== "" && !panelMeta[activePanel]) activePanel = ""

    // The settings hub's section, kept here because the hub itself is
    // unloaded when it closes: it reopens on the section last used.
    property string settingsSection: "wallpapers"
    // The open tab of the keybind board, kept while the shell runs.
    property string keybindsGroup: ""

    // Panel names the IPC took before: the settings hub was `wallpaper`, and
    // keybinds, bar configs and scripts that call it by that name keep working.
    readonly property var panelAliases: ({
        wallpaper: { panel: "settings", section: "wallpapers" }
    })

    function openPanel(panel, section) {
        var alias = panelAliases[panel];
        if (alias) {
            panel = alias.panel;
            section = alias.section;
        }
        if (!panelMeta[panel]) return;
        if (panel === "settings" && section) settingsSection = section;
        activePanel = panel;
        launcher.hide();
    }

    // With a section this is what a section's keybind runs: it closes the hub
    // only when that section is the one showing, and switches to it otherwise.
    function togglePanel(panel, section) {
        var alias = panelAliases[panel];
        if (alias) {
            panel = alias.panel;
            section = alias.section;
        }
        // Under the launcher nothing shows: the panel is asked for, not sent away.
        var showing = !launcher.open && activePanel === panel && (!section || panel !== "settings" || settingsSection === section);
        if (showing) activePanel = "";
        else openPanel(panel, section);
    }

    KaikiClient {
        id: kaiki
    }

    DesktopClockOverlay {
        kaiki: root.kaikiClient
    }

    OsdOverlay {
        kaiki: root.kaikiClient
    }

    LangMenu {
        kaiki: root.kaikiClient
    }

    // It lies over the panels' windows and keeps the keyboard, so whatever opens
    // after it sends it away. What was open before it stays, and waits under it.
    Launcher {
        id: launcher
        kaiki: root.kaikiClient
    }

    LazyLoader {
        id: notifications
        active: root.slots.isOn("notifications")
        NotificationCenter {
            kaiki: root.kaikiClient
            onSettingsRequested: root.openPanel("settings", "notifications")
            onHubOpenChanged: if (hubOpen) launcher.hide()
        }
    }

    // The settings hub's link to the per-app rules, which stay in the
    // notification hub. The drawer takes the keyboard, so the panel closes.
    function openNotificationRules() {
        const center = notifications.item as NotificationCenter;
        if (!center) return;
        activePanel = "";
        center.showTab("rules");
    }

    LazyLoader {
        // Reading the tray makes the shell one for as long as it runs, and apps
        // then hide in it: with the hub off it must not be built even once.
        active: kaiki.featuresSettled && root.slots.isOn("apps-hub")
        AppsHub {
            kaiki: root.kaikiClient
            onShownChanged: if (shown) launcher.hide()
        }
    }

    ShellCalls { kaiki: root.kaikiClient; handler: kaikiIpc }
    IpcHandler {
        id: kaikiIpc
        target: "kaiki"

        function toggle(panel: string): void {
            root.togglePanel(panel, "");
        }

        function open(panel: string): void {
            root.openPanel(panel, "");
        }

        // A separate function, not a second argument of the two above: a call
        // with the wrong number of arguments is refused, and theirs is fixed
        // by every keybind and script written so far.
        function toggleSection(panel: string, section: string): void {
            root.togglePanel(panel, section);
        }

        function close(): void {
            root.activePanel = "";
        }

        function current(): string {
            return root.activePanel;
        }
    }

    FloatingWindow {
        id: win
        visible: root.activePanel !== ""
        property var meta: root.panelMeta[root.activePanel] || ({ title: "", width: 640, height: 440, source: "" })
        // A small or scaled screen may be smaller than the panel: it then
        // takes what the screen has, less some room for the bar and gaps.
        readonly property int panelWidth: screen ? Math.min(meta.width, screen.width - 40) : meta.width
        readonly property int panelHeight: screen ? Math.min(meta.height, screen.height - 80) : meta.height
        implicitWidth: panelWidth
        implicitHeight: panelHeight
        minimumSize: Qt.size(panelWidth, panelHeight)
        maximumSize: Qt.size(panelWidth, panelHeight)
        title: "KaikiDE · " + meta.title
        color: "transparent"

        // Closed by the compositor (killactive), not by Esc or the ✕: without
        // this the panel would still count as open, and the next `kaiki ui`
        // call would do nothing.
        onClosed: root.activePanel = ""
        onVisibleChanged: {
            if (visible) {
                Qt.callLater(function() {
                    if (panelLoader.item) {
                        panelLoader.item.forceActiveFocus();
                    }
                });
            }
        }

        PanelFrame {
            anchors.fill: parent
            kaiki: root.kaikiClient
            title: win.meta.title
            mark: win.meta.mark || ""
            onMoveRequested: win.startSystemMove()
            onCloseRequested: root.activePanel = ""

            Loader {
                id: panelLoader
                focus: true
                Layout.fillWidth: true
                Layout.fillHeight: true
                active: root.activePanel !== ""
                // Initial properties reach the panel at creation, so its bindings never
                // see `kaiki` as null and need no hardcoded fallbacks.
                readonly property string panelSource: win.meta.source
                // True when a panel replaces another in the open window.
                property bool swapping: false
                property string lastSource: ""
                onPanelSourceChanged: {
                    swapping = lastSource !== "" && panelSource !== "";
                    lastSource = panelSource;
                    // Clearing on close keeps a reopen from first rebuilding the last panel.
                    if (panelSource) setSource(panelSource, { kaiki: kaiki, shellRoot: root });
                    else setSource("");
                }
                onLoaded: {
                    if (item) {
                        Qt.callLater(function() { item.forceActiveFocus(); });
                        // Hyprland animates the window opening; only a
                        // swap inside an open window is ours to move.
                        if (panelLoader.swapping) panelIn.restart();
                    }
                }

                // A panel that replaces another fades and rises into the card.
                transform: Translate { id: panelShift }
                // Fade the panel as one picture, not each item through the next.
                layer.enabled: panelIn.running
                ParallelAnimation {
                    id: panelIn
                    NumberAnimation { target: panelLoader; property: "opacity"; from: 0; to: 1; duration: kaiki.ms(220); easing.type: Easing.OutCubic }
                    NumberAnimation { target: panelShift; property: "y"; from: 10; to: 0; duration: kaiki.ms(260); easing.type: Easing.OutCubic }
                }
            }
        }

        Shortcut {
            sequence: "Escape"
            enabled: win.visible
            onActivated: root.activePanel = ""
        }
    }
}
