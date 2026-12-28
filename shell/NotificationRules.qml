import QtQuick
import QtQuick.Layouts

// The hub's Rules tab: one row per app that notified you or has a rule.
// Mute sends an app's notifications to the hub already read, with no popup,
// sound or count; Popups off keeps them on the bell only; the sound plays
// for each new one. kaikid writes the choice to notifications.json.
Flickable {
    id: rules

    required property var center
    required property var kaiki

    // A short list from the freedesktop sound theme; a path set by hand
    // (`kaiki notify rule <app> sound /path`) joins it for its app.
    readonly property var sounds: ["", "silent", "message-new-instant", "message", "bell", "complete", "dialog-information", "dialog-warning"]

    readonly property var apps: {
        center.revision;
        const out = center.appOrder();
        for (const app of Object.keys(center.rules).sort()) {
            if (!out.includes(app)) out.push(app);
        }
        return out;
    }

    function ruleOf(app) {
        return center.rules[app] || { mute: false, popup: true, sound: "" };
    }

    function nameOf(app) {
        const e = center.history.find(x => x.app === app);
        return e ? e.appName : app;
    }

    function soundLabel(s) {
        // "" keeps the sound of the urgency; "silent" plays none, not even
        // the one the app sends.
        if (!s) return "Default sound";
        if (s === "silent") return "Silent";
        return s.startsWith("/") ? s.split("/").pop() : s;
    }

    function nextSound(cur) {
        const list = sounds.includes(cur) ? sounds : sounds.concat([cur]);
        return list[(list.indexOf(cur) + 1) % list.length];
    }

    contentHeight: col.implicitHeight + 12
    clip: true
    boundsBehavior: Flickable.StopAtBounds

    Column {
        id: col
        width: rules.width - 6
        spacing: 8

        Text {
            width: col.width
            text: "Critical notifications break through every rule, as through Do Not Disturb."
            color: rules.kaiki.noteColor
            font.family: rules.kaiki.fontUI
            font.pixelSize: 11
            wrapMode: Text.Wrap
        }

        Repeater {
            model: rules.apps

            Rectangle {
                id: row
                required property string modelData
                readonly property var rule: { rules.center.revision; return rules.ruleOf(modelData); }
                readonly property bool custom: { rules.center.revision; return rules.center.rules[modelData] !== undefined; }

                width: col.width
                implicitHeight: rowLayout.implicitHeight + 16
                radius: rules.kaiki.corner(8)
                color: rules.kaiki.bg1
                border.width: 1
                border.color: row.custom ? rules.kaiki.accent1 : rules.kaiki.borderIn

                ColumnLayout {
                    id: rowLayout
                    anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter; margins: 8 }
                    spacing: 6

                    RowLayout {
                        Layout.fillWidth: true
                        spacing: 8
                        Text {
                            text: rules.center.kanjiFor(row.modelData)
                            color: rules.kaiki.accent1
                            font.family: rules.kaiki.fontCJK
                            font.pixelSize: 16
                        }
                        Text {
                            textFormat: Text.PlainText
                            text: rules.nameOf(row.modelData)
                            color: rules.kaiki.fg0
                            font.family: rules.kaiki.fontUI
                            font.pixelSize: 12
                            font.bold: true
                            elide: Text.ElideRight
                            Layout.fillWidth: true
                        }
                        NotificationLink {
                            kaiki: rules.kaiki
                            visible: row.custom
                            text: "reset"
                            onClicked: rules.center.setRule(row.modelData, { reset: true })
                        }
                    }

                    Flow {
                        Layout.fillWidth: true
                        spacing: 6
                        SettingButton {
                            implicitHeight: 24
                            padding: 8
                            kaiki: rules.kaiki
                            label: row.rule.mute ? "󰂛 Muted" : "󰂚 Mute"
                            on: row.rule.mute
                            onClicked: rules.center.setRule(row.modelData, { mute: !row.rule.mute })
                        }
                        SettingButton {
                            implicitHeight: 24
                            padding: 8
                            kaiki: rules.kaiki
                            label: row.rule.popup ? "Popups on" : "Popups off"
                            on: !row.rule.popup
                            dim: row.rule.mute
                            onClicked: rules.center.setRule(row.modelData, { popup: !row.rule.popup })
                        }
                        SettingButton {
                            implicitHeight: 24
                            padding: 8
                            kaiki: rules.kaiki
                            label: "♪ " + rules.soundLabel(row.rule.sound)
                            on: row.rule.sound !== ""
                            dim: row.rule.mute
                            onClicked: {
                                const s = rules.nextSound(row.rule.sound);
                                rules.center.setRule(row.modelData, { sound: s });
                                if (s !== "silent") rules.center.previewSound(s);
                            }
                        }
                        SettingButton {
                            implicitHeight: 24
                            padding: 8
                            kaiki: rules.kaiki
                            visible: row.rule.sound !== "" && row.rule.sound !== "silent"
                            label: "▶"
                            onClicked: rules.center.previewSound(row.rule.sound)
                        }
                    }
                }
            }
        }

        Column {
            visible: rules.apps.length === 0
            width: col.width
            topPadding: 60
            spacing: 6
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "律"
                color: rules.kaiki.muted
                font.family: rules.kaiki.fontCJK
                font.pixelSize: 36
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: "No apps yet. An app appears here once it notifies you."
                color: rules.kaiki.noteColor
                font.family: rules.kaiki.fontUI
                font.pixelSize: 11
            }
        }
    }
}
