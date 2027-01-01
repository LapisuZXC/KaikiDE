import QtQuick
import QtQuick.Window

// One eye of the launcher. LauncherMotion.qml sets where it is going and calls
// step() on every frame; the eye only moves towards that, and eye.frag draws it.
Item {
    id: eye

    // Screen pixels per pixel of the 1920×1080 layout.
    property real k: 1
    property real cx: 0
    property real cy: 0
    // Its place in LauncherPlaces.qml; an eye never changes it for another.
    property var seat: []
    // The width between the corners, at rest.
    property real base: 100
    property real tilt: 0
    // How wide the lids part when fully open.
    property real op: 0.42
    property int seed: 1
    // Eleven rows of eleven cells, a number each (internal/launcher/marks.go).
    // Without one it is a small eye that only watches.
    property var mark: app ? app.mark : null

    // What step() moves, and where to.
    property real lookX: 0
    property real lookY: 0
    property real open: 0
    property real size: 1
    property real dilate: 0
    property real lookToX: 0
    property real lookToY: 0
    property real openTo: 1
    property real sizeTo: 1
    property real dilateTo: 0

    // Seconds until it notices, and seconds left of a blink.
    property real wait: 0
    property real blink: 0
    property real nextLook: 0
    property real lidRate: 13

    // What the eye is to the launcher: the application behind it, the one it is
    // changing to, its page's outline, and how open the launcher wants it.
    property var app: null
    property var wanted: null
    property int outline: 0
    property real goal: 0

    // Each eye has its own temper, the same every time.
    function temper(n) {
        let v = Math.sin(seed * 12.9898 + n * 78.233) * 43758.5453;
        return v - Math.floor(v);
    }
    readonly property real quickness: temper(1)
    readonly property real drowsiness: temper(2)

    // Room for the ink around the eye at its largest; a small one needs
    // relatively more.
    width: Math.ceil((base * 2.25 + 40) * k)
    height: Math.ceil((base * 1.65 + 50) * k)
    x: Math.round(cx * k - width / 2)
    y: Math.round(cy * k - height / 2)

    // Exponential approach: no overshoot, the same feel at any frame rate. It
    // ends when what is left is less than a drawn cell shows.
    function near(v, to, rate, dt) {
        if (v === to) return v;
        let n = to + (v - to) * Math.exp(-rate * dt);
        return Math.abs(n - to) < 0.006 ? to : n;
    }

    // Puts it where it is going at once.
    function jump() {
        lookX = lookToX;
        lookY = lookToY;
        open = openTo;
        size = sizeTo;
        dilate = dilateTo;
        wait = 0;
        blink = 0;
    }

    // One frame. Returns whether something still moves.
    function step(dt, rate) {
        if (wait > 0) {
            wait -= dt;
            return true;
        }
        if (blink > 0) blink -= dt;
        let lids = blink > 0 ? 0 : openTo;
        lookX = near(lookX, lookToX, rate, dt);
        lookY = near(lookY, lookToY, rate, dt);
        open = near(open, lids, blink > 0 ? 34 : lidRate, dt);
        // The name under the eye moves with its size, by less than a cell.
        size = Math.abs(size - sizeTo) < 0.002 ? sizeTo : sizeTo + (size - sizeTo) * Math.exp(-11 * dt);
        dilate = near(dilate, dilateTo, 9, dt);
        return blink > 0 || lookX !== lookToX || lookY !== lookToY || open !== lids || size !== sizeTo || dilate !== dilateTo;
    }

    ShaderEffect {
        readonly property var rows: eye.mark || [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0]
        readonly property real turn: -eye.tilt * Math.PI / 180

        anchors.fill: parent
        fragmentShader: Qt.resolvedUrl("shaders/eye.frag.qsb")

        // The names below are the uniforms of eye.frag.
        property vector4d place: Qt.vector4d(eye.x, eye.y, width, height)
        property point look: Qt.point(eye.lookX * Math.cos(turn) - eye.lookY * Math.sin(turn), eye.lookX * Math.sin(turn) + eye.lookY * Math.cos(turn))
        property vector4d m0: Qt.vector4d(rows[0], rows[1], rows[2], rows[3])
        property vector4d m1: Qt.vector4d(rows[4], rows[5], rows[6], rows[7])
        property vector4d m2: Qt.vector4d(rows[8], rows[9], rows[10], 0)
        property real pixels: Screen.devicePixelRatio
        // Three pixels of the layout: on a 1080p screen at a scale of 1.5
        // that is gaze's own cell. Tied to the layout, because the marks are
        // drawn for a fixed number of cells in an eye.
        property real cell_px: Math.max(1, Math.round(3 * eye.k * pixels))
        property real w: eye.base * eye.size * eye.k
        property real op: eye.op
        property real open: eye.open
        property real dil: eye.dilate
        property real app: eye.mark ? 1 : 0
        property real seed: eye.seed % 17 + 0.37
        property real tilt: eye.tilt * Math.PI / 180
    }
}
