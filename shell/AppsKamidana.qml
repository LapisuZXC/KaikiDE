import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Services.SystemTray

// The apps hub as a kamidana, a household shrine shelf: the background apps
// hang as ema, wooden votive plaques, on a sacred rope; the workspaces stand
// below as torii gates holding their windows. The paranormal layout, the
// pair of the notification talismans.
FocusWalk {
    id: shelf

    required property var hub
    board: true

    readonly property color wood: Qt.tint(Qt.darker(kaiki.warn, 2.6), Qt.rgba(kaiki.bg2.r, kaiki.bg2.g, kaiki.bg2.b, 0.35))
    readonly property color rope: Qt.tint(kaiki.warn, Qt.rgba(kaiki.muted.r, kaiki.muted.g, kaiki.muted.b, 0.45))

    // The menu open for a plaque, and where.
    property var menuItem: null
    property point menuAt: Qt.point(0, 0)
    // The plaque it hangs from, which gets the keyboard back.
    property Item menuFrom: null

    // The name on a plaque reads on the wood of every theme.
    readonly property color woodInk: kaiki.readable(Qt.tint(kaiki.fg0, Qt.rgba(kaiki.warn.r, kaiki.warn.g, kaiki.warn.b, 0.2)), ["#ffffff", "#000000"], [wood, Qt.lighter(wood, 1.25)])
    // The streamers are white paper, also where the text is dark.
    readonly property color paper: kaiki.themeVariant === "light" ? kaiki.accent1Fg : Qt.tint(kaiki.fg0, Qt.rgba(kaiki.warn.r, kaiki.warn.g, kaiki.warn.b, 0.15))

    function openMenu(item, plaque) {
        if (!item.hasMenu) return;
        const p = plaque.mapToItem(shelf, 0, plaque.height + 4);
        menuAt = p;
        menuFrom = plaque;
        menuItem = item;
    }

    // Esc closes an open menu before the hub.
    Keys.onEscapePressed: event => {
        if (menuItem !== null) menuItem = null;
        else event.accepted = false;
    }
    Keys.onPressed: event => { if (menuItem === null && walkKey(event)) event.accepted = true; }
    focus: true

    // A menu whose app quit goes with it.
    Connections {
        target: shelf.hub
        function onTrayItemsChanged() {
            if (shelf.menuItem !== null && shelf.hub.trayItems.indexOf(shelf.menuItem) < 0) shelf.menuItem = null;
        }
    }

    Flickable {
        anchors.fill: parent
        // An open menu is placed in the shelf's coordinates: no scrolling under it.
        interactive: shelf.menuItem === null
        contentHeight: col.implicitHeight
        clip: true
        boundsBehavior: Flickable.StopAtBounds

        ColumnLayout {
            id: col
            width: parent.width
            spacing: 6

            RowLayout {
                Layout.fillWidth: true
                spacing: 10
                Text { text: "神棚"; color: shelf.kaiki.accent2; font.family: shelf.kaiki.fontCJK; font.pixelSize: 20 }
                Text { text: "Apps"; color: shelf.kaiki.fg0; font.family: shelf.kaiki.fontUI; font.pixelSize: 15; font.bold: true }
                Text {
                    Layout.fillWidth: true
                    text: shelf.hub.trayItems.length + " in the background · " + shelf.hub.snapshot.count + " windows"
                    color: shelf.kaiki.noteColor
                    font.family: shelf.kaiki.fontUI
                    font.pixelSize: 11
                    elide: Text.ElideRight
                }
                SettingButton {
                    kaiki: shelf.kaiki
                    implicitHeight: 26
                    padding: 8
                    label: "✕"
                    danger: true
                    onClicked: shelf.hub.setShown(false)
                }
            }

            Section { kanji: "裏"; label: "in the background" }

            // The rope and the plaques hanging from it.
            Item {
                Layout.fillWidth: true
                implicitHeight: plaques.implicitHeight + 22

                Rectangle {
                    x: -4; y: 12
                    width: parent.width + 8; height: 4; radius: 2
                    color: shelf.rope
                    opacity: 0.8
                }
                // Shide, the zigzag paper streamers tied to the rope.
                Repeater {
                    model: [0.08, 0.5, 0.92]
                    Shide { required property real modelData; x: parent.width * modelData - 6; y: 14 }
                }

                Flow {
                    id: plaques
                    y: 12
                    width: parent.width
                    spacing: 6
                    Repeater {
                        model: shelf.hub.trayItems
                        Ema { required property var modelData; required property int index; item: modelData; tilt: index % 2 ? 2 : -2 }
                    }
                }

                Text {
                    visible: shelf.hub.trayItems.length === 0
                    anchors { horizontalCenter: parent.horizontalCenter; top: parent.top; topMargin: 28 }
                    text: "Nothing runs in the background."
                    color: shelf.kaiki.noteColor
                    font.family: shelf.kaiki.fontUI
                    font.pixelSize: 11
                }
            }

            Section { kanji: "門"; label: "windows by workspace" }

            Text {
                visible: shelf.hub.windowsUnavailable
                Layout.fillWidth: true
                text: "Windows need Hyprland and kaikid."
                color: shelf.kaiki.noteColor
                font.family: shelf.kaiki.fontUI
                font.pixelSize: 11
            }

            GridLayout {
                visible: !shelf.hub.windowsUnavailable
                Layout.fillWidth: true
                columns: 5
                columnSpacing: 8
                rowSpacing: 8
                Repeater {
                    model: shelf.hub.snapshot.workspaces
                    Gate { required property var modelData; ws: modelData }
                }
            }

            Text {
                Layout.fillWidth: true
                Layout.topMargin: 4
                text: "Click or Enter opens a plaque, goes to a gate or to a window. Right click or M is a plaque's menu, middle click or Delete closes a window. Arrows move, Esc closes."
                wrapMode: Text.WordWrap
                color: shelf.kaiki.noteColor
                font.family: shelf.kaiki.fontUI
                font.pixelSize: 11
            }
        }
    }

    // A click anywhere else closes the menu.
    MouseArea {
        anchors.fill: parent
        visible: shelf.menuItem !== null
        onClicked: shelf.menuItem = null
    }
    AppsMenu {
        id: menu
        visible: shelf.menuItem !== null
        // Only what shows can take the keyboard, so not from menuItem itself.
        onVisibleChanged: {
            if (visible) forceActiveFocus();
            else if (shelf.menuFrom) shelf.menuFrom.forceActiveFocus();
        }
        // Kept inside the hub: below the plaque when it fits, else lifted. A
        // binding, since the entries arrive over D-Bus after it opens.
        x: Math.max(0, Math.min(shelf.menuAt.x, shelf.width - width))
        y: Math.max(0, Math.min(shelf.menuAt.y, shelf.height - height))
        kaiki: shelf.kaiki
        maxHeight: shelf.height
        menu: shelf.menuItem ? shelf.menuItem.menu : null
        onDone: { shelf.menuItem = null; shelf.hub.setShown(false); }
    }

    component Section: RowLayout {
        property string kanji
        property string label
        Layout.fillWidth: true
        Layout.topMargin: 8
        spacing: 8
        Text { text: parent.kanji; color: shelf.kaiki.accent2; font.family: shelf.kaiki.fontCJK; font.pixelSize: 15 }
        Text { textFormat: Text.PlainText; text: parent.label.toUpperCase(); color: shelf.kaiki.noteColor; font.family: shelf.kaiki.fontUI; font.pixelSize: 11; font.letterSpacing: 1 }
        Rectangle { Layout.fillWidth: true; height: 1; color: shelf.kaiki.borderIn }
    }

    component Shide: Canvas {
        readonly property color paper: shelf.paper
        onPaperChanged: requestPaint()
        width: 12; height: 24
        opacity: 0.85
        onPaint: {
            const c = getContext("2d");
            c.reset();
            c.fillStyle = shelf.paper;
            c.beginPath();
            c.moveTo(0, 0); c.lineTo(12, 0); c.lineTo(12, 7); c.lineTo(5, 7); c.lineTo(5, 14);
            c.lineTo(12, 14); c.lineTo(12, 24); c.lineTo(0, 24); c.lineTo(0, 17); c.lineTo(7, 17);
            c.lineTo(7, 10); c.lineTo(0, 10);
            c.closePath();
            c.fill();
            // White on a light board needs an edge.
            if (shelf.kaiki.themeVariant !== "light") return;
            c.strokeStyle = shelf.rope;
            c.stroke();
        }
    }

    // One background app: a plaque on a string.
    component Ema: Item {
        id: ema
        property var item
        property real tilt: 0
        readonly property bool settingFocusable: true
        readonly property bool lit: hover.hovered || activeFocus
        Keys.onPressed: event => {
            const enter = event.key === Qt.Key_Return || event.key === Qt.Key_Enter;
            if (event.key === Qt.Key_Menu || shelf.kaiki.shortcutKey(event) === Qt.Key_M || (enter && (event.modifiers & Qt.ShiftModifier))) shelf.openMenu(item, ema);
            else if (!enter) return;
            else if (!event.isAutoRepeat && !shelf.hub.activate(item)) shelf.openMenu(item, ema);
            event.accepted = true;
        }
        width: 66
        height: 92
        transformOrigin: Item.Top
        rotation: lit ? 0 : tilt
        Behavior on rotation { NumberAnimation { duration: shelf.kaiki.ms(220); easing.type: Easing.OutBack } }

        Rectangle { x: ema.width / 2; y: 0; width: 1; height: 12; color: shelf.rope }

        Canvas {
            id: board
            y: 8
            width: ema.width
            height: 80
            readonly property color fill: ema.lit ? Qt.lighter(shelf.wood, 1.25) : shelf.wood
            onFillChanged: requestPaint()
            onPaint: {
                const c = getContext("2d");
                c.reset();
                c.fillStyle = fill;
                c.beginPath();
                c.moveTo(width / 2, 0); c.lineTo(width, 14); c.lineTo(width, height - 5);
                c.quadraticCurveTo(width, height, width - 5, height); c.lineTo(5, height);
                c.quadraticCurveTo(0, height, 0, height - 5); c.lineTo(0, 14);
                c.closePath();
                c.fill();
            }
        }
        Column {
            anchors.horizontalCenter: parent.horizontalCenter
            y: 30
            spacing: 4
            AppIcon {
                anchors.horizontalCenter: parent.horizontalCenter
                kaiki: shelf.kaiki
                source: shelf.hub.trayIcon(ema.item)
                label: shelf.hub.itemName(ema.item)
                size: 30
            }
            Text {
                width: ema.width - 6
                horizontalAlignment: Text.AlignHCenter
                textFormat: Text.PlainText
                text: shelf.hub.itemName(ema.item)
                color: shelf.woodInk
                font.family: shelf.kaiki.fontUI
                font.pixelSize: 11
                elide: Text.ElideRight
            }
        }
        Rectangle {
            visible: ema.activeFocus
            y: 20
            width: ema.width
            height: 68
            radius: shelf.kaiki.corner(5)
            color: "transparent"
            border.width: 2
            border.color: shelf.kaiki.accent1
        }
        // The app asks for attention.
        Rectangle {
            visible: ema.item.status === Status.NeedsAttention
            x: ema.width - 14; y: 26
            width: 7; height: 7; radius: 4
            color: shelf.kaiki.err
        }
        // MouseAreas, not TapHandlers: a TapHandler only grabs passively,
        // so the one under it would fire on the same click.
        MouseArea {
            id: hover
            readonly property bool hovered: containsMouse
            anchors.fill: parent
            hoverEnabled: true
            acceptedButtons: Qt.LeftButton | Qt.RightButton
            cursorShape: Qt.PointingHandCursor
            onClicked: mouse => {
                if (mouse.button === Qt.RightButton || !shelf.hub.activate(ema.item)) shelf.openMenu(ema.item, ema);
            }
        }
    }

    // One workspace: a gate and the windows in it.
    component Gate: Rectangle {
        id: gate
        property var ws
        readonly property bool here: ws.id === shelf.hub.snapshot.active
        Layout.fillWidth: true
        Layout.preferredWidth: 1
        // As high as its windows need, and its neighbours with it.
        Layout.fillHeight: true
        implicitHeight: Math.max(90, 30 + icons.implicitHeight + 26)
        radius: shelf.kaiki.corner(9)
        color: here ? Qt.tint(shelf.kaiki.bg1, Qt.rgba(shelf.kaiki.accent2.r, shelf.kaiki.accent2.g, shelf.kaiki.accent2.b, 0.08)) : shelf.kaiki.bg1
        border.width: 1
        border.color: here ? shelf.kaiki.accent2 : (gateArea.containsMouse && ws.id > 0 ? shelf.kaiki.accent1 : shelf.kaiki.borderIn)
        Behavior on border.color { ColorAnimation { duration: shelf.kaiki.hoverMs } }

        // The torii: two crossbeams over the gate.
        Rectangle { x: 6; y: 5; width: gate.width - 12; height: 3; radius: 2; color: shelf.kaiki.accent2; opacity: 0.7 }
        Rectangle { x: 10; y: 10; width: gate.width - 20; height: 2; color: shelf.kaiki.accent2; opacity: 0.45 }
        Text {
            anchors { right: parent.right; top: parent.top; rightMargin: 7; topMargin: 14 }
            textFormat: Text.PlainText
            text: gate.ws.id > 0 ? gate.ws.id : gate.ws.name
            color: shelf.kaiki.noteColor
            font.family: shelf.kaiki.fontUI
            font.pixelSize: 11
        }

        // The focus stop of the gate itself is its lintel: the windows under it
        // are stops of their own.
        Item {
            id: lintel
            readonly property bool settingFocusable: gate.ws.id > 0
            width: parent.width
            height: 28
            Keys.onPressed: event => {
                if (event.key !== Qt.Key_Return && event.key !== Qt.Key_Enter && event.key !== Qt.Key_Space) return;
                shelf.hub.switchTo(gate.ws.id);
                event.accepted = true;
            }
        }
        SettingFocusRing {
            kaiki: shelf.kaiki
            visible: lintel.activeFocus
        }

        // Under the window icons, which take their own clicks.
        MouseArea {
            id: gateArea
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: gate.ws.id > 0 ? Qt.PointingHandCursor : Qt.ArrowCursor
            onClicked: if (gate.ws.id > 0) shelf.hub.switchTo(gate.ws.id)
        }

        Flow {
            id: icons
            anchors { left: parent.left; right: parent.right; top: parent.top; topMargin: 30; leftMargin: 6; rightMargin: 6 }
            spacing: 4
            Repeater {
                model: gate.ws.windows
                AppIcon {
                    id: windowIcon
                    required property var modelData
                    readonly property bool settingFocusable: true
                    readonly property bool dismissable: true
                    Keys.onPressed: event => {
                        if (event.isAutoRepeat) return;
                        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) shelf.hub.focusWindow(modelData.address);
                        else if (event.key === Qt.Key_Delete) shelf.hub.closeWindow(modelData.address);
                        else return;
                        event.accepted = true;
                    }
                    kaiki: shelf.kaiki
                    source: shelf.hub.windowIcon(modelData.class)
                    label: modelData.class
                    size: 24
                    opacity: winArea.containsMouse || activeFocus ? 1 : 0.85
                    Rectangle {
                        visible: windowIcon.activeFocus
                        anchors.fill: parent
                        anchors.margins: -2
                        z: 1
                        radius: shelf.kaiki.corner(6)
                        color: "transparent"
                        border.width: 2
                        border.color: shelf.kaiki.accent1
                    }
                    MouseArea {
                        id: winArea
                        anchors.fill: parent
                        hoverEnabled: true
                        acceptedButtons: Qt.LeftButton | Qt.MiddleButton
                        cursorShape: Qt.PointingHandCursor
                        onClicked: mouse => {
                            if (mouse.button === Qt.MiddleButton) shelf.hub.closeWindow(windowIcon.modelData.address);
                            else shelf.hub.focusWindow(windowIcon.modelData.address);
                        }
                    }
                }
            }
        }
        Text {
            visible: gate.ws.windows.length === 0
            anchors.centerIn: parent
            anchors.verticalCenterOffset: 6
            text: "空"
            color: shelf.kaiki.borderIn
            font.family: shelf.kaiki.fontCJK
            font.pixelSize: 20
        }
        Text {
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 6 }
            horizontalAlignment: Text.AlignHCenter
            textFormat: Text.PlainText
            text: shelf.hub.workspaceTitle(gate.ws)
            color: shelf.kaiki.noteColor
            font.family: shelf.kaiki.fontUI
            font.pixelSize: 11
            elide: Text.ElideRight
        }
    }
}
