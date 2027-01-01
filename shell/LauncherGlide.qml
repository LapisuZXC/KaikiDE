import QtQuick

// The end of the launcher: the chosen eye shuts on its way to the new window,
// and is gone before the great eye of `gaze` opens there.
ParallelAnimation {
    id: glide

    required property var scene
    property LauncherEye eye: null
    property real toX: 0
    property real toY: 0
    property real toBase: 0
    // Never longer than this, whatever the motion speed: `gaze` opens next.
    readonly property int ms: Math.min(150, scene.kaiki.ms(150))
    // Nothing is left to see some frames before the end: the window goes with
    // the last frame it has shown.
    readonly property int fadeMs: ms * 0.73

    // goal is {x, y, width} in the pixels of the launcher's window; without
    // one the eye shuts where it is.
    function go(chosen, goal) {
        eye = chosen;
        eye.wait = 0;
        toX = goal ? goal.x / scene.k - scene.spareX : eye.cx;
        toY = goal ? goal.y / scene.k - scene.spareY : eye.cy;
        // A little wider than the window, as the great eye is.
        toBase = goal ? goal.width * 1.07 / scene.k / eye.size : eye.base;
        restart();
    }

    NumberAnimation { target: glide.eye; property: "cx"; to: glide.toX; duration: glide.ms; easing.type: Easing.InOutQuad }
    NumberAnimation { target: glide.eye; property: "cy"; to: glide.toY; duration: glide.ms; easing.type: Easing.InOutQuad }
    NumberAnimation { target: glide.eye; property: "base"; to: glide.toBase; duration: glide.ms; easing.type: Easing.InOutQuad }
    NumberAnimation { target: glide.eye; property: "tilt"; to: 0; duration: glide.ms }
    NumberAnimation { target: glide.eye; property: "open"; to: 0.05; duration: glide.fadeMs; easing.type: Easing.OutQuad }
    NumberAnimation { target: glide.scene; property: "chosenOpacity"; to: 0; duration: glide.fadeMs; easing.type: Easing.InQuad }
    NumberAnimation { target: glide.scene; property: "lift"; to: 1; duration: glide.fadeMs }
}
