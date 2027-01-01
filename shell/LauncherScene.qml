import QtQuick

// The eye launcher inside its window: what is drawn, the keys and the pointer.
// LauncherSeats.qml knows who sits where, LauncherMotion.qml moves the eyes,
// and Launcher.qml opens the window and starts the application.
Item {
    id: root

    required property var kaiki
    property var apps: []
    property var lines: []
    // Said in place of the greeting, when there is something to report.
    property string problem: ""
    property bool shown: false

    signal launched(var app)
    // Dismissed, or the chosen eye has shut: the window can go.
    signal closed()

    readonly property real k: Math.max(0.01, Math.min(width / 1920, height / 1080))
    // What a wider or taller screen has left at two sides, in layout pixels.
    readonly property real spareX: (width / k - 1920) / 2
    readonly property real spareY: (height / k - 1080) / 2
    readonly property int dotGap: 84

    property string phase: "open" // or "launch"
    property string greeting: ""
    // The eyes follow the pointer, or else the choice.
    property bool pointerLeads: false
    property real pointerX: 960
    property real pointerY: 520
    // -1 or 1 while the pointer is at a side, where a click turns the page.
    property int edge: 0
    property int dotHovered: -1
    property int hovered: -1

    // 1: the veil is gone, and the eyes with it.
    property real lift: 0
    property real chosenOpacity: 1

    readonly property bool still: kaiki.motion === "minimal"
    readonly property bool lively: shown && phase === "open" && kaiki.motion === "full"

    // What lies under the text: the veil over a white window and over a black one.
    readonly property real veil: 0.72
    readonly property var grounds: [1, 0].map(function(v) {
        return Qt.rgba(kaiki.bg0.r * veil + v * (1 - veil), kaiki.bg0.g * veil + v * (1 - veil), kaiki.bg0.b * veil + v * (1 - veil), 1);
    })
    readonly property color textColor: kaiki.readable(kaiki.fg0, ["#ffffff", "#000000"], grounds)
    readonly property color chosenColor: kaiki.readable(kaiki.accent1, [kaiki.fg0, "#ffffff", "#000000"], grounds)
    readonly property color quietColor: kaiki.readable(kaiki.fg1, [kaiki.fg0, "#ffffff", "#000000"], grounds)

    LauncherSeats { id: seating }

    function all(repeater) {
        let out = [];
        for (let i = 0; i < repeater.count; i++) out.push(repeater.itemAt(i));
        return out;
    }

    function start() {
        glide.stop();
        phase = "open";
        search.reset();
        lift = 0;
        chosenOpacity = 1;
        problem = "";
        pointerLeads = false;
        pointer.rest = null;
        hovered = -1;
        edge = 0;
        dotHovered = -1;
        greeting = seating.finder.pickLine(lines, greeting);
        seating.start();
        motion.reset();
        // They open from the chosen one outwards.
        motion.settle(true);
        search.focusInput();
    }

    // Who is on screen stays there when the list is read again.
    onAppsChanged: {
        seating.relist(apps);
        if (shown && phase === "open") motion.settle(false);
    }

    // The first time, the lines come after the launcher has opened.
    onLinesChanged: if (greeting === "") greeting = seating.finder.pickLine(lines, "")
    onShownChanged: if (!shown) motion.stop()

    // The pointer moved.
    function stir() { motion.wake(); }

    function select(i) {
        if (i < 0 || i === seating.selected || phase !== "open" || seating.at(i) < 0) return;
        let was = seating.selected;
        seating.selected = i;
        motion.settle(true);
        motion.tell(was);
    }

    // direction: the side the new page comes from. fromEdge: an arrow went there.
    function turnTo(page, direction, fromEdge) {
        if (phase !== "open" || page === seating.page || page < 0 || page >= seating.pages) return;
        seating.open(page, fromEdge ? direction : 0);
        hovered = pointerLeads ? seating.under(pointerX, pointerY) : -1;
        if (hovered >= 0) seating.selected = hovered;
        motion.hurry();
        motion.settle(false);
        motion.sweep(direction);
    }

    function turn(direction, fromEdge) {
        turnTo((seating.page + direction + seating.pages) % seating.pages, direction, fromEdge);
    }

    function searched(text) {
        if (phase !== "open" || !shown) return;
        pointerLeads = false;
        problem = "";
        seating.search(text);
        motion.hurry();
        motion.settle(true);
    }

    function move(dx, dy) {
        let next = seating.neighbour(dx, dy);
        if (next >= 0) select(next);
        else if (dx !== 0) turn(dx, true);
        else motion.wake();
    }

    // Tab walks the applications in their order, over the pages too.
    function walk(d) {
        let list = seating.order(), n = list.indexOf(seating.selected) + d;
        if (n >= 0 && n < list.length) {
            select(list[n]);
            return;
        }
        turn(d, false);
        list = seating.order();
        select(list[d > 0 ? 0 : list.length - 1]);
    }

    function launch() {
        let app = seating.app(seating.selected);
        if (phase !== "open" || !app) return;
        phase = "launch";
        motion.settle(false);
        launched(app);
    }

    // The application did not start: back to choosing, with the reason.
    function failed(message) {
        phase = "open";
        motion.settle(false);
        problem = message;
        search.focusInput();
    }

    // The chosen eye shuts: over `goal` ({x, y, width} of the new window, in
    // the pixels of this one), or where it is when there is none.
    function handOver(goal) {
        motion.stop();
        if (still) closed();
        else glide.go(motion.appEyes[seating.selected], goal);
    }

    function key(event) {
        let k = event.key, ctrl = event.modifiers & Qt.ControlModifier, alt = event.modifiers & Qt.AltModifier;
        if (phase !== "open") {
            event.accepted = true;
            return;
        }
        pointerLeads = false;
        event.accepted = true;
        if (k === Qt.Key_Escape) { if (search.text !== "") search.clear(); else closed(); }
        else if (k === Qt.Key_Return || k === Qt.Key_Enter) launch();
        else if (k === Qt.Key_PageDown || (ctrl && k === Qt.Key_Right)) turn(1, false);
        else if (k === Qt.Key_PageUp || (ctrl && k === Qt.Key_Left)) turn(-1, false);
        else if (k === Qt.Key_Home) turnTo(0, -1, false);
        else if (k === Qt.Key_End) turnTo(seating.pages - 1, 1, false);
        else if (alt && k >= Qt.Key_1 && k <= Qt.Key_9) turnTo(k - Qt.Key_1, k - Qt.Key_1 > seating.page ? 1 : -1, false);
        else if (k === Qt.Key_Tab) walk(1);
        else if (k === Qt.Key_Backtab) walk(-1);
        else if (k === Qt.Key_Left) move(-1, 0);
        else if (k === Qt.Key_Right) move(1, 0);
        else if (k === Qt.Key_Up) move(0, -1);
        else if (k === Qt.Key_Down) move(0, 1);
        else event.accepted = false; // a letter: the field takes it
    }

    LauncherMotion {
        id: motion
        scene: root
        seats: seating
    }

    Rectangle {
        anchors.fill: parent
        color: root.kaiki.bg0
        opacity: root.veil * (1 - root.lift)
    }

    Item {
        x: root.spareX * root.k
        y: root.spareY * root.k

        Repeater {
            id: shyEyes
            model: seating.places.shy
            LauncherEye {
                required property var modelData
                required property int index
                k: root.k
                seat: modelData
                seed: 200 + index
                openTo: 0
                visible: open > 0.02
                opacity: Math.min(1, open * 3) * (1 - root.lift)
            }
        }
        Repeater {
            id: smallEyes
            model: seating.places.small
            LauncherEye {
                required property var modelData
                required property int index
                k: root.k
                seat: modelData
                seed: 50 + index
                opacity: 1 - root.lift
            }
        }
        Repeater {
            id: appEyes
            model: seating.places.apps
            LauncherAppEye {
                required property var modelData
                required property int index
                scene: root
                chosen: index === seating.selected
                seat: modelData
                op: modelData[4]
                seed: index + 1
            }
        }
        // One small eye for a page; that of this page is open.
        Repeater {
            id: dots
            model: seating.pages > 1 ? seating.pages : 0
            onCountChanged: {
                motion.dotEyes = root.all(dots);
                motion.wake();
            }
            LauncherEye {
                required property int index
                k: root.k
                base: 58
                seed: 300 + index
                openTo: 0
                visible: root.phase === "open"
                cx: 960 + (index - (seating.pages - 1) / 2) * root.dotGap
                cy: 1046 + root.spareY
            }
        }
        Repeater {
            id: edgeEyes
            // The arrows are `left` and `right` of internal/launcher/marks.txt.
            model: [
                { side: -1, arrow: [0, 24, 56, 112, 224, 448, 224, 112, 56, 24, 0] },
                { side: 1, arrow: [0, 192, 224, 112, 56, 28, 56, 112, 224, 192, 0] }
            ]
            LauncherEye {
                required property var modelData
                readonly property int side: modelData.side
                k: root.k
                base: 210
                op: 0.44
                seed: 400 + side
                mark: modelData.arrow
                tilt: -90 * side
                opacity: root.edge === side ? 1 : 0.75
                openTo: 0
                visible: root.phase === "open" && seating.pages > 1
                cx: 960 + side * (908 + root.spareX)
                cy: 520
            }
        }
    }

    LauncherPointer {
        id: pointer
        anchors.fill: parent
        scene: root
        seats: seating
    }

    LauncherSearch {
        id: search
        anchors.horizontalCenter: parent.horizontalCenter
        y: parent.height - 100 * root.k - height / 2
        visible: root.phase === "open"
        kaiki: root.kaiki
        k: root.k
        greeting: root.problem || root.greeting
        found: seating.found
        quietColor: root.quietColor
        onEdited: root.searched(text)
        onKeyPressed: function(event) { root.key(event); }
    }

    LauncherGlide {
        id: glide
        scene: root
        onFinished: root.closed()
    }

    Component.onCompleted: {
        motion.appEyes = all(appEyes);
        motion.smallEyes = all(smallEyes);
        motion.shyEyes = all(shyEyes);
        motion.edgeEyes = all(edgeEyes);
    }
}
