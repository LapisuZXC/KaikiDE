import QtQuick
import QtQuick.Effects

// KaikiDE's login screen: hyprlock's look (configs/templates/hyprlock.conf.tmpl)
// for SDDM. SDDM provides sddm, config, keyboard, userModel, sessionModel and
// primaryScreen, and shows its embedded theme when this file fails to load.
Rectangle {
    id: root

    // A key missing from the config must not leave an invisible field.
    function setting(key, fallback) {
        const value = config[key];
        return value === undefined || value === "" ? fallback : value;
    }

    // The greeter runs without the session's scale factor, so sizes follow the
    // screen: 1 at the 1280x720 logical size the desktop is designed for.
    readonly property QtObject look: QtObject {
        readonly property real scale: Math.max(0.75, Math.min(root.width / 1280, root.height / 720))
        readonly property color bg0: root.setting("bg0", "#09090b")
        readonly property color bg1: root.setting("bg1", "#111114")
        readonly property color fg0: root.setting("fg0", "#ededf0")
        readonly property color fg1: root.setting("fg1", "#a4a4ae")
        readonly property color accent1: root.setting("accent1", "#dcdcde")
        readonly property color accent2: root.setting("accent2", "#8e9099")
        readonly property color warn: root.setting("warn", "#cfc096")
        readonly property color err: root.setting("err", "#cf8c8c")
        readonly property string fontUI: root.setting("fontUI", "sans-serif")
        readonly property string fontMono: root.setting("fontMono", "monospace")
        readonly property real radius: Number(root.setting("radius", 14)) * scale
        readonly property real borderWidth: Math.max(1, Number(root.setting("borderWidth", 1)) * scale)
    }

    property int userIndex: 0
    property int sessionIndex: 0
    property bool busy: false
    property string message: ""
    property date now: new Date()

    readonly property bool hasUsers: users.count > 0
    readonly property string userName: hasUsers ? (users.itemAt(userIndex)?.login ?? "") : nameField.text

    function wrap(index, by, count) {
        return count > 0 ? (index + by + count) % count : 0;
    }

    function submit() {
        if (busy || userName === "")
            return;
        busy = true;
        message = "";
        sddm.login(userName, password.text, sessionIndex);
    }

    width: 1280
    height: 720
    color: look.bg0

    // The models hand out their rows only to delegates.
    Repeater {
        id: users
        model: userModel
        delegate: Item {
            required property var model
            readonly property string login: model.name
            readonly property string title: model.realName || model.name
        }
    }

    Repeater {
        id: sessions
        model: sessionModel
        delegate: Item {
            required property var model
            readonly property string title: model.name
            readonly property string file: String(model.file)
        }
    }

    Component.onCompleted: {
        userIndex = Math.max(0, Math.min(userModel.lastIndex, users.count - 1));
        sessionIndex = Math.max(0, Math.min(sessionModel.lastIndex, sessions.count - 1));
        // Nobody has logged in yet, so there is no last session: take the one
        // KaikiDE's user units are made for, not the first in the list.
        if (userModel.lastUser === "") {
            for (let i = 0; i < sessions.count; i++) {
                if (sessions.itemAt(i).file.endsWith("hyprland-uwsm.desktop"))
                    sessionIndex = i;
            }
        }
        if (hasUsers)
            password.forceActiveFocus();
        else
            nameField.forceActiveFocus();
    }

    Connections {
        target: sddm
        function onLoginFailed() {
            root.busy = false;
            root.message = "Wrong password";
            password.text = "";
            password.forceActiveFocus();
        }
        function onInformationMessage(message) {
            root.message = message;
        }
    }

    Timer {
        interval: 1000
        running: true
        repeat: true
        onTriggered: root.now = new Date()
    }

    // Stays visible under the blur: without OpenGL the effect draws nothing,
    // and the plain wallpaper is still better than a flat color.
    Image {
        id: wallpaper
        anchors.fill: parent
        source: {
            const path = String(root.setting("background", ""));
            return path === "" ? "" : "file://" + path.split("/").map(encodeURIComponent).join("/");
        }
        fillMode: Image.PreserveAspectCrop
        sourceSize.width: 1920
        asynchronous: true
    }

    MultiEffect {
        anchors.fill: parent
        source: wallpaper
        visible: wallpaper.status === Image.Ready
        autoPaddingEnabled: false
        blurEnabled: true
        blur: 1
        blurMax: 40
        // The radius is in pixels: without this a larger screen looks sharper.
        blurMultiplier: Math.max(0, root.look.scale - 1)
    }

    Rectangle {
        anchors.fill: parent
        color: root.look.bg0
        opacity: root.setting("variant", "dark") === "light" ? 0.4 : 0.55
    }

    // One form, on the primary screen; the others show the wallpaper.
    Item {
        anchors.fill: parent
        visible: primaryScreen

        Column {
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: form.top
            anchors.bottomMargin: 44 * root.look.scale
            spacing: 4 * root.look.scale

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: Qt.formatTime(root.now, "HH:mm")
                color: root.look.fg0
                font.family: root.look.fontMono
                font.bold: true
                font.pixelSize: 104 * root.look.scale
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                text: root.now.toLocaleDateString(Qt.locale(), "dddd, dd MMMM")
                color: root.look.fg0
                font.family: root.look.fontUI
                font.pixelSize: 22 * root.look.scale
            }
        }

        Column {
            id: form
            anchors.horizontalCenter: parent.horizontalCenter
            y: parent.height * 0.56
            spacing: 12 * root.look.scale

            Chip {
                anchors.horizontalCenter: parent.horizontalCenter
                look: root.look
                visible: root.hasUsers
                enabled: users.count > 1
                hint: "User"
                text: (users.itemAt(root.userIndex)?.title ?? "") + (users.count > 1 ? "  ⇄" : "")
                onActivated: stepped(1)
                onStepped: by => {
                    root.userIndex = root.wrap(root.userIndex, by, users.count);
                    password.text = "";
                }
            }

            Field {
                id: nameField
                look: root.look
                visible: !root.hasUsers
                placeholder: "User name"
                onAccepted: password.forceActiveFocus()
            }

            Field {
                id: password
                look: root.look
                secret: true
                failed: root.message !== ""
                readOnly: root.busy
                placeholder: root.busy ? "Checking…" : "Password…"
                onEdited: root.message = ""
                onAccepted: root.submit()
            }

            // Fixed height: a message must not move the field.
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                height: 20 * root.look.scale
                text: root.message !== "" ? root.message : keyboard.capsLock ? "Caps Lock is on" : ""
                color: root.message !== "" ? root.look.err : root.look.warn
                font.family: root.look.fontUI
                font.pixelSize: 14 * root.look.scale
            }
        }

        Row {
            anchors.left: parent.left
            anchors.bottom: parent.bottom
            anchors.margins: 24 * root.look.scale
            spacing: 8 * root.look.scale

            Chip {
                look: root.look
                visible: sessions.count > 0
                hint: "Session"
                text: (sessions.itemAt(root.sessionIndex)?.title ?? "") + (sessions.count > 1 ? "  ⇄" : "")
                onActivated: stepped(1)
                onStepped: by => root.sessionIndex = root.wrap(root.sessionIndex, by, sessions.count)
            }
            Chip {
                look: root.look
                visible: keyboard.layouts.length > 1
                hint: "Keyboard layout"
                text: (keyboard.layouts[keyboard.currentLayout]?.shortName ?? "").toUpperCase()
                onActivated: stepped(1)
                onStepped: by => keyboard.currentLayout = root.wrap(keyboard.currentLayout, by, keyboard.layouts.length)
            }
        }

        Row {
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            anchors.margins: 24 * root.look.scale
            spacing: 8 * root.look.scale

            Chip {
                look: root.look
                visible: sddm.canSuspend
                text: "Suspend"
                onActivated: sddm.suspend()
            }
            Chip {
                look: root.look
                visible: sddm.canReboot
                text: "Restart"
                onActivated: sddm.reboot()
            }
            Chip {
                look: root.look
                visible: sddm.canPowerOff
                text: "Shut down"
                onActivated: sddm.powerOff()
            }
        }
    }
}
