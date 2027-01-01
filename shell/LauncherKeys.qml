import QtQuick

// The keys of the launcher. What is not one of them goes to the search field.
QtObject {
    id: keys

    required property var scene
    required property LauncherSeats seats
    required property LauncherSearch field

    function move(dx, dy) {
        let next = seats.neighbour(dx, dy);
        if (next >= 0) scene.select(next);
        else if (dx !== 0) scene.turn(dx, true);
        else scene.stir();
    }

    // Tab walks the applications in their order, over the pages too.
    function walk(d) {
        let list = seats.order(), n = list.indexOf(seats.selected) + d;
        if (n >= 0 && n < list.length) {
            scene.select(list[n]);
            return;
        }
        scene.turn(d, false);
        list = seats.order();
        scene.select(list[d > 0 ? 0 : list.length - 1]);
    }

    function press(event) {
        let k = event.key, ctrl = event.modifiers & Qt.ControlModifier, alt = event.modifiers & Qt.AltModifier;
        if (scene.phase !== "open") {
            event.accepted = true;
            return;
        }
        scene.keysLead();
        event.accepted = true;
        // Held down, they would go on with what comes after.
        if (event.isAutoRepeat && (k === Qt.Key_Escape || k === Qt.Key_Return || k === Qt.Key_Enter)) return;
        if (k === Qt.Key_Escape) { if (field.text !== "") field.clear(); else scene.closed(); }
        else if (k === Qt.Key_Return || k === Qt.Key_Enter) scene.launch();
        else if (k === Qt.Key_PageDown || (ctrl && k === Qt.Key_Right)) scene.turn(1, false);
        else if (k === Qt.Key_PageUp || (ctrl && k === Qt.Key_Left)) scene.turn(-1, false);
        else if (k === Qt.Key_Home) scene.turnTo(0, -1, false);
        else if (k === Qt.Key_End) scene.turnTo(seats.pages - 1, 1, false);
        else if (alt && k >= Qt.Key_1 && k <= Qt.Key_9) scene.turnTo(k - Qt.Key_1, k - Qt.Key_1 > seats.page ? 1 : -1, false);
        else if (k === Qt.Key_Tab || (ctrl && k === Qt.Key_N)) walk(1);
        else if (k === Qt.Key_Backtab || (ctrl && k === Qt.Key_P)) walk(-1);
        else if (k === Qt.Key_Left) move(-1, 0);
        else if (k === Qt.Key_Right) move(1, 0);
        else if (k === Qt.Key_Up) move(0, -1);
        else if (k === Qt.Key_Down) move(0, 1);
        else event.accepted = false; // a letter: the field takes it
    }
}
