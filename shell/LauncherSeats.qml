import QtQuick

// Which application sits in which place of the launcher, which one is chosen,
// and where an arrow or Tab goes from there. LauncherScene.qml moves the eyes
// after it.
QtObject {
    id: seats

    property var apps: []
    property string query: ""
    property int page: 0
    property int pages: 1
    property int found: 0
    property int selected: 0
    // Nobody has chosen or searched since the launcher opened.
    property bool untouched: true
    // Everything there is to show, in order: all of them, or what was found.
    property var listed: []
    // The application in each place, as an index; -1 for an empty one.
    property var taken: []

    readonly property LauncherPlaces places: LauncherPlaces {}
    readonly property LauncherFinder finder: LauncherFinder {}
    readonly property int perPage: places.apps.length
    readonly property int outline: page % 4
    readonly property bool searching: query.trim() !== ""

    function place(i) { return places.on(places.apps[i], outline); }
    function at(i) { return taken[i] === undefined ? -1 : taken[i]; }
    function app(i) { return at(i) < 0 ? null : apps[at(i)]; }
    function first() { return Math.max(0, taken.findIndex(function(a) { return a >= 0; })); }

    // Fills the page. While searching, those already on it keep their places.
    function fill() {
        listed = searching ? finder.find(apps, query) : apps.map(function(_, i) { return i; });
        found = listed.length;
        pages = Math.max(1, Math.ceil(found / perPage));
        page = Math.min(page, pages - 1);
        let show = listed.slice(page * perPage, (page + 1) * perPage);
        let next = places.apps.map(function(_, i) { return searching && show.indexOf(at(i)) >= 0 ? at(i) : -1; });
        let rest = show.filter(function(a) { return next.indexOf(a) < 0; });
        taken = next.map(function(a) { return a < 0 && rest.length > 0 ? rest.shift() : a; });
    }

    function start() {
        query = "";
        page = 0;
        fill();
        selected = 0;
        untouched = true;
    }

    // The list was read again: whoever is chosen stays chosen, on whatever
    // page that is now. If nobody has chosen yet, it is the new first one.
    function relist(list) {
        let was = app(selected);
        if (untouched) {
            apps = list;
            start();
            return;
        }
        apps = list;
        // The old seats hold indexes into the old list.
        taken = [];
        fill();
        let now = was ? listed.findIndex(function(a) { return apps[a].id === was.id; }) : -1;
        if (now >= 0 && Math.floor(now / perPage) !== page) {
            page = Math.floor(now / perPage);
            fill();
        }
        let i = was ? taken.findIndex(function(a) { return a >= 0 && apps[a].id === was.id; }) : -1;
        selected = i >= 0 ? i : first();
    }

    // Another text: the best match is chosen. Without a text it goes to the
    // page where the one found lives.
    function search(text) {
        let was = at(selected);
        query = text;
        untouched = false;
        page = searching ? 0 : Math.floor(Math.max(0, was) / perPage);
        fill();
        let best = searching ? listed[0] : was;
        let i = best === undefined || best < 0 ? -1 : taken.indexOf(best);
        selected = i >= 0 ? i : first();
    }

    // Goes to a page. Over the side with an arrow (direction 1 or -1) the
    // choice goes on from that side, in the same row.
    function open(target, direction) {
        let row = place(selected).y, best = -1, cost = Infinity;
        page = target;
        untouched = false;
        fill();
        for (let i = 0; direction && i < perPage; i++) {
            let p = place(i), c = (direction > 0 ? p.x : 1920 - p.x) + Math.abs(p.y - row) * 1.5;
            if (at(i) >= 0 && c < cost) { cost = c; best = i; }
        }
        selected = best >= 0 ? best : first();
    }

    // The nearest application in a direction, or -1.
    function neighbour(dx, dy) {
        let best = -1, cost = Infinity, from = place(selected);
        for (let i = 0; i < perPage; i++) {
            if (i === selected || at(i) < 0) continue;
            let p = place(i), x = p.x - from.x, y = p.y - from.y, along = x * dx + y * dy, off = Math.abs(x * dy) + Math.abs(y * dx);
            if (along > 20 && along + off * 2 < cost) { cost = along + off * 2; best = i; }
        }
        return best;
    }

    // The places with somebody in them, in the order Tab walks: while
    // searching the best match first, wherever it sits.
    function order() {
        return listed.map(function(a) { return taken.indexOf(a); }).filter(function(i) { return i >= 0; });
    }

    // The application under a point: its eye, or else its name. The chosen one
    // is drawn larger and keeps the pointer on all of it, so that it never
    // flickers between two; the others have the area of an eye at rest.
    function under(x, y) {
        let c = place(selected), cw = places.apps[selected][2], high = cw * places.apps[selected][4];
        if (at(selected) >= 0 && Math.pow((x - c.x) / (cw * 0.72), 2) + Math.pow((y - c.y) / high, 2) < 1) return selected;
        for (let i = 0; i < perPage; i++) {
            let p = place(i), w = places.apps[i][2];
            if (at(i) >= 0 && Math.pow((x - p.x) / (w * 0.55), 2) + Math.pow((y - p.y - 8) / (w * 0.34), 2) < 1) return i;
        }
        for (let i = 0; i < perPage; i++) {
            let p = place(i), w = places.apps[i][2], below = y - p.y;
            let end = w * (1.34 * 0.46 * places.apps[i][4] + 0.005 * Math.abs(p.tilt)) + 40;
            if (at(i) >= 0 && below > 0 && below < end && Math.abs(x - p.x) < w * 0.75) return i;
        }
        return -1;
    }
}
