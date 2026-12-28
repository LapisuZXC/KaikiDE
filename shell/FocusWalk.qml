import QtQuick

// The arrows move the keyboard focus between the focus stops inside, found by
// where they are on screen, so whoever lays controls out gets the navigation
// for free. A focus stop is any visible, enabled item with
// `settingFocusable: true`; what a stop holds is its own business.
FocusScope {
    id: walk

    required property var kaiki
    // Where the first arrow press lands; the first stop when unset.
    property Item entryItem: null
    // A board: it scrolls under a head that does not, and its stops come and
    // go by themselves. The arrows then stay in the pane while it has a stop
    // that way, and a stop that went leaves the focus to its neighbour.
    property bool board: false
    readonly property var focusItem: walk.Window.activeFocusItem

    // The middle of the stop that had the focus last, and whether it was one
    // that can be dismissed; null until an arrow was pressed.
    property var place: null

    // The stop that had the keyboard was destroyed or switched off: Qt hands
    // the focus to the scope around it. It waits for a frame or two: until then
    // what came instead is not laid out, and every place is 0. A Timer, not
    // Qt.callLater, since a closed panel takes it along.
    onFocusItemChanged: if (board && place && focusItem === walk) lost.restart()
    Timer {
        id: lost
        interval: 40
        onTriggered: if (walk.place && walk.focusItem === walk) walk.goTo(walk.nearest())
    }

    // The next arrow press starts at the entry again.
    function forget() {
        place = null;
        const inside = [];
        for (let it = focusItem; it && it !== walk; it = it.parent) inside.push(it);
        if (inside.length > 0 && inside[inside.length - 1].parent === walk) inside.forEach(function(it) { it.focus = false; });
    }

    function focusStops(root) {
        const out = [];
        function visit(it) {
            if (!it.visible) return;
            if (it.settingFocusable === true) {
                if (it.enabled) out.push(it);
                return;
            }
            for (let i = 0; i < it.children.length; i++) visit(it.children[i]);
        }
        visit(root);
        return out;
    }

    // The pane that scrolls the item, or null.
    function paneOf(item) {
        for (let p = item.parent; p && p !== walk; p = p.parent) {
            if (p instanceof Flickable) return p;
        }
        return null;
    }

    function inView(item) {
        const pane = paneOf(item);
        if (!pane) return true;
        const top = item.mapToItem(pane, 0, 0).y;
        return top + item.height > 0 && top < pane.height;
    }

    // The stops as lines, top to bottom and left to right. Two stops share a
    // line when they overlap vertically by half the shorter one, which keeps
    // a tall list beside a shorter one together and wrapped rows apart.
    function focusLines(stops) {
        const boxes = stops.map(function(it) {
            const p = it.mapToItem(walk, 0, 0);
            return { item: it, x: p.x, y: p.y, h: it.height, cx: p.x + it.width / 2 };
        });
        boxes.sort(function(a, b) { return a.y - b.y || a.x - b.x; });
        const lines = [];
        boxes.forEach(function(b) {
            const head = lines.length > 0 ? lines[lines.length - 1][0] : null;
            const overlap = head ? Math.min(head.y + head.h, b.y + b.h) - Math.max(head.y, b.y) : 0;
            if (head && overlap > Math.min(head.h, b.h) / 2) lines[lines.length - 1].push(b);
            else lines.push([b]);
        });
        lines.forEach(function(line) { line.sort(function(a, b) { return a.x - b.x; }); });
        return lines;
    }

    // The stop one step from the current one among `stops`, or null.
    function step(stops, current, dx, dy) {
        const lines = focusLines(stops);
        const row = lines.findIndex(function(line) { return line.some(function(b) { return b.item === current; }); });
        if (row < 0) return null;
        const col = lines[row].findIndex(function(b) { return b.item === current; });
        if (dx !== 0) return lines[row][col + dx] ? lines[row][col + dx].item : null;
        if (!lines[row + dy]) return null;
        const from = lines[row][col];
        return lines[row + dy].reduce(function(best, b) {
            return Math.abs(b.cx - from.cx) < Math.abs(best.cx - from.cx) ? b : best;
        }).item;
    }

    function moveFocus(dx, dy) {
        const stops = focusStops(walk);
        const current = stops.find(function(it) { return it.activeFocus; });
        if (!current) {
            goTo(board && place ? nearest() : entry());
            return;
        }
        const pane = board ? paneOf(current) : null;
        const inPane = pane ? step(focusStops(pane.contentItem), current, dx, dy) : null;
        // Out of the pane only to what is seen: a row scrolled away lies, by
        // its numbers, over the head.
        goTo(inPane || step(board ? stops.filter(function(it) { return it === current || inView(it); }) : stops, current, dx, dy));
    }

    // Where the arrows start: on what can be dismissed, if the entry has any,
    // for that is what a board is opened for.
    function entry() {
        const inside = entryItem ? focusStops(entryItem) : [];
        if (inside.length > 0) return inside.find(function(it) { return it.dismissable === true; }) || inside[0];
        const lines = focusLines(focusStops(walk));
        return lines.length > 0 ? lines[0][0].item : null;
    }

    // The stop closest to the last place, of the same kind if there is one.
    function nearest() {
        let best = null, bestAway = Infinity;
        focusStops(walk).forEach(function(it) {
            const p = it.mapToItem(walk, it.width / 2, it.height / 2);
            const away = Math.hypot(p.x - place.x, p.y - place.y) + ((it.dismissable === true) === place.dismissable ? 0 : 1e5);
            if (away < bestAway) {
                best = it;
                bestAway = away;
            }
        });
        return best;
    }

    function goTo(item) {
        if (!item) return;
        item.forceActiveFocus();
        reveal(item);
        const p = item.mapToItem(walk, item.width / 2, item.height / 2);
        place = { x: p.x, y: p.y, dismissable: item.dismissable === true };
    }

    // Scrolls the pane an item sits in until the item shows.
    function reveal(item) {
        const pane = paneOf(item);
        if (!pane) return;
        const top = item.mapToItem(pane.contentItem, 0, 0).y;
        const maxY = Math.max(0, pane.contentHeight - pane.height);
        if (top < pane.contentY) pane.contentY = Math.max(0, top - 6);
        else if (top + item.height > pane.contentY + pane.height) pane.contentY = Math.min(maxY, top + item.height + 6 - pane.height);
    }

    // The arrows and hjkl, for an owner with no keys of its own to put first.
    // True when the key was one of them; a text field keeps all its keys.
    function walkKey(event) {
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return false;
        if (focusItem instanceof TextInput) return false;
        switch (kaiki.shortcutKey(event)) {
        case Qt.Key_Up:
        case Qt.Key_K: moveFocus(0, -1); break;
        case Qt.Key_Down:
        case Qt.Key_J: moveFocus(0, 1); break;
        case Qt.Key_Left:
        case Qt.Key_H: moveFocus(-1, 0); break;
        case Qt.Key_Right:
        case Qt.Key_L: moveFocus(1, 0); break;
        default: return false;
        }
        return true;
    }
}
