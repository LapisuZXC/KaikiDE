import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import Quickshell

// The content of one notification, shared by the talisman and the plain card:
// app and time, summary, body (three lines until expanded, selectable, links and
// paths that open, copy), image, the sender's actions and the inline reply. The
// frame around it, and how it appears and leaves, belong to the caller.
ColumnLayout {
    id: root

    required property var kaiki
    required property var center
    required property var entry
    // A popup is compact: no expanding, no selection, no reply box.
    property bool compact: false
    property bool expanded: false

    signal dismissed()

    // The sender's buttons and inline reply; kaikid drops a notification whose
    // sender closed it, so whatever is shown can still be acted on.
    readonly property var actions: (root.entry.actions || []).filter(a => a.id !== "default")

    spacing: 5

    // The body as rich text. Markup from the sender is kept (the server says it
    // supports it); plain text is escaped, and bare URLs and absolute paths
    // become links, so they open on click.
    function bodyHtml(raw) {
        let s = raw;
        if (!/<\/?[a-z][^>]*>/i.test(raw)) {
            s = s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
            s = s.replace(/(https?:\/\/[^\s<]+)/g, '<a href="$1">$1</a>');
            s = s.replace(/(^|[\s(])(\/(?:[\w.\-@+]+\/)*[\w.\-@+]+)/g, '$1<a href="file://$2">$2</a>');
            s = s.replace(/\n/g, "<br>");
        }
        return "<style>a { color: " + root.kaiki.accent1 + "; }</style>" + s;
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: 6

        Image {
            visible: status === Image.Ready
            source: root.center.iconSource(root.entry.appIcon)
            sourceSize: Qt.size(16, 16)
            Layout.preferredWidth: 16
            Layout.preferredHeight: 16
        }
        Text {
            visible: !!root.entry.muted
            text: "󰂛"
            color: root.kaiki.muted
            font.family: root.kaiki.fontUI
            font.pixelSize: 10
        }
        Text {
            text: root.entry.appName
            color: root.kaiki.fg1
            font.family: root.kaiki.fontUI
            font.pixelSize: 10
            elide: Text.ElideRight
            Layout.fillWidth: true
        }
        Text {
            text: Qt.formatTime(root.entry.time, "hh:mm")
            color: root.kaiki.muted
            font.family: root.kaiki.fontUI
            font.pixelSize: 10
        }
        Text {
            text: "✕"
            color: closeHover.containsMouse ? root.kaiki.err : root.kaiki.muted
            font.pixelSize: 11
            MouseArea {
                id: closeHover
                anchors.fill: parent
                anchors.margins: -4
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onClicked: root.dismissed()
            }
        }
    }

    Text {
        text: root.entry.summary
        visible: text !== ""
        color: root.kaiki.fg0
        font.family: root.kaiki.fontUI
        font.pixelSize: 12
        font.bold: true
        wrapMode: Text.Wrap
        maximumLineCount: 2
        elide: Text.ElideRight
        Layout.fillWidth: true
    }

    // Long text: three lines until expanded, then all of it,
    // selectable, with links and paths that open on click.
    Item {
        visible: root.entry.body !== ""
        Layout.fillWidth: true
        implicitHeight: (root.expanded && !root.compact) ? bodyText.implicitHeight : Math.min(bodyText.implicitHeight, bodyText.font.pixelSize * 1.45 * 3)
        clip: true

        TextEdit {
            id: bodyText
            width: parent.width
            readOnly: true
            selectByMouse: !root.compact
            // Read-only text: selectable, but no caret.
            cursorDelegate: Item {}
            textFormat: TextEdit.RichText
            text: root.bodyHtml(root.entry.body)
            color: root.kaiki.fg1
            selectionColor: root.kaiki.accent1
            selectedTextColor: root.kaiki.accent1Fg
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: TextEdit.Wrap
            onLinkActivated: link => Qt.openUrlExternally(link)
        }
    }

    RowLayout {
        readonly property bool long: root.entry.body !== "" && bodyText.implicitHeight > bodyText.font.pixelSize * 1.45 * 3 + 1
        visible: !root.compact && (long || root.center.isSystemEntry(root.entry))
        Layout.fillWidth: true
        spacing: 10
        Text {
            visible: parent.long
            text: root.expanded ? "less" : "more"
            color: root.kaiki.accent1
            font.family: root.kaiki.fontUI
            font.pixelSize: 10
            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: root.expanded = !root.expanded
            }
        }
        Text {
            visible: root.center.isSystemEntry(root.entry)
            text: "terminal"
            color: root.kaiki.accent1
            font.family: root.kaiki.fontUI
            font.pixelSize: 10
            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: root.center.openTerminal({ show: root.entry.nid })
            }
        }
        Text {
            visible: parent.long
            text: "copy"
            color: root.kaiki.accent1
            font.family: root.kaiki.fontUI
            font.pixelSize: 10
            MouseArea {
                anchors.fill: parent
                cursorShape: Qt.PointingHandCursor
                onClicked: Quickshell.clipboardText = (root.entry.summary ? root.entry.summary + "\n" : "") + bodyText.getText(0, bodyText.length)
            }
        }
    }

    Image {
        visible: root.entry.image !== "" && status === Image.Ready
        // A path (kaikid writes image data to PNGs) or an icon name.
        source: root.center.iconSource(root.entry.image)
        fillMode: Image.PreserveAspectFit
        asynchronous: true
        Layout.fillWidth: true
        Layout.maximumHeight: root.compact ? 90 : 160
        sourceSize.width: 480
    }

    // The sender's buttons; "default" is the click on the root.
    Flow {
        Layout.fillWidth: true
        spacing: 6
        visible: actionsRep.count > 0
        Repeater {
            id: actionsRep
            model: root.actions
            Rectangle {
                required property var modelData
                implicitWidth: actLabel.implicitWidth + 14
                implicitHeight: 22
                radius: 3
                color: actHover.containsMouse ? root.kaiki.accent1 : root.kaiki.bg2
                border.width: 1
                border.color: root.kaiki.borderIn
                Text {
                    id: actLabel
                    anchors.centerIn: parent
                    text: modelData.label
                    color: actHover.containsMouse ? root.kaiki.accent1Fg : root.kaiki.fg0
                    font.family: root.kaiki.fontUI
                    font.pixelSize: 10
                }
                MouseArea {
                    id: actHover
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.center.invokeAction(root.entry.nid, modelData.id)
                }
            }
        }
    }

    RowLayout {
        visible: !root.compact && !!root.entry.hasReply
        Layout.fillWidth: true
        spacing: 6
        TextField {
            id: replyField
            Layout.fillWidth: true
            placeholderText: root.entry.replyPlaceholder || ("Reply to " + root.entry.appName + "…")
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
            color: root.kaiki.fg0
            background: Rectangle {
                radius: 3
                color: root.kaiki.bg0
                border.width: 1
                border.color: replyField.activeFocus ? root.kaiki.accent1 : root.kaiki.borderIn
            }
            onAccepted: if (text !== "") root.center.reply(root.entry.nid, text)
        }
    }
}
