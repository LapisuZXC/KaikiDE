import QtQuick
import Quickshell
import Quickshell.Wayland

PanelWindow {
    id: win

    required property var kaiki

    readonly property var actCfg: (kaiki && kaiki.overlayConfig && kaiki.overlayConfig.activate_linux)
        ? kaiki.overlayConfig.activate_linux
        : ({ enabled: false, lang: "en" })
    readonly property string lang: (actCfg && actCfg.lang === "ru") ? "ru" : "en"
    readonly property string titleText: lang === "en" ? "Activate Linux" : "Активация Linux"
    readonly property string subtitleText: lang === "en"
        ? "Go to Settings to activate Linux."
        : "Чтобы активировать Linux, перейдите в раздел «Параметры»."
    readonly property string uiFont: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
    readonly property color fgTitle: Qt.rgba(235 / 255, 235 / 255, 235 / 255, 0.44)
    readonly property color fgSub: Qt.rgba(235 / 255, 235 / 255, 235 / 255, 0.42)
    readonly property color shadow: Qt.rgba(0, 0, 0, 0.35)

    visible: !!(actCfg && actCfg.enabled)
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.namespace: "activate-linux"
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    mask: Region {}

    anchors {
        bottom: true
        right: true
    }

    margins {
        bottom: 48
        right: 38
    }

    implicitWidth: 480
    implicitHeight: 72

    Text {
        x: 4
        y: 12
        text: win.titleText
        color: win.shadow
        font.family: win.uiFont
        font.pixelSize: 22
    }
    Text {
        x: 4
        y: 10
        text: win.titleText
        color: win.fgTitle
        font.family: win.uiFont
        font.pixelSize: 22
    }

    Text {
        x: 4
        y: 42
        text: win.subtitleText
        color: win.shadow
        font.family: win.uiFont
        font.pixelSize: 13
    }
    Text {
        x: 4
        y: 40
        text: win.subtitleText
        color: win.fgSub
        font.family: win.uiFont
        font.pixelSize: 13
    }
}
