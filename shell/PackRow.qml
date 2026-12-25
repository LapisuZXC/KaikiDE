import QtQuick
import QtQuick.Layouts

// A row of the Packs section: the pack, its state in words, and how much it
// brought from where.
Rectangle {
    id: row

    required property var kaiki
    required property var modelData

    signal clicked()

    readonly property int astray: (modelData.enabled ? modelData.switched_off || [] : modelData.loaded || []).length
    readonly property string stateText: {
        switch (modelData.status) {
        case "pending": return "its last apply did not finish";
        case "removing": return "its removal did not finish";
        case "enabling": return "turning it on did not finish";
        case "disabling": return "turning it off did not finish";
        case "unreadable": return "its record cannot be read";
        }
        if (row.astray === 0) return modelData.enabled ? "on" : "off";
        return modelData.enabled ? "on, but " + count(row.astray) + " switched off" : "off, but " + count(row.astray) + " in use";
    }
    readonly property bool settled: modelData.status === "installed" && astray === 0

    function count(n) {
        return n + (n === 1 ? " file is" : " files are");
    }

    // What finishes an apply, for a source a shell takes as it is written.
    readonly property string finish: {
        var from = modelData.source || "";
        if (!/^[\w@%+=:,.\/~-]+$/.test(from)) from = "<source>";
        return "kaiki pack apply " + (modelData.pack ? "--pack=" + modelData.pack + " " : "") + from;
    }
    readonly property string about: {
        if (modelData.status === "unreadable") return modelData.error || "";
        if (modelData.status === "pending") return "Finish it in a terminal: " + row.finish;
        var parts = [modelData.pack_version, modelData.files + (modelData.files === 1 ? " file" : " files")];
        if (modelData.lost_to && modelData.lost_to.length > 0) parts.push("some taken over by " + modelData.lost_to.join(", "));
        if (modelData.source) parts.push((modelData.pack ? modelData.pack + " from " : "from ") + modelData.source);
        return parts.filter(function(p) { return !!p; }).join(" · ");
    }

    width: ListView.view.width
    height: Math.max(46, lines.implicitHeight + 14)
    radius: kaiki.corner(6)
    color: rowMouse.containsMouse ? kaiki.bg2 : kaiki.bg1
    Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
    border.width: 1
    border.color: modelData.status === "unreadable" ? kaiki.err : kaiki.borderIn

    SettingFocusRing {
        kaiki: row.kaiki
        visible: row.ListView.isCurrentItem && row.ListView.view.activeFocus
    }

    MouseArea {
        id: rowMouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: row.clicked()
    }

    ColumnLayout {
        id: lines
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.margins: 10
        anchors.verticalCenter: parent.verticalCenter
        spacing: 2

        RowLayout {
            Layout.fillWidth: true
            spacing: 10

            Text {
                Layout.fillWidth: true
                textFormat: Text.PlainText
                text: row.modelData.name
                color: row.modelData.enabled || !row.settled ? row.kaiki.fg0 : row.kaiki.fg1
                font.family: row.kaiki.fontUI
                font.pixelSize: 12
                font.bold: true
                elide: Text.ElideMiddle
            }
            Text {
                textFormat: Text.PlainText
                text: row.stateText
                color: row.modelData.status === "unreadable" ? row.kaiki.err : !row.settled ? row.kaiki.warn : row.modelData.enabled ? row.kaiki.ok : row.kaiki.noteColor
                font.family: row.kaiki.fontUI
                font.pixelSize: 11
            }
        }
        Text {
            Layout.fillWidth: true
            textFormat: Text.PlainText
            text: row.about
            color: row.kaiki.noteColor
            font.family: row.kaiki.fontUI
            font.pixelSize: 11
            elide: Text.ElideMiddle
        }
    }
}
