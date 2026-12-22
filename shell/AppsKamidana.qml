import QtQuick
import QtQuick.Layouts
import Quickshell
import Quickshell.Services.SystemTray

// The apps hub as a kamidana, a household shrine shelf: the background apps
// hang as ema, wooden votive plaques, on a sacred rope; the workspaces stand
// below as torii gates holding their windows. The paranormal layout, the
// pair of the notification talismans.
Item {
    id: shelf

    required property var hub
    required property var kaiki

    readonly property color wood: Qt.tint(Qt.darker(kaiki.warn, 2.6), Qt.rgba(kaiki.bg2.r, kaiki.bg2.g, kaiki.bg2.b, 0.35))
    readonly property color rope: Qt.tint(kaiki.warn, Qt.rgba(kaiki.muted.r, kaiki.muted.g, kaiki.muted.b, 0.45))

    // The menu open for a plaque, and where.
    property var menuItem: null
    property point menuAt: Qt.point(0, 0)

    function openMenu(item, plaque) {
        if (!item.hasMenu) return;
        const p = plaque.mapToItem(shelf, 0, plaque.height + 4);
        menuAt = Qt.point(Math.max(0, Math.min(p.x, shelf.width - menu.implicitWidth)), p.y);
        menuItem = item;
    }

    Flickable {
        anchors.fill: parent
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
                    color: shelf.kaiki.muted
                    font.family: shelf.kaiki.fontUI
                    font.pixelSize: 10
                    elide: Text.ElideRight
                }
                NotificationLink { kaiki: shelf.kaiki; text: "✕"; color: shelf.kaiki.muted; font.pixelSize: 13; onClicked: shelf.hub.setShown(false) }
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
                    color: shelf.kaiki.muted
                    font.family: shelf.kaiki.fontUI
                    font.pixelSize: 11
                }
            }

            Section { kanji: "門"; label: "windows by workspace" }

            GridLayout {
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
                text: "Click a plaque to open the app, right click for its menu. Click a gate to go there, a window to focus it, middle click to close it."
                wrapMode: Text.WordWrap
                color: shelf.kaiki.muted
                font.family: shelf.kaiki.fontUI
                font.pixelSize: 10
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
        x: shelf.menuAt.x
        y: shelf.menuAt.y
        kaiki: shelf.kaiki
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
        Text { text: parent.label.toUpperCase(); color: shelf.kaiki.muted; font.family: shelf.kaiki.fontUI; font.pixelSize: 10; font.letterSpacing: 1 }
        Rectangle { Layout.fillWidth: true; height: 1; color: shelf.kaiki.borderIn }
    }

    component Shide: Canvas {
        width: 12; height: 24
        opacity: 0.85
        onPaint: {
            const c = getContext("2d");
            c.reset();
            c.fillStyle = Qt.tint(shelf.kaiki.fg0, Qt.rgba(shelf.kaiki.warn.r, shelf.kaiki.warn.g, shelf.kaiki.warn.b, 0.15));
            c.beginPath();
            c.moveTo(0, 0); c.lineTo(12, 0); c.lineTo(12, 7); c.lineTo(5, 7); c.lineTo(5, 14);
            c.lineTo(12, 14); c.lineTo(12, 24); c.lineTo(0, 24); c.lineTo(0, 17); c.lineTo(7, 17);
            c.lineTo(7, 10); c.lineTo(0, 10);
            c.closePath();
            c.fill();
        }
    }

    // One background app: a plaque on a string.
    component Ema: Item {
        id: ema
        property var item
        property real tilt: 0
        width: 66
        height: 92
        transformOrigin: Item.Top
        rotation: hover.hovered ? 0 : tilt
        Behavior on rotation { NumberAnimation { duration: shelf.kaiki.ms(220); easing.type: Easing.OutBack } }

        Rectangle { x: ema.width / 2; y: 0; width: 1; height: 12; color: shelf.rope }

        Canvas {
            id: board
            y: 8
            width: ema.width
            height: 80
            readonly property color fill: hover.hovered ? Qt.lighter(shelf.wood, 1.25) : shelf.wood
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
            Image {
                anchors.horizontalCenter: parent.horizontalCenter
                source: ema.item.icon
                sourceSize: Qt.size(30, 30)
                width: 30; height: 30
            }
            Text {
                width: ema.width - 6
                horizontalAlignment: Text.AlignHCenter
                text: ema.item.tooltipTitle || ema.item.title || ema.item.id
                color: Qt.tint(shelf.kaiki.fg0, Qt.rgba(shelf.kaiki.warn.r, shelf.kaiki.warn.g, shelf.kaiki.warn.b, 0.2))
                font.family: shelf.kaiki.fontUI
                font.pixelSize: 9
                elide: Text.ElideRight
            }
        }
        // The app asks for attention.
        Rectangle {
            visible: ema.item.status === Status.NeedsAttention
            x: ema.width - 14; y: 26
            width: 7; height: 7; radius: 4
            color: shelf.kaiki.err
        }
        HoverHandler { id: hover; cursorShape: Qt.PointingHandCursor }
        TapHandler {
            acceptedButtons: Qt.LeftButton
            onTapped: if (!shelf.hub.activate(ema.item)) shelf.openMenu(ema.item, ema)
        }
        TapHandler {
            acceptedButtons: Qt.RightButton
            onTapped: shelf.openMenu(ema.item, ema)
        }
    }

    // One workspace: a gate and the windows in it.
    component Gate: Rectangle {
        id: gate
        property var ws
        readonly property bool here: ws.id === shelf.hub.snapshot.active
        Layout.fillWidth: true
        Layout.preferredWidth: 1
        implicitHeight: 90
        radius: 9
        color: here ? Qt.tint(shelf.kaiki.bg1, Qt.rgba(shelf.kaiki.accent2.r, shelf.kaiki.accent2.g, shelf.kaiki.accent2.b, 0.08)) : shelf.kaiki.bg1
        border.width: 1
        border.color: here ? shelf.kaiki.accent2 : (gateHover.hovered ? shelf.kaiki.accent1 : shelf.kaiki.borderIn)
        Behavior on border.color { ColorAnimation { duration: shelf.kaiki.hoverMs } }

        // The torii: two crossbeams over the gate.
        Rectangle { x: 6; y: 5; width: gate.width - 12; height: 3; radius: 2; color: shelf.kaiki.accent2; opacity: 0.7 }
        Rectangle { x: 10; y: 10; width: gate.width - 20; height: 2; color: shelf.kaiki.accent2; opacity: 0.45 }
        Text {
            anchors { right: parent.right; top: parent.top; rightMargin: 7; topMargin: 14 }
            text: gate.ws.id > 0 ? gate.ws.id : gate.ws.name
            color: shelf.kaiki.muted
            font.family: shelf.kaiki.fontUI
            font.pixelSize: 10
        }

        HoverHandler { id: gateHover; cursorShape: Qt.PointingHandCursor }
        TapHandler { enabled: gate.ws.id > 0; onTapped: shelf.hub.switchTo(gate.ws.id) }

        Flow {
            anchors { left: parent.left; right: parent.right; top: parent.top; topMargin: 30; leftMargin: 6; rightMargin: 6 }
            spacing: 4
            Repeater {
                model: gate.ws.windows
                Image {
                    required property var modelData
                    source: shelf.hub.windowIcon(modelData.class)
                    sourceSize: Qt.size(24, 24)
                    width: 24; height: 24
                    opacity: winHover.hovered ? 1 : 0.9
                    HoverHandler { id: winHover; cursorShape: Qt.PointingHandCursor }
                    TapHandler { acceptedButtons: Qt.LeftButton; onTapped: shelf.hub.focusWindow(parent.modelData.address) }
                    TapHandler { acceptedButtons: Qt.MiddleButton; onTapped: shelf.hub.closeWindow(parent.modelData.address) }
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
            text: shelf.hub.workspaceTitle(gate.ws)
            color: shelf.kaiki.muted
            font.family: shelf.kaiki.fontUI
            font.pixelSize: 9
            elide: Text.ElideRight
        }
    }
}
