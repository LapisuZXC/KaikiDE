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
    signal activated()
    // The reply field gives the keyboard back to the frame.
    signal replyLeft()

    readonly property bool isLong: root.entry.body !== "" && bodyText.implicitHeight > bodyText.font.pixelSize * 1.45 * 3 + 1
    readonly property bool isSystem: root.center.isSystemEntry(root.entry)
    // What the keys do for this notification while it has the focus.
    readonly property string keysHint: ["Enter open", "Delete dismiss", isLong ? "E more or less" : "", "C copy",
        isSystem ? "T terminal" : "", actions.length > 1 ? "1-" + Math.min(9, actions.length) + " its buttons" : (actions.length === 1 ? "1 its button" : ""),
        root.entry.hasReply ? "R reply" : "", "Tab next tab", "Esc close"].filter(s => s !== "").join(" · ")

    function copy() {
        Quickshell.clipboardText = (root.entry.summary ? root.entry.summary + "\n" : "") + bodyText.getText(0, bodyText.length).replace(/[\u2028\u2029]/g, "\n");
    }

    // The keys of the frame around, which is the focus stop: everything a
    // click can do in here has one. True when the key was used.
    function handleKey(event) {
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return false;
        const key = root.kaiki.shortcutKey(event);
        if (event.isAutoRepeat && (key === Qt.Key_Delete || key === Qt.Key_Return || key === Qt.Key_Enter)) return true;
        if (key === Qt.Key_Return || key === Qt.Key_Enter) root.activated();
        else if (key === Qt.Key_Delete) root.dismissed();
        else if (key === Qt.Key_E && isLong) expanded = !expanded;
        else if (key === Qt.Key_C) copy();
        else if (key === Qt.Key_T && isSystem) root.center.openTerminal({ show: root.entry.nid });
        else if (key === Qt.Key_R && root.entry.hasReply) replyField.forceActiveFocus();
        else if (key >= Qt.Key_1 && key < Qt.Key_1 + Math.min(9, actions.length)) root.center.invokeAction(root.entry.nid, actions[key - Qt.Key_1].id);
        else return false;
        return true;
    }

    // The sender's buttons and inline reply; kaikid drops a notification whose
    // sender closed it, so whatever is shown can still be acted on.
    readonly property var actions: (root.entry.actions || []).filter(a => a.id !== "default")

    spacing: 5

    // The body as rich text. kaikid sends it ready to show (only the markup the
    // notification specification allows, with checked links); a body it sent
    // no rich text for is plain text.
    readonly property string bodyHtml: {
        const html = root.entry.bodyHtml || root.entry.body.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/\r?\n/g, "<br>");
        return "<style>a { color: " + root.kaiki.accent1 + "; }</style>" + html;
    }

    // kaikid opens files: it looks at what the file is first, so a click on a
    // sender's link never starts a program.
    function openLink(link) {
        if (/^(https?:\/\/|mailto:)/i.test(link)) Qt.openUrlExternally(link);
        else if (/^file:\/\//i.test(link)) root.center.openFile(link);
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
            color: root.kaiki.noteColor
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
        }
        Text {
            textFormat: Text.PlainText
            text: root.entry.appName
            color: root.kaiki.fg1
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
            elide: Text.ElideRight
            Layout.fillWidth: true
        }
        Text {
            text: Qt.formatTime(root.entry.time, "hh:mm")
            color: root.kaiki.noteColor
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
        }
        Text {
            text: "✕"
            color: closeHover.containsMouse ? root.kaiki.err : root.kaiki.noteColor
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
        textFormat: Text.PlainText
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
            text: root.bodyHtml
            color: root.kaiki.fg1
            selectionColor: root.kaiki.accent1
            selectedTextColor: root.kaiki.accent1Fg
            font.family: root.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: TextEdit.Wrap
            onLinkActivated: link => root.openLink(link)
        }

        // Where a link really goes: its text is the sender's word.
        ToolTip {
            id: linkTip
            visible: bodyText.hoveredLink !== ""
            delay: 300
            x: 0
            y: parent.height + 4
            width: Math.min(implicitWidth, parent.width)
            padding: 6
            contentItem: Text {
                textFormat: Text.PlainText
                text: bodyText.hoveredLink
                color: root.kaiki.fg1
                font.family: root.kaiki.fontUI
                font.pixelSize: 11
                wrapMode: Text.WrapAnywhere
                maximumLineCount: 4
                elide: Text.ElideRight
            }
            background: Rectangle {
                color: root.kaiki.bg0
                border.width: 1
                border.color: root.kaiki.borderIn
                radius: root.kaiki.corner(6)
            }
        }
    }

    RowLayout {
        visible: !root.compact && (root.isLong || root.isSystem)
        Layout.fillWidth: true
        spacing: 10
        NotificationLink {
            kaiki: root.kaiki
            settingFocusable: false
            visible: root.isLong
            text: root.expanded ? "less" : "more"
            onClicked: root.expanded = !root.expanded
        }
        NotificationLink {
            kaiki: root.kaiki
            settingFocusable: false
            visible: root.isSystem
            text: "terminal"
            onClicked: root.center.openTerminal({ show: root.entry.nid })
        }
        NotificationLink {
            kaiki: root.kaiki
            settingFocusable: false
            visible: root.isLong
            text: "copy"
            onClicked: root.copy()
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
                radius: root.kaiki.corner(6)
                color: actHover.containsMouse ? root.kaiki.accent1 : root.kaiki.bg2
                border.width: 1
                border.color: root.kaiki.borderIn
                Text {
                    id: actLabel
                    anchors.centerIn: parent
                    textFormat: Text.PlainText
                    text: modelData.label
                    color: actHover.containsMouse ? root.kaiki.accent1Fg : root.kaiki.fg0
                    font.family: root.kaiki.fontUI
                    font.pixelSize: 11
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
        PanelField {
            id: replyField
            Layout.fillWidth: true
            Layout.preferredHeight: 28
            kaiki: root.kaiki
            font.pixelSize: 11
            // Back to the notification; the text stays.
            claimsEscape: true
            onEscaped: root.replyLeft()
            onAccepted: if (text !== "") root.center.reply(root.entry.nid, text)

            // Not placeholderText, which would read a sender's words as markup.
            Text {
                visible: replyField.length === 0 && replyField.preeditText === ""
                x: replyField.leftPadding
                width: replyField.width - replyField.leftPadding - replyField.rightPadding
                anchors.verticalCenter: parent.verticalCenter
                textFormat: Text.PlainText
                text: root.entry.replyPlaceholder || ("Reply to " + root.entry.appName + "…")
                color: root.kaiki.noteColor
                font: replyField.font
                elide: Text.ElideRight
            }
        }
    }
}
