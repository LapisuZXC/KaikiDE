import QtQuick
import QtQuick.Layouts

// The title of a group of settings in the settings hub, or of one setting,
// with an optional note beside it: what it covers, or why it does not apply.
// A heading that can put its group back carries the reset at the right end of
// the line, above the column of controls it resets.
Item {
    id: heading

    required property var kaiki
    property string title: ""
    property string note: ""
    // The note is a warning, not a description.
    property bool warn: false
    // The user changed this setting: the title carries the override dot.
    property bool overridden: false
    // The title of one setting inside a group: quieter than the group's own.
    property bool sub: false
    // The heading of something as wide as the pane (a list, a grid), not of
    // rows, which stop at 520 px.
    property bool wide: false
    // "Theme default" (this theme) or "Defaults" (every theme); "" for none.
    property string resetLabel: ""
    // Something in the group is changed. Without that the reset is dimmed and
    // does nothing; it stays a focus stop, so pressing it loses no focus.
    property bool resettable: false

    signal resetRequested()

    // A little air above each setting, more than below its title.
    Layout.topMargin: sub ? 4 : 0
    implicitWidth: parent ? (wide ? parent.width : Math.min(520, parent.width)) : 520
    implicitHeight: Math.max(sub ? 18 : 26, titleText.implicitHeight, reset.visible ? reset.height : 0)

    Text {
        id: titleText
        anchors.verticalCenter: parent.verticalCenter
        textFormat: Text.PlainText
        text: heading.title
        color: heading.sub ? heading.kaiki.fg1 : heading.kaiki.fg0
        font.family: heading.kaiki.fontUI
        font.pixelSize: heading.sub ? 12 : 13
        font.bold: true
    }

    SettingSourceDot {
        id: dot
        kaiki: heading.kaiki
        visible: heading.overridden
        anchors.left: titleText.right
        anchors.leftMargin: 8
        anchors.verticalCenter: titleText.verticalCenter
    }

    Text {
        anchors.left: dot.visible ? dot.right : titleText.right
        anchors.leftMargin: 8
        anchors.right: reset.visible ? reset.left : parent.right
        anchors.rightMargin: reset.visible ? 12 : 0
        anchors.baseline: titleText.baseline
        elide: Text.ElideRight
        textFormat: Text.PlainText
        text: heading.note
        color: heading.warn ? heading.kaiki.warn : heading.kaiki.noteColor
        font.family: heading.kaiki.fontUI
        font.pixelSize: 11
    }

    SettingButton {
        id: reset
        visible: heading.resetLabel !== ""
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        kaiki: heading.kaiki
        label: heading.resetLabel
        implicitHeight: 26
        bold: false
        textColor: heading.kaiki.accent1
        dim: !heading.resettable
        onClicked: if (heading.resettable) heading.resetRequested()
    }
}
