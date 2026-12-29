import QtQuick
import Quickshell
import Quickshell.Wayland

// Popup talismans in the top-right corner. Each one stays for its urgency's
// time (low and normal as notifications.json's "popup" says, critical until
// dismissed, or the sender's own timeout) and pauses while the pointer is
// over it. A popup that times out
// leaves the screen, not the history: the hub still has it.
Scope {
    id: popups

    required property var center
    required property var kaiki

    // kaikid sends the settings already held to their ranges.
    readonly property var settings: kaiki.notifySettings.popup
    readonly property int maxShown: settings.max
    // A lower limit applies to what is on screen too.
    onMaxShownChanged: trim()

    function trim() {
        while (shown.count > maxShown) drop(shown.get(shown.count - 1).nid);
    }

    ListModel {
        id: shown
    }

    // The sender's own timeout wins, critical included; 0 from the sender
    // means never expire (the freedesktop spec), and none means our default.
    function timeoutFor(entry) {
        if (entry.expire > 0) return Math.round(entry.expire * 1000);
        if (entry.expire === 0 || entry.urgency === "critical") return 0;
        return entry.urgency === "low" ? settings.low_ms : settings.normal_ms;
    }

    function indexOf(nid) {
        for (let i = 0; i < shown.count; i++) {
            if (shown.get(i).nid === nid) return i;
        }
        return -1;
    }

    function list(nid) {
        shown.insert(0, { nid: nid, turn: 0 });
        trim();
    }

    // One that was leaving when its replacement came starts anew.
    function relist(nid) {
        unlist(nid);
        list(nid);
    }

    function unlist(nid) {
        const i = indexOf(nid);
        if (i >= 0) shown.remove(i);
    }

    // A popup that leaves the screen: the hub keeps the notification, unless
    // it was transient.
    function drop(nid) {
        unlist(nid);
        center.release(nid);
    }

    Connections {
        target: popups.center

        function onArrived(entry) {
            // An open hub shows everything, so nothing pops up over it.
            if (popups.center.hubOpen) {
                popups.unlist(entry.nid);
                popups.center.release(entry.nid);
                return;
            }
            // A replacement (a download's progress) keeps its popup: making a
            // new one many times a second took half a core.
            const at = popups.indexOf(entry.nid);
            if (at >= 0) {
                shown.move(at, 0, 1);
                shown.setProperty(0, "turn", shown.get(0).turn + 1);
                return;
            }
            popups.list(entry.nid);
        }

        function onRetracted(nid) {
            popups.unlist(nid);
        }

        function onHubOpenChanged() {
            if (!popups.center.hubOpen) return;
            for (let i = shown.count - 1; i >= 0; i--) popups.drop(shown.get(i).nid);
        }

        // Do Not Disturb hides what is on screen too, except critical ones.
        function onDndChanged() {
            if (!popups.center.dnd) return;
            for (let i = shown.count - 1; i >= 0; i--) {
                const e = popups.center.find(shown.get(i).nid);
                if (!e || e.urgency !== "critical") popups.drop(shown.get(i).nid);
            }
        }
    }

    PanelWindow {
        id: win

        visible: shown.count > 0
        color: "transparent"
        anchors { top: true; right: true }
        margins { top: 8; right: 12 }
        implicitWidth: 340
        // What a low screen has no room for is scrolled to; without the limit
        // the oldest popups, buttons included, lie below its edge.
        readonly property int roomBelow: screen ? Math.max(120, screen.height - 80) : 9999
        implicitHeight: Math.max(1, Math.min(roomBelow, column.implicitHeight + 16))
        exclusionMode: ExclusionMode.Normal
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "kaiki-notifications"

        Flickable {
            id: pane
            anchors.fill: parent
            contentHeight: column.implicitHeight + 16
            // Off while everything fits, so that a swipe is the popup's alone.
            interactive: contentHeight > height
            boundsBehavior: Flickable.StopAtBounds
            flickableDirection: Flickable.VerticalFlick
            // Popups leave while the view is scrolled down.
            onContentHeightChanged: returnToBounds()

            Column {
                id: column
                y: 8
                width: parent.width
                spacing: 6

                // The popups below close up when one leaves.
                move: Transition {
                    NumberAnimation { properties: "y"; duration: popups.center.ms(260); easing.type: Easing.OutCubic }
                }

                Repeater {
                    model: shown

                    // A talisman, or a plain card in the stacks layout.
                    Item {
                        id: toast
                        required property int nid
                        // Grows with each replacement.
                        required property int turn
                        onTurnChanged: {
                            if (burning) {
                                Qt.callLater(popups.relist, nid);
                                return;
                            }
                            refresh();
                            life.renew();
                        }

                        // Holds its entry through the leave animation, and follows
                        // a replacement (same id).
                        property var held: null
                        function refresh() {
                            const e = popups.center.find(nid);
                            if (e) held = e;
                        }
                        Component.onCompleted: refresh()
                        Connections {
                            target: popups.center
                            function onRevisionChanged() { toast.refresh(); }
                        }
                        readonly property var entry: held || popups.center.blankEntry(nid, "")
                        readonly property bool burning: shape.item ? shape.item.burning : false

                        width: column.width
                        implicitHeight: shape.item ? shape.item.implicitHeight : 0

                        Loader {
                            id: shape
                            width: parent.width
                            sourceComponent: popups.center.layout === "stacks" ? cardShape : talismanShape
                        }

                        Component {
                            id: talismanShape
                            Talisman {
                                kaiki: popups.kaiki
                                center: popups.center
                                entry: toast.entry
                                popup: true
                                onBurned: popups.drop(toast.nid)
                                onClicked: toast.open()
                            }
                        }

                        Component {
                            id: cardShape
                            NotificationCard {
                                kaiki: popups.kaiki
                                center: popups.center
                                entry: toast.entry
                                popup: true
                                onBurned: popups.drop(toast.nid)
                                onClicked: toast.open()
                            }
                        }

                        function open() {
                            if (!popups.center.activate(nid)) popups.center.setHub(true);
                            popups.drop(nid);
                        }

                        HoverHandler {
                            id: hover
                        }

                        // The pointer over the popup holds its time, and it goes on
                        // from where it stopped, not from the start.
                        Timer {
                            id: life
                            property real left: popups.timeoutFor(toast.entry)
                            property real since: 0
                            // Not bound to left, which onRunningChanged changes: that
                            // would be a binding loop. A sticky popup has no time.
                            readonly property bool timed: popups.timeoutFor(toast.entry) > 0
                            interval: Math.max(1, left)
                            running: timed && !hover.hovered && !toast.burning
                            onRunningChanged: {
                                if (running) {
                                    since = Date.now();
                                } else if (since > 0) {
                                    left = Math.max(1, left - (Date.now() - since));
                                    since = 0;
                                }
                            }
                            // The whole time again, for a replacement.
                            function renew() {
                                left = popups.timeoutFor(toast.entry);
                                if (!running) return;
                                since = Date.now();
                                restart();
                            }
                            Component.onCompleted: if (running) since = Date.now()
                            onTriggered: if (shape.item) shape.item.burn()
                        }
                    }
                }
            }
        }
    }
}
