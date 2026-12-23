import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Services.SystemTray

// The apps hub without decoration, the pair of the plain notification
// stacks: two tabs, the background apps and the open windows, as rows. A
// background app's menu opens inside its row; the filter covers both tabs.
ColumnLayout {
    id: plain

    required property var hub
    required property var kaiki

    property string tab: "bg"
    property string query: ""
    // The row whose menu is open (a tray item).
    property var openItem: null

    spacing: 10

    function matches(...texts) {
        const q = query.trim().toLowerCase();
        return q === "" || texts.some(t => (t || "").toLowerCase().includes(q));
    }
    function itemName(item) { return hub.itemName(item); }

    // What the filter leaves on the current tab, in order: Enter picks the first.
    readonly property var shownTray: hub.trayItems.filter(i => matches(itemName(i), i.id))
    readonly property var shownWindows: {
        const out = [];
        for (const ws of hub.snapshot.workspaces)
            for (const w of ws.windows)
                if (matches(w.title, w.class)) out.push(w);
        return out;
    }
    function pickFirst() {
        if (tab === "bg" && shownTray.length > 0) {
            if (!hub.activate(shownTray[0])) openItem = shownTray[0];
        } else if (tab === "win" && shownWindows.length > 0) {
            hub.focusWindow(shownWindows[0].address);
        }
    }

    // A menu whose app quit goes with it.
    Connections {
        target: plain.hub
        function onTrayItemsChanged() {
            if (plain.openItem !== null && plain.hub.trayItems.indexOf(plain.openItem) < 0) plain.openItem = null;
        }
    }

    RowLayout {
        Layout.fillWidth: true
        Text { Layout.fillWidth: true; text: "Apps"; color: plain.kaiki.fg0; font.family: plain.kaiki.fontUI; font.pixelSize: 15; font.bold: true }
        NotificationLink { kaiki: plain.kaiki; text: "✕"; color: plain.kaiki.muted; font.pixelSize: 13; onClicked: plain.hub.setShown(false) }
    }

    Rectangle {
        Layout.fillWidth: true
        implicitHeight: 34
        radius: 8
        color: plain.kaiki.bg1
        border.width: 1
        border.color: search.activeFocus ? plain.kaiki.accent1 : plain.kaiki.borderIn
        Behavior on border.color { ColorAnimation { duration: plain.kaiki.hoverMs } }
        RowLayout {
            anchors { fill: parent; leftMargin: 10; rightMargin: 10 }
            spacing: 8
            Text { text: "󰍉"; color: plain.kaiki.muted; font.family: plain.kaiki.fontUI; font.pixelSize: 13 }
            TextInput {
                id: search
                Layout.fillWidth: true
                color: plain.kaiki.fg0
                font.family: plain.kaiki.fontUI
                font.pixelSize: 12
                clip: true
                focus: true
                onTextChanged: plain.query = text
                Keys.onReturnPressed: plain.pickFirst()
                Keys.onEnterPressed: plain.pickFirst()
                Keys.onTabPressed: plain.tab = plain.tab === "bg" ? "win" : "bg"
                Keys.onEscapePressed: text !== "" ? text = "" : plain.hub.setShown(false)
                Text {
                    visible: search.text === ""
                    text: "Filter apps and windows…"
                    color: plain.kaiki.muted
                    font: search.font
                }
            }
        }
    }

    Row {
        spacing: 6
        NotificationChip { kaiki: plain.kaiki; textSize: 11; label: "Background · " + plain.hub.trayItems.length; on: plain.tab === "bg"; onClicked: plain.tab = "bg" }
        NotificationChip { kaiki: plain.kaiki; textSize: 11; label: "Windows · " + plain.hub.snapshot.count; on: plain.tab === "win"; onClicked: plain.tab = "win" }
    }

    Flickable {
        Layout.fillWidth: true
        Layout.fillHeight: true
        contentHeight: rows.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        Column {
            id: rows
            width: parent.width
            spacing: 6

            // Background apps.
            Repeater {
                model: plain.tab === "bg" ? plain.hub.trayItems : []
                Row_ {
                    id: trayRow
                    required property var modelData
                    visible: plain.matches(plain.itemName(modelData), modelData.id)
                    icon: plain.hub.trayIcon(modelData)
                    title: plain.itemName(modelData)
                    detail: modelData.status === Status.NeedsAttention ? "asks for attention" : "running"
                    badge: modelData.status === Status.NeedsAttention
                    action: modelData.hasMenu ? (plain.openItem === modelData ? "menu ▴" : "menu ▾") : ""
                    expanded: plain.openItem === modelData
                    onPicked: if (!plain.hub.activate(modelData)) plain.openItem = modelData
                    onActed: plain.openItem = plain.openItem === modelData ? null : modelData
                    AppsMenu {
                        width: parent.width
                        kaiki: plain.kaiki
                        menu: trayRow.expanded ? trayRow.modelData.menu : null
                        onDone: { plain.openItem = null; plain.hub.setShown(false); }
                    }
                }
            }

            // Windows, under a heading per workspace.
            Repeater {
                model: plain.tab === "win" ? plain.hub.snapshot.workspaces : []
                Column {
                    id: group
                    required property var modelData
                    readonly property var shownWindows: modelData.windows.filter(w => plain.matches(w.title, w.class))
                    readonly property bool here: modelData.id === plain.hub.snapshot.active
                    visible: shownWindows.length > 0
                    width: rows.width
                    spacing: 6
                    RowLayout {
                        width: parent.width
                        spacing: 8
                        Text {
                            textFormat: Text.PlainText
                            text: (group.modelData.id > 0 ? group.modelData.id : group.modelData.name) + (group.here ? " · here" : "")
                            color: group.here ? plain.kaiki.accent1 : plain.kaiki.muted
                            font.family: plain.kaiki.fontUI
                            font.pixelSize: 10
                        }
                        Rectangle { Layout.fillWidth: true; height: 1; color: plain.kaiki.borderIn }
                    }
                    Repeater {
                        model: group.shownWindows
                        Row_ {
                            required property var modelData
                            width: group.width
                            icon: plain.hub.windowIcon(modelData.class)
                            title: modelData.title || modelData.class
                            detail: modelData.class
                            action: "✕"
                            onPicked: plain.hub.focusWindow(modelData.address)
                            onActed: plain.hub.closeWindow(modelData.address)
                        }
                    }
                }
            }

            Text {
                readonly property int total: plain.tab === "bg" ? plain.hub.trayItems.length : plain.hub.snapshot.count
                readonly property int shown: plain.tab === "bg" ? plain.shownTray.length : plain.shownWindows.length
                visible: shown === 0
                width: rows.width
                topPadding: 40
                horizontalAlignment: Text.AlignHCenter
                text: plain.tab === "win" && plain.hub.windowsUnavailable ? "Windows need Hyprland and kaikid."
                    : total > 0 ? "Nothing matches “" + plain.query.trim() + "”."
                    : plain.tab === "bg" ? "Nothing runs in the background." : "No open windows."
                color: plain.kaiki.muted
                font.family: plain.kaiki.fontUI
                font.pixelSize: 11
            }
        }
    }

    // One row: an icon, a title and a detail, and an action on the right.
    // Anything put inside it shows below, when expanded.
    component Row_: Rectangle {
        id: r
        property string icon
        property string title
        property string detail
        property string action
        property bool badge: false
        property bool expanded: false
        default property alias extra: below.data
        signal picked()
        signal acted()
        width: rows.width
        implicitHeight: head.height + (expanded ? below.implicitHeight + 8 : 0)
        radius: 10
        color: rowHover.hovered ? plain.kaiki.bg2 : plain.kaiki.bg1
        border.width: 1
        border.color: rowHover.hovered ? plain.kaiki.borderIn : "transparent"
        Behavior on color { ColorAnimation { duration: plain.kaiki.hoverMs } }
        Item {
            id: head
            width: parent.width
            height: 48
            // Under the row's content, so the action link takes its own clicks
            // (a TapHandler here would fire with it).
            MouseArea {
                id: rowHover
                readonly property bool hovered: containsMouse
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: r.picked()
            }
            RowLayout {
                anchors { fill: parent; leftMargin: 10; rightMargin: 10 }
                spacing: 12
                AppIcon { kaiki: plain.kaiki; source: r.icon; label: r.title; size: 28 }
                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 1
                    Text { textFormat: Text.PlainText; Layout.fillWidth: true; text: r.title; color: plain.kaiki.fg0; font.family: plain.kaiki.fontUI; font.pixelSize: 12; elide: Text.ElideRight }
                    Text { textFormat: Text.PlainText; Layout.fillWidth: true; text: r.detail; color: plain.kaiki.muted; font.family: plain.kaiki.fontUI; font.pixelSize: 10; elide: Text.ElideRight }
                }
                Rectangle {
                    visible: r.badge
                    implicitWidth: 34; implicitHeight: 16; radius: 8
                    color: plain.kaiki.accent1
                    Text { anchors.centerIn: parent; text: "new"; color: plain.kaiki.accent1Fg; font.family: plain.kaiki.fontUI; font.pixelSize: 9 }
                }
                NotificationLink { visible: r.action !== ""; kaiki: plain.kaiki; text: r.action; color: plain.kaiki.muted; onClicked: r.acted() }
            }
        }
        Column {
            id: below
            visible: r.expanded
            x: 8
            y: head.height
            width: parent.width - 16
        }
    }
}
