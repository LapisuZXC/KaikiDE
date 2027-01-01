import QtQuick

// How the eyes of the launcher move: who looks where, when lids open and
// shut, and how the news of a choice spreads. LauncherScene.qml has the state
// it follows.
//
// Nothing runs while nothing moves: `loop` draws frames only until the last
// eye has come to rest.
Item {
    id: motion

    required property var scene
    required property LauncherSeats seats

    // The eyes, as arrays: they never change once made.
    property var appEyes: []
    property var smallEyes: []
    property var shyEyes: []
    property var edgeEyes: []
    // One for a page: these come and go with the pages.
    property var dotEyes: []

    property real clock: 0
    property real awakeUntil: 0
    // A new page or a search: the lids are quicker for a moment.
    property real turnedAt: -9
    property int watcher: 3

    // All shut, so that they open together.
    function reset() {
        let seated = appEyes.concat(smallEyes, shyEyes);
        seated.concat(edgeEyes).forEach(function(e) {
            e.open = 0;
            e.size = 1;
            e.dilate = 0;
            e.wait = 0;
            e.blink = 0;
        });
        appEyes.forEach(function(e) { e.app = null; });
        seated.forEach(sit);
    }

    function stop() {
        loop.running = false;
        linger.stop();
    }
    function hurry() { turnedAt = clock; }

    // The eye that was chosen blinks, and the crowd hears of the new one: the
    // near ones at once, the far ones later.
    function tell(was) {
        let at = seats.place(seats.selected);
        appEyes[was].blink = 0.09;
        smallEyes.forEach(function(e) { e.nextLook = clock + Math.hypot(e.cx - at.x, e.cy - at.y) * 0.0003; });
    }

    // A new page comes as a wave from the side it was called from.
    function sweep(direction) {
        appEyes.concat(smallEyes).forEach(function(e) { e.wait = (direction > 0 ? 1920 - e.cx : e.cx) / 1920 * 0.15; });
    }

    // The direction from one point to another, shorter when they are near.
    function toward(x0, y0, x, y) {
        let dx = x - x0, dy = y - y0, d = Math.hypot(dx, dy) || 1, s = Math.min(1, d / 70);
        return { x: dx / d * s, y: dy / d * s };
    }

    function wake() {
        if (!scene.shown) return;
        if (scene.still) {
            // Once for however many moves of the pointer there were.
            Qt.callLater(jump);
            return;
        }
        // Long enough for the slowest eye to notice.
        awakeUntil = clock + 0.7;
        if (loop.running) return;
        smallEyes.concat(shyEyes).forEach(function(e) { e.nextLook = clock + 0.02 + 0.2 * e.quickness; });
        loop.running = true;
    }

    function jump() { tick(0); }

    // Lids, sizes and looks follow from the state, in this one place.
    function settle(ripple) {
        let at = seats.place(seats.selected), calm = seats.query === "" && scene.phase === "open";
        appEyes.forEach(function(e, i) {
            let app = seats.app(i), chosen = i === seats.selected && app !== null, p = seats.place(i);
            let t = chosen ? { x: 0, y: 0 } : toward(p.x, p.y, at.x, at.y);
            e.wanted = app;
            e.goal = app && (scene.phase === "open" || chosen) ? (chosen ? 1.12 : 1) : 0;
            e.sizeTo = chosen ? (scene.phase === "open" ? 1.34 : 1.5) : 1;
            e.dilateTo = chosen ? 1 : 0;
            e.lookToX = t.x;
            e.lookToY = t.y;
            if (ripple && !chosen) e.wait = Math.hypot(p.x - at.x, p.y - at.y) * 0.00022;
        });
        smallEyes.forEach(function(e, i) { e.goal = calm && wakeful(i) ? (watches(i) ? 1.15 : 1) : 0; });
        shyEyes.forEach(function(e) { e.goal = 0; });
        if (calm && scene.lively) linger.restart();
        else linger.stop();
        wake();
    }

    // One small eye in six sleeps.
    function wakeful(i) { return i % 6 !== 4; }

    // The one that looks at you and not at what you choose. Only in a theme
    // that allows such things.
    function watches(i) { return i === watcher && scene.kaiki.themeOddities && scene.phase === "open"; }

    // An eye changes its application or its place only behind shut lids.
    function swap(e) {
        let other = e.wanted !== null && e.wanted !== e.app;
        if (!other && e.outline === seats.outline) {
            e.openTo = e.goal;
            return false;
        }
        e.openTo = 0;
        if (!scene.still && (e.open > 0.04 || e.wait > 0)) return true;
        if (other) e.app = e.wanted;
        sit(e);
        e.openTo = e.goal;
        if (e.goal > 0) e.wait = 0.02 + 0.13 * e.drowsiness;
        return true;
    }

    function sit(e) {
        let p = seats.places.on(e.seat, seats.outline);
        e.outline = seats.outline;
        e.cx = p.x;
        e.cy = p.y;
        e.tilt = p.tilt;
        e.base = e.seat[2];
    }

    function advance(e, dt, rate) {
        if (!scene.still) return e.step(dt, rate);
        e.jump();
        return false;
    }

    function tick(dt) {
        let busy = false, lidRate = clock - turnedAt < 0.6 ? 26 : 13;
        clock += dt;
        appEyes.forEach(function(e, i) {
            e.lidRate = lidRate;
            busy = swap(e) || busy;
            if (i === seats.selected && scene.phase === "open" && scene.pointerLeads) {
                let t = toward(e.cx, e.cy, scene.pointerX, scene.pointerY);
                e.lookToX = t.x * 0.55;
                e.lookToY = t.y * 0.55;
            }
            busy = advance(e, dt, 14) || busy;
        });
        busy = tickCrowd(smallEyes, dt, lidRate) || busy;
        busy = tickCrowd(shyEyes, dt, lidRate) || busy;
        busy = tickTurners(dt) || busy;
        if (!busy && clock > awakeUntil) loop.running = false;
    }

    // Each looks up at its own moments, so the crowd never turns as one.
    function tickCrowd(eyes, dt, lidRate) {
        let busy = false, at = scene.pointerLeads ? { x: scene.pointerX, y: scene.pointerY } : seats.place(seats.selected);
        eyes.forEach(function(e, i) {
            e.lidRate = lidRate;
            busy = swap(e) || busy;
            if (scene.still || clock >= e.nextLook) {
                let t = eyes === smallEyes && watches(i) ? { x: 0, y: 0.05 } : toward(e.cx, e.cy, at.x, at.y);
                e.lookToX = t.x;
                e.lookToY = t.y;
                e.nextLook = clock + 0.05 + 0.2 * e.quickness;
            }
            busy = advance(e, dt, 20) || busy;
        });
        return busy;
    }

    // The eyes that turn the pages: one at each side, and a dot for a page.
    function tickTurners(dt) {
        let busy = false, open = scene.phase === "open";
        edgeEyes.forEach(function(e) {
            let on = scene.edge === e.side, t = on ? toward(e.cx, e.cy, scene.pointerX, scene.pointerY) : { x: 0, y: 0 };
            e.openTo = !open || seats.pages < 2 ? 0 : on ? 1 : 0.7;
            e.sizeTo = on ? 1.2 : 1;
            e.dilateTo = on ? 1 : 0;
            e.lookToX = t.x * 0.3;
            e.lookToY = t.y * 0.6;
            busy = advance(e, dt, 20) || busy;
        });
        dotEyes.forEach(function(e, i) {
            e.openTo = !open ? 0 : i === seats.page ? 1 : i === scene.dotHovered ? 0.6 : 0;
            e.sizeTo = i === scene.dotHovered ? 1.2 : 1;
            e.dilateTo = 1; // these are to be used, not only seen
            busy = advance(e, dt, 20) || busy;
        });
        return busy;
    }

    // You have lingered: the nearest shut eyes open one after another.
    function peek() {
        let at = seats.place(seats.selected);
        function distance(e) { return Math.hypot(e.cx - at.x, e.cy - at.y); }
        shyEyes.slice().sort(function(a, b) { return distance(a) - distance(b); }).slice(0, 5).forEach(function(e, i) {
            e.goal = 0.8;
            e.wait = 0.18 * i;
            e.nextLook = 0;
        });
        wake();
    }

    FrameAnimation {
        id: loop
        onTriggered: motion.tick(Math.min(0.05, frameTime))
    }

    Timer {
        id: linger
        interval: 1000
        onTriggered: motion.peek()
    }

    // A little life while nothing happens. Each of them wakes the loop for a
    // moment only.
    Timer {
        interval: 1900
        repeat: true
        running: motion.scene.lively
        onTriggered: {
            for (let n = Math.random() < 0.3 ? 2 : 1; n > 0; n--) {
                let eyes = Math.random() < 0.25 ? motion.appEyes : motion.smallEyes, e = eyes[Math.floor(Math.random() * eyes.length)];
                if (e.openTo > 0) e.blink = 0.1;
            }
            interval = 1100 + Math.random() * 2600;
            // Nobody looks elsewhere for a blink: it runs until that is over.
            loop.running = true;
        }
    }
    // The one that looks at you is now another.
    Timer {
        interval: 7000
        repeat: true
        running: motion.scene.lively && motion.scene.kaiki.themeOddities && motion.seats.query === ""
        onTriggered: {
            do motion.watcher = (motion.watcher + 1 + Math.floor(Math.random() * (motion.smallEyes.length - 1))) % motion.smallEyes.length;
            while (!motion.wakeful(motion.watcher));
            motion.smallEyes.forEach(function(e, i) { if (e.goal > 0) e.goal = motion.watches(i) ? 1.15 : 1; });
            motion.wake();
        }
    }
}
