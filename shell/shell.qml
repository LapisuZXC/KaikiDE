import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Io

ShellRoot {
    id: root

    property string activePanel: ""
    readonly property alias kaikiClient: kaiki

    readonly property var panelMeta: ({
        calendar:  { title: "Calendar & Pomodoro", width: 840, height: 520, source: "CalendarPanel.qml" },
        settings:  { title: "Settings",            mark: "設定", width: 900, height: 620, source: "SettingsHub.qml" },
        theme:     { title: "Theme Selector",      width: 480, height: 440, source: "ThemePanel.qml" },
        keybinds:  { title: "Keybind Reference",   mark: "早見表", width: 1040, height: 736, source: "KeybindsPanel.qml" },
        clip:      { title: "Clipboard History",   width: 680, height: 460, source: "ClipPanel.qml" }
    })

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
    }

    // With a section this is what a section's keybind runs: it closes the hub
    // only when that section is the one showing, and switches to it otherwise.
    function togglePanel(panel, section) {
        var alias = panelAliases[panel];
        if (alias) {
            panel = alias.panel;
            section = alias.section;
        }
        var showing = activePanel === panel && (!section || panel !== "settings" || settingsSection === section);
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

    NotificationCenter {
        id: notifications
        kaiki: root.kaikiClient
        onSettingsRequested: root.openPanel("settings", "notifications")
    }

    // The settings hub's link to the per-app rules, which stay in the
    // notification hub. The drawer takes the keyboard, so the panel closes.
    function openNotificationRules() {
        activePanel = "";
        notifications.showTab("rules");
    }

    AppsHub {
        kaiki: root.kaikiClient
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

        Rectangle {
            id: card
            anchors.fill: parent
            radius: kaiki.uiRadius
            color: kaiki.bg1
            border.width: kaiki.uiBorderWidth
            border.color: Qt.tint(kaiki.borderIn, Qt.rgba(kaiki.accent1.r, kaiki.accent1.g, kaiki.accent1.b, 0.35))
            clip: true

            ColumnLayout {
                anchors.fill: parent
                // Clear of a wide border and of the corner's curve, which
                // cuts 0.3 of the radius off a square corner.
                anchors.margins: Math.max(16, Math.ceil(kaiki.uiBorderWidth + 0.3 * kaiki.uiRadius) + 4)
                spacing: 12

                Item {
                    Layout.fillWidth: true
                    implicitHeight: headerRow.implicitHeight

                    MouseArea {
                        anchors.fill: parent
                        acceptedButtons: Qt.LeftButton
                        cursorShape: Qt.SizeAllCursor
                        onPressed: win.startSystemMove()
                    }

                    RowLayout {
                        id: headerRow
                        anchors.fill: parent
                        spacing: 10

                        StyleMark {
                            kaiki: root.kaikiClient
                            word: win.meta.mark || ""
                            font.pixelSize: 18
                        }

                        Text {
                            text: win.meta.title
                            color: kaiki.fg0
                            font.family: kaiki.fontUI
                            font.pixelSize: 16
                            font.bold: true
                            Layout.fillWidth: true
                        }

                        Rectangle {
                            visible: kaiki.themeShort !== ""
                            color: kaiki.bg2
                            border.width: 1
                            border.color: kaiki.borderIn
                            radius: kaiki.corner(8)
                            implicitWidth: themeBadgeTxt.implicitWidth + 16
                            implicitHeight: 26

                            Text {
                                id: themeBadgeTxt
                                anchors.centerIn: parent
                                textFormat: Text.PlainText
                                text: (kaiki.themeGlyph ? kaiki.themeGlyph + " " : "") + kaiki.themeLabel
                                color: kaiki.accent1
                                font.family: kaiki.fontUI
                                font.pixelSize: 11
                                font.bold: true
                            }
                        }

                        Rectangle {
                            width: 28
                            height: 28
                            radius: kaiki.corner(8)
                            color: closeMouse.containsMouse ? kaiki.err : kaiki.bg2
                            Behavior on color { ColorAnimation { duration: kaiki.hoverMs } }
                            border.width: 1
                            border.color: kaiki.borderIn

                            Text {
                                anchors.centerIn: parent
                                text: "✕"
                                color: closeMouse.containsMouse ? kaiki.accent1Fg : kaiki.fg1
                                Behavior on color { ColorAnimation { duration: kaiki.hoverMs } }
                                font.pixelSize: 13
                                font.bold: true
                            }

                            MouseArea {
                                id: closeMouse
                                anchors.fill: parent
                                hoverEnabled: true
                                cursorShape: Qt.PointingHandCursor
                                onClicked: root.activePanel = ""
                            }
                        }
                    }
                }

                Rectangle {
                    Layout.fillWidth: true
                    height: 1
                    color: kaiki.borderIn
                }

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
        }

        Shortcut {
            sequence: "Escape"
            enabled: win.visible
            onActivated: root.activePanel = ""
        }
    }
}
