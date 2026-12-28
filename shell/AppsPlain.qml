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

    // The selection follows its row, not its number: apps and windows come and
    // go while the hub is open. A tray item is its own key, a window its address.
    readonly property var shownRows: tab === "bg" ? shownTray : shownWindows
    property int selected: 0
    property var selectedKey: null
    function keyOf(row) { return !row ? null : (tab === "bg" ? row : row.address); }
    function select(index) {
        selected = Math.max(0, Math.min(index, shownRows.length - 1));
        selectedKey = keyOf(shownRows[selected]);
    }
    function move(by) {
        if (shownRows.length > 0) select((selected + by + shownRows.length) % shownRows.length);
    }
    onShownRowsChanged: {
        const at = shownRows.findIndex(r => keyOf(r) === selectedKey);
        select(at >= 0 ? at : selected);
    }
    function turnTab() {
        openItem = null;
        tab = tab === "bg" ? "win" : "bg";
        select(0);
    }

    function pick(row) {
        if (!row) return;
        if (tab === "win") hub.focusWindow(row.address);
        else if (!hub.activate(row)) openItem = row;
    }

    // An open menu has the keyboard, and gives it back to the filter.
    onOpenItemChanged: if (openItem === null) search.forceActiveFocus()

    // Escape: the open menu first, then the filter, then the hub.
    Keys.onEscapePressed: {
        if (openItem !== null) openItem = null;
        else if (search.text !== "") search.text = "";
        else hub.setShown(false);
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
        SettingButton {
            kaiki: plain.kaiki
            implicitHeight: 26
            padding: 8
            label: "✕"
            danger: true
            onClicked: plain.hub.setShown(false)
        }
    }

    PanelField {
        id: search
        Layout.fillWidth: true
        kaiki: plain.kaiki
        placeholderText: "Filter apps and windows"
        focus: true
        onTextChanged: {
            plain.query = text;
            plain.select(0);
        }
        Keys.onPressed: event => {
            const shift = (event.modifiers & Qt.ShiftModifier) !== 0;
            const row = plain.shownRows[plain.selected];
            switch (event.key) {
            case Qt.Key_Up: plain.move(-1); break;
            case Qt.Key_Down: plain.move(1); break;
            case Qt.Key_Tab:
            case Qt.Key_Backtab: plain.turnTab(); break;
            case Qt.Key_Menu: if (plain.tab === "bg" && row && row.hasMenu) plain.openItem = row; break;
            case Qt.Key_Return:
            case Qt.Key_Enter:
                if (!shift) plain.pick(row);
                else if (plain.tab === "bg" && row && row.hasMenu) plain.openItem = row;
                break;
            case Qt.Key_Delete:
                // Delete alone edits the filter.
                if (!shift || plain.tab !== "win") return;
                if (row && !event.isAutoRepeat) plain.hub.closeWindow(row.address);
                break;
            default: return;
            }
            event.accepted = true;
        }
    }

    Row {
        spacing: 6
        SettingButton { kaiki: plain.kaiki; implicitHeight: 26; label: "Background · " + plain.hub.trayItems.length; on: plain.tab === "bg"; onClicked: if (plain.tab !== "bg") plain.turnTab() }
        SettingButton { kaiki: plain.kaiki; implicitHeight: 26; label: "Windows · " + plain.hub.snapshot.count; on: plain.tab === "win"; onClicked: if (plain.tab !== "win") plain.turnTab() }
    }

    Flickable {
        id: pane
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
                    current: plain.selectedKey === modelData
                    hasMenu: modelData.hasMenu
                    expanded: plain.openItem === modelData
                    onClicked: plain.pick(modelData)
                    onMenuRequested: plain.openItem = plain.openItem === modelData ? null : modelData
                    AppsMenu {
                        // Made with the row, so it takes the keyboard on opening only.
                        visible: trayRow.expanded
                        onVisibleChanged: if (visible) forceActiveFocus()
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
                            color: group.here ? plain.kaiki.accent1 : plain.kaiki.noteColor
                            font.family: plain.kaiki.fontUI
                            font.pixelSize: 11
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
                            current: plain.selectedKey === modelData.address
                            closable: true
                            onClicked: plain.hub.focusWindow(modelData.address)
                            onCloseRequested: plain.hub.closeWindow(modelData.address)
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
                color: plain.kaiki.noteColor
                font.family: plain.kaiki.fontUI
                font.pixelSize: 11
            }
        }
    }

    PanelStatus {
        Layout.fillWidth: true
        kaiki: plain.kaiki
        hint: plain.openItem !== null ? "↑↓ select · Enter choose · ←→ submenu · Esc close the menu"
            : plain.tab === "bg" ? "↑↓ select · Enter open · Shift+Enter menu · Tab windows · Esc close"
            : "↑↓ select · Enter go there · Shift+Del close the window · Tab background · Esc close"
    }

    // One row: an icon, a title and a detail, and its menu or its ✕ on the
    // right. Anything put inside it shows below, when expanded.
    component Row_: PanelRow {
        id: r
        property string icon
        property string title
        property string detail
        property bool closable: false
        property bool badge: false
        property bool expanded: false
        default property alias extra: below.data
        signal closeRequested()
        kaiki: plain.kaiki
        width: rows.width
        implicitHeight: head.height + (expanded ? below.implicitHeight + 8 : 0)
        onCurrentChanged: if (current) showIt()
        function showIt() {
            const top = mapToItem(rows, 0, 0).y;
            if (top < pane.contentY) pane.contentY = top;
            else if (top + height > pane.contentY + pane.height) pane.contentY = top + height - pane.height;
        }
        Item {
            id: head
            width: parent.width
            height: 48
            RowLayout {
                anchors { fill: parent; leftMargin: 10; rightMargin: 10 }
                spacing: 12
                AppIcon { kaiki: plain.kaiki; source: r.icon; label: r.title; size: 28 }
                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 1
                    Text { textFormat: Text.PlainText; Layout.fillWidth: true; text: r.title; color: plain.kaiki.fg0; font.family: plain.kaiki.fontUI; font.pixelSize: 12; elide: Text.ElideRight }
                    Text { textFormat: Text.PlainText; Layout.fillWidth: true; text: r.detail; color: plain.kaiki.noteColor; font.family: plain.kaiki.fontUI; font.pixelSize: 11; elide: Text.ElideRight }
                }
                Rectangle {
                    visible: r.badge
                    implicitWidth: 36; implicitHeight: 18; radius: plain.kaiki.corner(8)
                    color: plain.kaiki.accent1
                    Text { anchors.centerIn: parent; text: "new"; color: plain.kaiki.accent1Fg; font.family: plain.kaiki.fontUI; font.pixelSize: 11 }
                }
                NotificationLink { visible: r.hasMenu; kaiki: plain.kaiki; text: r.expanded ? "menu ▴" : "menu ▾"; color: plain.kaiki.noteColor; onClicked: r.menuRequested() }
                PanelCross { visible: r.closable; kaiki: plain.kaiki; onClicked: r.closeRequested() }
            }
        }
        // Around the menu a click is not one on the row.
        MouseArea {
            visible: r.expanded
            y: head.height
            width: parent.width
            height: parent.height - y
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
