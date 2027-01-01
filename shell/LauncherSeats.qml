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
        let list = searching ? finder.find(apps, query) : apps.map(function(_, i) { return i; });
        found = list.length;
        pages = Math.max(1, Math.ceil(found / perPage));
        page = Math.min(page, pages - 1);
        let show = list.slice(page * perPage, (page + 1) * perPage);
        if (!searching) {
            taken = places.apps.map(function(_, i) { return i < show.length ? show[i] : -1; });
            return;
        }
        let next = places.apps.map(function(_, i) { return show.indexOf(at(i)) >= 0 ? at(i) : -1; });
        let rest = show.filter(function(a) { return next.indexOf(a) < 0; });
        taken = next.map(function(a) { return a < 0 && rest.length > 0 ? rest.shift() : a; });
    }

    function start() {
        query = "";
        page = 0;
        fill();
        selected = 0;
    }

    // The list was read again: whoever is chosen stays chosen.
    function relist(list) {
        let was = app(selected);
        apps = list;
        // The old seats hold indexes into the old list.
        taken = [];
        fill();
        let i = was ? taken.findIndex(function(a) { return a >= 0 && apps[a].id === was.id; }) : -1;
        selected = i >= 0 ? i : first();
    }

    // Another text: the best match is chosen. Without a text it goes to the
    // page where the one found lives.
    function search(text) {
        let was = at(selected);
        query = text;
        page = searching ? 0 : Math.floor(Math.max(0, was) / perPage);
        fill();
        let best = searching ? finder.find(apps, query)[0] : was;
        let i = best === undefined ? -1 : taken.indexOf(best);
        selected = i >= 0 ? i : first();
    }

    // Goes to a page. Over the side with an arrow (direction 1 or -1) the
    // choice goes on from that side, in the same row.
    function open(target, direction) {
        let row = place(selected).y, best = -1, cost = Infinity;
        page = target;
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

    // The places with somebody in them, in the order Tab walks.
    function order() {
        let list = taken.map(function(a, i) { return i; }).filter(function(i) { return at(i) >= 0; });
        return searching ? list : list.sort(function(a, b) { return at(a) - at(b); });
    }

    // The application under a point. The area is that of the eye at rest: it
    // does not grow, so the pointer never flickers between two.
    function under(x, y) {
        for (let i = 0; i < perPage; i++) {
            let p = place(i), w = places.apps[i][2];
            if (at(i) >= 0 && Math.pow((x - p.x) / (w * 0.55), 2) + Math.pow((y - p.y - 8) / (w * 0.34), 2) < 1) return i;
        }
        return -1;
    }
}
