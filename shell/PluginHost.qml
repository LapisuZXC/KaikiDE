import QtQuick
import QtQuick.Layouts
import Quickshell

// The window of one plugin's panel, a process of its own that `kaiki ui
// plugin:<name>` starts. The shell never loads the plugin's file: an endless
// loop in it stops this window only.
ShellRoot {
    id: root

    readonly property var request: parsed("KAIKI_PLUGIN_PANEL")
    property string problem: ""

    function parsed(name) {
        try {
            return JSON.parse(Quickshell.env(name) || "{}") || {};
        } catch (e) {
            return {};
        }
    }

    function show() {
        if (!request.file) {
            problem = "This window is opened with: kaiki ui plugin:<name>";
            return;
        }
        var url = "file://" + (request.dir + "/" + request.file).split("/").map(encodeURIComponent).join("/");
        var part = Qt.createComponent(url);
        var item = part.status === Component.Ready ? part.createObject(place, { kaiki: api }) : null;
        if (!item) {
            problem = part.errorString() || request.file + " could not be shown";
            return;
        }
        // The panel fills the card, whatever size its file starts with.
        if (item.anchors) item.anchors.fill = place;
        item.forceActiveFocus();
    }

    function readSettings() {
        client.call("v1/plugins.list", null, function(res) {
            var own = res ? res.plugins.filter(function(p) { return p.name === root.request.name; })[0] : null;
            if (own && own.values) api.settings = own.values;
        });
    }

    KaikiClient {
        id: client
        guest: true
        onEventReceived: function(topic) {
            if (topic === "packs") root.readSettings();
        }
    }

    PluginApi {
        id: api
        client: client
        request: root.request
        settings: root.parsed("KAIKI_PLUGIN_SETTINGS")
        onCloseRequested: Qt.quit()
    }

    FloatingWindow {
        id: win
        visible: true
        readonly property int panelWidth: Math.min(root.request.width || 640, screen ? screen.width - 40 : 9999)
        readonly property int panelHeight: Math.min(root.request.height || 440, screen ? screen.height - 80 : 9999)
        implicitWidth: panelWidth
        implicitHeight: panelHeight
        minimumSize: Qt.size(panelWidth, panelHeight)
        maximumSize: Qt.size(panelWidth, panelHeight)
        title: "KaikiDE · " + (root.request.title || "Plugin")
        color: "transparent"
        onClosed: Qt.quit()

        PanelFrame {
            anchors.fill: parent
            kaiki: client
            title: root.request.title || "Plugin"
            onMoveRequested: win.startSystemMove()
            onCloseRequested: Qt.quit()

            FocusScope {
                id: place
                Layout.fillWidth: true
                Layout.fillHeight: true
                focus: true
                clip: true

                Text {
                    visible: text !== ""
                    width: parent.width
                    textFormat: Text.PlainText
                    text: root.problem === "" ? "" : "This plugin's panel cannot be shown.\n\n" + root.problem
                    color: client.err
                    font.family: client.fontUI
                    font.pixelSize: 12
                    wrapMode: Text.Wrap
                }
            }
        }

        Shortcut {
            sequence: "Escape"
            onActivated: Qt.quit()
        }

        Component.onCompleted: root.show()
    }
}
