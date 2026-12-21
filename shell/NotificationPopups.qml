import QtQuick
import Quickshell
import Quickshell.Wayland

// Popup talismans in the top-right corner. Each one stays for its urgency's
// time (low 4 s, normal 7 s, critical until dismissed, or the sender's own
// timeout) and pauses while the pointer is over it. A popup that times out
// leaves the screen, not the history: the hub still has it.
Scope {
    id: popups

    required property var center
    required property var kaiki

    readonly property int maxShown: 4

    ListModel {
        id: shown
    }

    function timeoutFor(entry) {
        if (entry.urgency === "critical") return 0;
        if (entry.expire > 0) return Math.round(entry.expire * 1000);
        return entry.urgency === "low" ? 4000 : 7000;
    }

    function indexOf(nid) {
        for (let i = 0; i < shown.count; i++) {
            if (shown.get(i).nid === nid) return i;
        }
        return -1;
    }

    function drop(nid) {
        const i = indexOf(nid);
        if (i >= 0) shown.remove(i);
    }

    Connections {
        target: popups.center

        function onArrived(entry) {
            popups.drop(entry.nid);
            shown.insert(0, { nid: entry.nid });
            while (shown.count > popups.maxShown) shown.remove(shown.count - 1);
        }

        function onRetracted(nid) {
            popups.drop(nid);
        }

        // An open hub shows everything, so the popups step aside.
        function onHubOpenChanged() {
            if (popups.center.hubOpen) shown.clear();
        }
    }

    PanelWindow {
        id: win

        visible: shown.count > 0
        color: "transparent"
        anchors { top: true; right: true }
        margins { top: 8; right: 12 }
        implicitWidth: 340
        implicitHeight: Math.max(1, column.implicitHeight + 16)
        exclusionMode: ExclusionMode.Normal
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "kaiki-notifications"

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
                    required property int index

                    readonly property var entry: popups.center.find(nid) || ({ nid: nid, app: "", appName: "", appIcon: "", kanji: "札", summary: "", body: "", image: "", urgency: "normal", time: new Date(), read: true, notif: null })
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

                    Timer {
                        interval: Math.max(1, popups.timeoutFor(toast.entry))
                        running: popups.timeoutFor(toast.entry) > 0 && !hover.hovered && !toast.burning
                        onTriggered: if (shape.item) shape.item.burn()
                    }
                }
            }
        }
    }
}
