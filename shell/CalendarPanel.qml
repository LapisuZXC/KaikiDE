import QtQuick
import QtQuick.Layouts
import QtQuick.Controls

ColumnLayout {
    id: panel
    property var kaiki: null
    property var shellRoot: null

    property date today: new Date()
    property int viewYear: today.getFullYear()
    property int viewMonth: today.getMonth() + 1
    property string selectedDay: formatDateISO(today)
    property var monthMarkers: ({})
    property var dayItems: []
    // The day dayItems belong to: it trails selectedDay while the next day loads,
    // and a click meanwhile must reach the note whose rows are on screen.
    property string dayItemsDay: ""
    property var gridCells: []
    property string statusMsg: ""

    spacing: 12
    focus: true

    Keys.onPressed: function(event) {
        if (timeInput.activeFocus || titleInput.activeFocus) return;
        if (event.key === Qt.Key_Left || event.key === Qt.Key_H) { shiftSelectedDay(-1); event.accepted = true; }
        else if (event.key === Qt.Key_Right || event.key === Qt.Key_L) { shiftSelectedDay(1); event.accepted = true; }
        else if (event.key === Qt.Key_Up || event.key === Qt.Key_K) { shiftSelectedDay(-7); event.accepted = true; }
        else if (event.key === Qt.Key_Down || event.key === Qt.Key_J) { shiftSelectedDay(7); event.accepted = true; }
        else if (event.key === Qt.Key_BracketLeft) { shiftMonth(-1); event.accepted = true; }
        else if (event.key === Qt.Key_BracketRight) { shiftMonth(1); event.accepted = true; }
        else if (event.key === Qt.Key_T) { jumpToday(); event.accepted = true; }
        else if (event.key === Qt.Key_S) { openSettings(); event.accepted = true; }
        else if (event.key === Qt.Key_Space && kaiki) {
            kaiki.call("v1/pomodoro.toggle", null, function() { kaiki.refreshPomodoro(); });
            event.accepted = true;
        }
    }

    // The settings hub's Calendar section replaces this panel in the window.
    function openSettings() {
        if (shellRoot) shellRoot.openPanel("settings", "calendar");
    }

    function pad2(n) { return n < 10 ? "0" + n : "" + n; }
    function formatDateISO(d) { return d.getFullYear() + "-" + pad2(d.getMonth() + 1) + "-" + pad2(d.getDate()); }
    function formatMMSS(sec) {
        var s = Math.max(0, sec || 0);
        return pad2(Math.floor(s / 60)) + ":" + pad2(s % 60);
    }

    function rebuildMonthGrid() {
        var first = new Date(viewYear, viewMonth - 1, 1);
        var startOffset = (first.getDay() + 6) % 7; // Monday = 0
        var daysInMonth = new Date(viewYear, viewMonth, 0).getDate();
        var cells = [];
        for (var i = 0; i < startOffset; i++) cells.push(0);
        for (var d = 1; d <= daysInMonth; d++) cells.push(d);
        while (cells.length % 7 !== 0) cells.push(0);
        gridCells = cells;
    }

    function loadMonth() {
        rebuildMonthGrid();
        if (!kaiki) return;
        kaiki.call("v1/calendar.month", { year: viewYear, month: viewMonth }, function(res) {
            if (res && res.markers) monthMarkers = res.markers;
            else monthMarkers = ({});
        });
    }

    function loadDay() {
        if (!kaiki) return;
        var day = selectedDay;
        kaiki.call("v1/calendar.day", { day: day }, function(res) {
            if (day !== selectedDay) return;
            dayItemsDay = day;
            if (res && res.items) dayItems = res.items;
            else dayItems = [];
        });
    }

    // Changes one listed task. The line goes back as it was listed, so kaikid
    // refuses when the note holds something else there by now; either way the
    // rows are read again.
    function changeItem(method, item) {
        if (!kaiki) return;
        kaiki.call(method, { day: dayItemsDay, line_idx: item.line_idx, line: item.line }, function(res, err) {
            statusMsg = err ? (err.message || "The note was not changed") : "";
            loadDay();
            loadMonth();
        });
    }

    onSelectedDayChanged: statusMsg = ""

    function shiftMonth(delta) {
        var m = viewMonth + delta;
        if (m < 1) { m = 12; viewYear -= 1; }
        else if (m > 12) { m = 1; viewYear += 1; }
        viewMonth = m;
        loadMonth();
    }

    function shiftSelectedDay(deltaDays) {
        var parts = selectedDay.split("-");
        if (parts.length !== 3) return;
        var dt = new Date(parseInt(parts[0], 10), parseInt(parts[1], 10) - 1, parseInt(parts[2], 10) + deltaDays);
        selectedDay = formatDateISO(dt);
        if (dt.getFullYear() !== viewYear || (dt.getMonth() + 1) !== viewMonth) {
            viewYear = dt.getFullYear();
            viewMonth = dt.getMonth() + 1;
            loadMonth();
        }
        loadDay();
    }

    function jumpToday() {
        var now = new Date();
        selectedDay = formatDateISO(now);
        if (now.getFullYear() !== viewYear || (now.getMonth() + 1) !== viewMonth) {
            viewYear = now.getFullYear();
            viewMonth = now.getMonth() + 1;
            loadMonth();
        }
        loadDay();
    }

    onKaikiChanged: {
        if (kaiki) {
            loadMonth();
            loadDay();
        }
    }

    Connections {
        target: panel.kaiki
        function onEventReceived(topic) {
            if (topic === "calendar") {
                panel.loadMonth();
                panel.loadDay();
            }
        }
        function onConnectedChanged() {
            if (!panel.kaiki.connected) return;
            panel.loadMonth();
            panel.loadDay();
        }
    }

    // Top bar: Vault selector & Pomodoro bar
    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        Text {
            text: "Vault:"
            color: kaiki ? kaiki.muted : "#666670"
            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
            font.pixelSize: 11
        }

        Repeater {
            model: kaiki ? kaiki.vaults : []
            delegate: Rectangle {
                required property var modelData
                // An Obsidian vault can share the Local vault's name, so the source is compared too.
                property bool active: kaiki && kaiki.activeVault && kaiki.activeVault.name === modelData.name && kaiki.activeVault.source === modelData.source
                width: vLbl.implicitWidth + 18; height: 28; radius: 7
                color: active ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg1 : "#111114")
                Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                Text { textFormat: Text.PlainText; id: vLbl; anchors.centerIn: parent; text: modelData.source === "obsidian" ? "Obsidian: " + modelData.name : modelData.name; color: parent.active ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 11; font.bold: parent.active }
                MouseArea {
                    anchors.fill: parent; cursorShape: Qt.PointingHandCursor
                    onClicked: {
                        if (!kaiki) return;
                        kaiki.call("v1/calendar.set_vault", { name: modelData.name }, function() {
                            kaiki.refreshVaults();
                            panel.loadMonth();
                            panel.loadDay();
                        });
                    }
                }
            }
        }

        Item { Layout.fillWidth: true }

        // Pomodoro pill + controls
        Rectangle {
            color: kaiki ? kaiki.bg1 : "#111114"
            border.width: 1
            border.color: kaiki ? kaiki.accent2 : "#8e9099"
            radius: 8
            implicitWidth: pomoRow.implicitWidth + 16
            height: 32

            RowLayout {
                id: pomoRow
                anchors.centerIn: parent
                spacing: 6

                Text {
                    property var st: kaiki ? kaiki.pomodoro : ({})
                    text: "󱎫 " + (st.phase || "focus") + " " + panel.formatMMSS(st.remaining_sec) + " (" + (st.sessions_today || 0) + ")"
                    color: kaiki ? kaiki.fg0 : "#ededf0"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 11
                    font.bold: true
                }

                Repeater {
                    model: [
                        { label: kaiki && kaiki.pomodoro && kaiki.pomodoro.status === "running" ? "Pause" : "Start", method: "v1/pomodoro.toggle", params: null },
                        { label: "Skip", method: "v1/pomodoro.skip", params: null },
                        { label: "Reset", method: "v1/pomodoro.reset", params: null },
                        { label: "25/5", method: "v1/pomodoro.preset", params: { focus_min: 25, break_min: 5 } },
                        { label: "50/10", method: "v1/pomodoro.preset", params: { focus_min: 50, break_min: 10 } }
                    ]
                    delegate: Rectangle {
                        required property var modelData
                        width: pbTxt.implicitWidth + 12; height: 22; radius: 5
                        color: pbM.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
                        Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                        Text { id: pbTxt; anchors.centerIn: parent; text: modelData.label; color: pbM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg1 : "#a4a4ae"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 10; font.bold: true; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                        MouseArea {
                            id: pbM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                            onClicked: { if (kaiki) kaiki.call(modelData.method, modelData.params, function() { kaiki.refreshPomodoro(); }); }
                        }
                    }
                }

                // The lengths, the reminder lead and the vault are settings.
                Rectangle {
                    width: setTxt.implicitWidth + 12; height: 22; radius: 5
                    color: setM.containsMouse ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e")
                    Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                    Text { id: setTxt; anchors.centerIn: parent; text: "Settings"; color: setM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg1 : "#a4a4ae"); font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 10; font.bold: true; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                    MouseArea {
                        id: setM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                        onClicked: panel.openSettings()
                    }
                }
            }
        }
    }

    // Main split: Month grid (left) + Day items (right)
    RowLayout {
        Layout.fillWidth: true
        Layout.fillHeight: true
        spacing: 14

        // Left: Month grid
        Rectangle {
            Layout.preferredWidth: 330
            Layout.fillHeight: true
            radius: 12
            color: kaiki ? kaiki.bg1 : "#111114"
            border.width: 1
            border.color: kaiki ? kaiki.borderIn : "#27272e"

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 12
                spacing: 8

                RowLayout {
                    Layout.fillWidth: true
                    Rectangle {
                        width: 28; height: 26; radius: 6; color: kaiki ? kaiki.bg2 : "#19191e"
                        Text { anchors.centerIn: parent; text: "<"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.bold: true }
                        MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.shiftMonth(-1) }
                    }
                    Text {
                        text: panel.viewYear + "-" + panel.pad2(panel.viewMonth)
                        color: kaiki ? kaiki.fg0 : "#ededf0"
                        font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                        font.pixelSize: 13
                        font.bold: true
                        horizontalAlignment: Text.AlignHCenter
                        Layout.fillWidth: true
                    }
                    Rectangle {
                        width: 28; height: 26; radius: 6; color: kaiki ? kaiki.bg2 : "#19191e"
                        Text { anchors.centerIn: parent; text: ">"; color: kaiki ? kaiki.fg0 : "#ededf0"; font.bold: true }
                        MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: panel.shiftMonth(1) }
                    }
                }

                GridLayout {
                    Layout.fillWidth: true
                    columns: 7
                    rowSpacing: 4
                    columnSpacing: 4

                    Repeater {
                        model: ["Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"]
                        delegate: Text {
                            required property string modelData
                            Layout.fillWidth: true
                            horizontalAlignment: Text.AlignHCenter
                            text: modelData
                            color: kaiki ? kaiki.muted : "#666670"
                            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                            font.pixelSize: 10
                        }
                    }

                    Repeater {
                        model: panel.gridCells
                        delegate: Rectangle {
                            required property int modelData
                            property string isoDay: modelData > 0 ? (panel.viewYear + "-" + panel.pad2(panel.viewMonth) + "-" + panel.pad2(modelData)) : ""
                            property bool isSelected: isoDay !== "" && isoDay === panel.selectedDay
                            property var marker: modelData > 0 ? panel.monthMarkers["" + modelData] : null
                            property bool hasMarker: !!(marker && (marker.events > 0 || marker.tasks > 0 || marker.pending > 0))
                            Layout.fillWidth: true
                            height: 36
                            radius: 7
                            color: modelData === 0 ? "transparent" : (isSelected ? (kaiki ? kaiki.accent1 : "#dcdcde") : (kaiki ? kaiki.bg2 : "#19191e"))

                            Text {
                                visible: modelData > 0
                                anchors.centerIn: parent
                                anchors.verticalCenterOffset: -3
                                text: "" + modelData
                                color: isSelected ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.fg0 : "#ededf0")
                                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                                font.pixelSize: 11
                                font.bold: isSelected
                            }

                            Rectangle {
                                visible: parent.hasMarker
                                width: 5; height: 5; radius: 3
                                anchors.horizontalCenter: parent.horizontalCenter
                                anchors.bottom: parent.bottom
                                anchors.bottomMargin: 4
                                color: isSelected ? (kaiki ? kaiki.accent1Fg : "#09090b") : ((marker && marker.pending > 0) ? (kaiki ? kaiki.warn : "#cfc096") : (kaiki ? kaiki.ok : "#8fb89d"))
                            }

                            MouseArea {
                                enabled: modelData > 0
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    panel.selectedDay = parent.isoDay;
                                    panel.loadDay();
                                }
                            }
                        }
                    }
                }

                Item { Layout.fillHeight: true }
            }
        }

        // Right: Daily Agenda & Tasks
        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 8

            RowLayout {
                Layout.fillWidth: true
                Text {
                    text: "Daily Note · " + panel.selectedDay
                    color: kaiki ? kaiki.fg0 : "#ededf0"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 13
                    font.bold: true
                    Layout.fillWidth: true
                }
                Text {
                    text: panel.dayItems.length + " item(s)"
                    color: kaiki ? kaiki.muted : "#666670"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 11
                }
            }

            ListView {
                id: itemsList
                Layout.fillWidth: true
                Layout.fillHeight: true
                clip: true
                spacing: 6
                model: panel.dayItems

                delegate: Rectangle {
                    id: itemRow
                    required property var modelData
                    // One change per row: the rows are made anew once the note is read again.
                    property bool sent: false
                    function change(method) {
                        if (sent) return;
                        sent = true;
                        panel.changeItem(method, modelData);
                    }
                    width: itemsList.width
                    height: 38
                    radius: 8
                    color: kaiki ? kaiki.bg1 : "#111114"
                    border.width: 1
                    border.color: kaiki ? kaiki.borderIn : "#27272e"

                    RowLayout {
                        anchors.fill: parent
                        anchors.margins: 8
                        spacing: 8

                        Rectangle {
                            width: 20; height: 20; radius: 5
                            color: modelData.done ? (kaiki ? kaiki.ok : "#8fb89d") : (kaiki ? kaiki.bg2 : "#19191e")
                            border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e"
                            Text { anchors.centerIn: parent; text: modelData.done ? "✓" : ""; color: kaiki ? kaiki.accent1Fg : "#09090b"; font.bold: true; font.pixelSize: 11 }
                            MouseArea {
                                anchors.fill: parent; cursorShape: Qt.PointingHandCursor
                                onClicked: itemRow.change("v1/calendar.toggle")
                            }
                        }

                        Text {
                            visible: !!modelData.time_str
                            textFormat: Text.PlainText
                            text: modelData.time_str || ""
                            color: kaiki ? kaiki.accent1 : "#dcdcde"
                            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                            font.pixelSize: 11
                            font.bold: true
                        }

                        Text {
                            textFormat: Text.PlainText
                            text: modelData.title || ""
                            color: modelData.done ? (kaiki ? kaiki.muted : "#666670") : (kaiki ? kaiki.fg0 : "#ededf0")
                            font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                            font.pixelSize: 12
                            font.strikeout: !!modelData.done
                            elide: Text.ElideRight
                            Layout.fillWidth: true
                        }

                        Rectangle {
                            width: 22; height: 22; radius: 5
                            color: delM.containsMouse ? (kaiki ? kaiki.err : "#cf8c8c") : "transparent"
                            Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } }
                            Text { anchors.centerIn: parent; text: "✕"; color: delM.containsMouse ? (kaiki ? kaiki.accent1Fg : "#09090b") : (kaiki ? kaiki.muted : "#666670"); font.pixelSize: 11; Behavior on color { ColorAnimation { duration: kaiki ? kaiki.hoverMs : 0 } } }
                            MouseArea {
                                id: delM; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor
                                onClicked: itemRow.change("v1/calendar.delete")
                            }
                        }
                    }
                }
            }

            Text {
                visible: panel.statusMsg !== ""
                text: panel.statusMsg
                textFormat: Text.PlainText
                color: kaiki ? kaiki.warn : "#cfc096"
                font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                font.pixelSize: 11
                wrapMode: Text.Wrap
                Layout.fillWidth: true
            }

            // Quick add row
            RowLayout {
                Layout.fillWidth: true
                spacing: 8

                TextField {
                    id: timeInput
                    Layout.preferredWidth: 105
                    placeholderText: "HH:MM"
                    placeholderTextColor: kaiki ? kaiki.noteColor : "#a4a4ae"
                    color: kaiki ? kaiki.fg0 : "#ededf0"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 12
                    background: Rectangle { radius: 8; color: kaiki ? kaiki.bg1 : "#111114"; border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e" }
                }

                TextField {
                    id: titleInput
                    Layout.fillWidth: true
                    placeholderText: "New task or time block..."
                    placeholderTextColor: kaiki ? kaiki.noteColor : "#a4a4ae"
                    color: kaiki ? kaiki.fg0 : "#ededf0"
                    font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"
                    font.pixelSize: 12
                    background: Rectangle { radius: 8; color: kaiki ? kaiki.bg1 : "#111114"; border.width: 1; border.color: kaiki ? kaiki.borderIn : "#27272e" }
                    onAccepted: addItem()
                }

                Rectangle {
                    width: 68; height: 34; radius: 8
                    color: kaiki ? kaiki.accent1 : "#dcdcde"
                    Text { anchors.centerIn: parent; text: "Add"; color: kaiki ? kaiki.accent1Fg : "#09090b"; font.family: kaiki ? kaiki.fontUI : "JetBrainsMono Nerd Font"; font.pixelSize: 12; font.bold: true }
                    MouseArea { anchors.fill: parent; cursorShape: Qt.PointingHandCursor; onClicked: addItem() }
                }
            }
        }
    }

    function addItem() {
        if (!kaiki) return;
        var title = titleInput.text.trim();
        if (!title) return;
        kaiki.call("v1/calendar.add", {
            day: selectedDay,
            title: title,
            time: timeInput.text.trim()
        }, function(res, err) {
            if (!err) {
                titleInput.text = "";
                timeInput.text = "";
                loadDay();
                loadMonth();
            }
        });
    }
}
