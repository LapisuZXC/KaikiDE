import QtQuick

// The place of the desktop clock, picked on a small screen. Each place is a
// focus stop of its own, so the arrows of SettingsSection move between them
// the way they lie. The names stand beside the screen: the chosen one, and the
// one Enter or a click would pick.
Row {
    id: places

    required property var kaiki
    property string value: ""
    // The field this setting writes, as the tab's `sources` name it.
    property string sourceKey: ""
    // [{ id, label, x, y }], x and y from 0 (left, top) to 1.
    readonly property var options: [
        { id: "top-left", label: "Top left", x: 0, y: 0 },
        { id: "top-center", label: "Top center", x: 0.5, y: 0 },
        { id: "top-right", label: "Top right", x: 1, y: 0 },
        { id: "center", label: "Center", x: 0.5, y: 0.5 },
        { id: "bottom-left", label: "Bottom left", x: 0, y: 1 },
        { id: "bottom-right", label: "Bottom right", x: 1, y: 1 }
    ]
    property string pointedId: ""
    property string focusedId: ""
    readonly property string candidate: pointedId !== "" ? pointedId : focusedId

    signal picked(string id)

    function labelOf(id) {
        var option = options.find(function(o) { return o.id === id; });
        return option ? option.label : id;
    }

    spacing: 14

    Rectangle {
        id: screen
        width: 192
        height: 108
        radius: places.kaiki.corner(8)
        color: places.kaiki.bg0
        border.width: 1
        border.color: places.kaiki.borderIn

        // The bar: it says which edge is the top.
        Rectangle {
            x: 8
            y: 6
            width: parent.width - 16
            height: 4
            radius: places.kaiki.corner(2)
            color: places.kaiki.muted
            opacity: 0.6
        }

        Item {
            id: desk
            anchors.fill: parent
            anchors.margins: 8
            anchors.topMargin: 16

            Repeater {
                model: places.options
                delegate: Rectangle {
                    id: place
                    required property var modelData
                    property bool settingFocusable: true
                    readonly property bool on: places.value === modelData.id

                    x: modelData.x * (desk.width - width)
                    y: modelData.y * (desk.height - height)
                    width: 54
                    height: 24
                    radius: places.kaiki.corner(6)
                    color: on ? places.kaiki.accent1 : (mouse.containsMouse ? places.kaiki.borderIn : places.kaiki.bg2)
                    Behavior on color { ColorAnimation { duration: places.kaiki.hoverMs } }
                    border.width: 1
                    border.color: places.kaiki.borderIn

                    Accessible.role: Accessible.RadioButton
                    Accessible.name: modelData.label
                    Accessible.checked: on

                    onActiveFocusChanged: {
                        if (activeFocus) places.focusedId = modelData.id;
                        else if (places.focusedId === modelData.id) places.focusedId = "";
                    }
                    Keys.onPressed: function(event) {
                        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                            places.picked(modelData.id);
                            event.accepted = true;
                        }
                    }

                    SettingFocusRing {
                        kaiki: places.kaiki
                        visible: place.activeFocus
                        onAccent: place.on
                    }

                    MouseArea {
                        id: mouse
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onContainsMouseChanged: {
                            if (containsMouse) places.pointedId = place.modelData.id;
                            else if (places.pointedId === place.modelData.id) places.pointedId = "";
                        }
                        onClicked: places.picked(place.modelData.id)
                    }
                }
            }
        }
    }

    Column {
        anchors.verticalCenter: screen.verticalCenter
        spacing: 4

        Text {
            textFormat: Text.PlainText
            text: places.value !== "" ? places.labelOf(places.value) : "Not known"
            color: places.kaiki.fg0
            font.family: places.kaiki.fontUI
            font.pixelSize: 12
            font.bold: true
        }
        // Keeps its line when it is empty, so the name above does not move.
        Text {
            textFormat: Text.PlainText
            text: places.candidate !== "" && places.candidate !== places.value ? "Move to " + places.labelOf(places.candidate).toLowerCase() : " "
            color: places.kaiki.noteColor
            font.family: places.kaiki.fontUI
            font.pixelSize: 11
        }
    }
}
