import QtQuick
import QtQuick.Layouts

// A row of the Parts section: a built-in part with its switch, an installed
// pack with its state in words, or only words where a group has no rows. The
// first row of a group carries the group's title.
Item {
    id: row

    required property var kaiki
    // { kind: "part", "pack", "plugin" or "note", groupTitle } and the fields
    // of v1/features.list, v1/packs.get, v1/plugins.list, or { text, warn }.
    required property var modelData

    signal clicked()

    readonly property bool isPart: modelData.kind === "part"
    readonly property bool isPack: modelData.kind === "pack"
    // A plugin stands under the pack that brought it.
    readonly property bool isPlugin: modelData.kind === "plugin"
    readonly property bool broken: (isPack && modelData.status === "unreadable") || (isPlugin && modelData.state === "invalid")
    readonly property bool isOn: isPlugin ? modelData.state === "enabled" : !!modelData.enabled

    readonly property int astray: !isPack ? 0 : (modelData.enabled ? modelData.switched_off || [] : modelData.loaded || []).length
    readonly property string stateText: {
        if (isPlugin) return broken ? "cannot be loaded" : isOn ? "on" : "off";
        if (!isPack) return "";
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
    readonly property bool settled: isPart || isPlugin || (modelData.status === "installed" && astray === 0)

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
        if (row.isPart) return modelData.summary;
        if (row.isPlugin) return row.broken ? modelData.error || "" : modelData.description || "Plugin " + modelData.name;
        if (!row.isPack) return modelData.text;
        if (row.broken) return modelData.error || "";
        if (modelData.status === "pending") return "Finish it in a terminal: " + row.finish;
        var parts = [modelData.pack_version, modelData.files + (modelData.files === 1 ? " file" : " files")];
        if (modelData.lost_to && modelData.lost_to.length > 0) parts.push("some taken over by " + modelData.lost_to.join(", "));
        if (modelData.source) parts.push((modelData.pack ? modelData.pack + " from " : "from ") + modelData.source);
        return parts.filter(function(p) { return !!p; }).join(" · ");
    }

    width: ListView.view.width
    height: column.implicitHeight

    Column {
        id: column
        width: parent.width

        Text {
            visible: row.modelData.groupTitle !== ""
            topPadding: 10
            bottomPadding: 4
            leftPadding: 6
            textFormat: Text.PlainText
            text: row.modelData.groupTitle
            color: row.kaiki.accent1
            font.family: row.kaiki.fontUI
            font.pixelSize: 11
            font.bold: true
        }

        Rectangle {
            id: card
            readonly property bool acts: row.isPart || row.isPack || row.isPlugin

            x: row.modelData.nested ? 16 : 0
            width: parent.width - x
            height: Math.max(acts ? 46 : 0, lines.implicitHeight + 14)
            radius: row.kaiki.corner(6)
            color: !acts ? "transparent" : rowMouse.containsMouse ? row.kaiki.bg2 : row.kaiki.bg1
            Behavior on color { ColorAnimation { duration: row.kaiki.hoverMs } }
            border.width: acts ? 1 : 0
            border.color: row.broken ? row.kaiki.err : row.kaiki.borderIn

            SettingFocusRing {
                kaiki: row.kaiki
                visible: row.ListView.isCurrentItem && row.ListView.view.activeFocus
            }

            MouseArea {
                id: rowMouse
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: card.acts ? Qt.PointingHandCursor : Qt.ArrowCursor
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
                    visible: card.acts
                    Layout.fillWidth: true
                    spacing: 10

                    Text {
                        Layout.fillWidth: true
                        textFormat: Text.PlainText
                        text: (row.isPack ? row.modelData.name : row.modelData.title || row.modelData.name) || ""
                        color: row.isOn || !row.settled ? row.kaiki.fg0 : row.kaiki.fg1
                        font.family: row.kaiki.fontUI
                        font.pixelSize: 12
                        font.bold: true
                        elide: Text.ElideMiddle
                    }
                    Text {
                        visible: row.isPack || row.isPlugin
                        textFormat: Text.PlainText
                        text: row.stateText
                        color: row.broken ? row.kaiki.err : !row.settled ? row.kaiki.warn : row.isOn ? row.kaiki.ok : row.kaiki.noteColor
                        font.family: row.kaiki.fontUI
                        font.pixelSize: 11
                    }
                    SettingSwitch {
                        visible: row.isPart
                        kaiki: row.kaiki
                        on: row.isPart && row.isOn
                    }
                }
                Text {
                    Layout.fillWidth: true
                    textFormat: Text.PlainText
                    text: row.about
                    color: row.modelData.warn ? row.kaiki.warn : row.kaiki.noteColor
                    font.family: row.kaiki.fontUI
                    font.pixelSize: 11
                    elide: row.isPack ? Text.ElideMiddle : row.isPlugin ? Text.ElideRight : Text.ElideNone
                    wrapMode: row.isPack || row.isPlugin ? Text.NoWrap : Text.Wrap
                }
                Text {
                    visible: row.isPart
                    Layout.fillWidth: true
                    textFormat: Text.PlainText
                    text: row.isPart ? (row.modelData.away ? row.modelData.away + ". " : "") + "Off takes away " + row.modelData.off + ". It keeps " + row.modelData.stays + "." : ""
                    color: row.kaiki.noteColor
                    font.family: row.kaiki.fontUI
                    font.pixelSize: 11
                    wrapMode: Text.Wrap
                }
            }
        }
    }
}
