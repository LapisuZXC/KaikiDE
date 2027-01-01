import QtQuick

// The eye of an application, with its name under it.
LauncherEye {
    id: eye

    required property var scene
    property bool chosen: false

    k: scene.k
    z: chosen ? 2 : 1
    // The chosen one goes last, and LauncherGlide.qml sees to it. The others
    // must not outlast the veil: Hyprland fades the layer as it was drawn
    // last, over the window that has just opened.
    opacity: chosen ? scene.chosenOpacity : 1 - scene.lift

    Text {
        anchors.horizontalCenter: parent.horizontalCenter
        // Under the lower lid, and lower yet when the eye is tilted.
        y: parent.height / 2 + (eye.base * eye.size * eye.op * 0.46 + eye.base * Math.abs(eye.tilt) * 0.005 + 10) * eye.k
        width: Math.min(implicitWidth, eye.base * 1.5 * eye.k)
        elide: Text.ElideRight
        textFormat: Text.PlainText
        text: eye.app ? eye.app.name : ""
        color: eye.chosen ? eye.scene.chosenColor : eye.scene.textColor
        opacity: eye.scene.phase === "open" ? Math.max(0, Math.min(1, eye.open * 1.6 - 0.6)) : 0
        font.family: eye.scene.kaiki.fontUI
        font.pixelSize: Math.max(11, Math.round((eye.chosen ? 22 : 17) * eye.k))
    }
}
