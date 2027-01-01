import QtQuick

// The pointer over the launcher: an eye to choose, a side or a dot to turn
// the page, and everywhere else a way out.
MouseArea {
    id: pointer

    required property var scene
    required property LauncherSeats seats

    // Where the pointer rested when the launcher opened under it. Until it
    // really moves it chooses nothing: who came with a key goes on with keys.
    property var rest: null
    property real rolled: 0
    property real rolledAt: 0

    hoverEnabled: true
    cursorShape: scene.hovered >= 0 || scene.dotHovered >= 0 || scene.edge !== 0 ? Qt.PointingHandCursor : Qt.ArrowCursor

    // The lowest strip belongs to the dots, not to the sides.
    readonly property real dotsFrom: 1080 + scene.spareY - 68

    function sideAt(x, y) {
        if (seats.pages < 2 || y > dotsFrom) return 0;
        return x < 100 - scene.spareX ? -1 : x > 1820 + scene.spareX ? 1 : 0;
    }

    function dotAt(x, y) {
        let i = Math.round((x - 960) / scene.dotGap + (seats.pages - 1) / 2);
        return seats.pages > 1 && y > dotsFrom && i >= 0 && i < seats.pages ? i : -1;
    }

    function aim(event) {
        if (scene.phase !== "open") return;
        scene.pointerX = event.x / scene.k - scene.spareX;
        scene.pointerY = event.y / scene.k - scene.spareY;
        scene.pointerLeads = true;
        scene.hovered = seats.under(scene.pointerX, scene.pointerY);
        scene.edge = scene.hovered < 0 ? sideAt(scene.pointerX, scene.pointerY) : 0;
        scene.dotHovered = dotAt(scene.pointerX, scene.pointerY);
        scene.select(scene.hovered);
        scene.stir();
    }

    onPositionChanged: function(event) {
        if (rest === null) rest = { x: event.x, y: event.y };
        if (Math.hypot(event.x - rest.x, event.y - rest.y) < 4 && !scene.pointerLeads) return;
        aim(event);
    }
    onClicked: function(event) {
        if (scene.phase !== "open") return;
        aim(event);
        if (scene.edge !== 0) scene.turn(scene.edge, false);
        else if (scene.dotHovered >= 0) scene.turnTo(scene.dotHovered, scene.dotHovered > seats.page ? 1 : -1, false);
        else if (scene.hovered >= 0) scene.launch();
        else scene.dismissed();
    }
    // One page a notch: a flick on a touchpad must not run through them all.
    onWheel: function(event) {
        let now = Date.now();
        if (now - rolledAt < 260) return;
        rolled += event.angleDelta.y || -event.angleDelta.x;
        if (Math.abs(rolled) < 90) return;
        scene.turn(rolled < 0 ? 1 : -1, false);
        rolled = 0;
        rolledAt = now;
    }
}
