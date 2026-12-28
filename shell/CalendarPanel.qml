import QtQuick
import QtQuick.Layouts

ColumnLayout {
    id: panel
    required property var kaiki
    required property var shellRoot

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
    // One change at a time: the rows are made anew once the note is read again.
    property bool changing: false

    spacing: 12

    // The keyboard is on the month first; Tab and the letters lead away from it.
    onActiveFocusChanged: if (activeFocus) monthGrid.forceActiveFocus()

    // The letters work wherever the keyboard is, but for the text fields.
    Keys.onPressed: function(event) {
        if (timeInput.activeFocus || titleInput.activeFocus) return;
        if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
        switch (kaiki.shortcutKey(event)) {
        case Qt.Key_BracketLeft: shiftMonth(-1); break;
        case Qt.Key_BracketRight: shiftMonth(1); break;
        case Qt.Key_T: jumpToday(); break;
        case Qt.Key_S: openSettings(); break;
        case Qt.Key_A: titleInput.forceActiveFocus(); break;
        case Qt.Key_Space: if (!event.isAutoRepeat) pomodoro("v1/pomodoro.toggle", null); break;
        default: return;
        }
        event.accepted = true;
    }

    // A deletion that waits for its answer takes the Escape that would close
    // the window.
    Keys.onShortcutOverride: function(event) { event.accepted = event.key === Qt.Key_Escape && itemsList.removeArmed >= 0; }
    Keys.onEscapePressed: {
        itemsList.removeArmed = -1;
        status.say("");
    }

    function pomodoro(method, params) {
        kaiki.call(method, params, function(res, err) {
            if (err) status.say("The timer did not follow: " + err.message, true);
            kaiki.refreshPomodoro();
        });
    }

    function setVault(vault) {
        kaiki.call("v1/calendar.set_vault", { name: vault.name }, function(res, err) {
            status.say(err ? "The vault was not switched: " + err.message : "", true);
            kaiki.refreshVaults();
            loadMonth();
            loadDay();
        });
    }

    // The settings hub's Calendar section replaces this panel in the window.
    function openSettings() {
        shellRoot.openPanel("settings", "calendar");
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
        for (let i = 0; i < startOffset; i++) cells.push(0);
        for (let d = 1; d <= daysInMonth; d++) cells.push(d);
        while (cells.length % 7 !== 0) cells.push(0);
        gridCells = cells;
    }

    function loadMonth() {
        rebuildMonthGrid();
        kaiki.call("v1/calendar.month", { year: viewYear, month: viewMonth }, function(res) {
            if (res && res.markers) monthMarkers = res.markers;
            else monthMarkers = ({});
        });
    }

    function loadDay() {
        const day = selectedDay;
        kaiki.call("v1/calendar.day", { day: day }, function(res, err) {
            changing = false;
            if (day !== selectedDay) return;
            // What is on screen stays until kaikid is back.
            if (err && !kaiki.connected) return;
            if (err) status.say("The note cannot be read: " + err.message, true);
            dayItemsDay = day;
            dayItems = res && res.items ? res.items : [];
        });
    }

    // Changes one listed task. The line goes back as it was listed, so kaikid
    // refuses when the note holds something else there by now; either way the
    // rows are read again.
    function changeItem(method, item) {
        if (changing) return;
        changing = true;
        kaiki.call(method, { day: dayItemsDay, line_idx: item.line_idx, line: item.line }, function(res, err) {
            status.say(err ? "The note was not changed: " + err.message : "", true);
            loadDay();
            loadMonth();
        });
    }

    function addItem() {
        const title = titleInput.text.trim();
        if (title === "") {
            titleInput.forceActiveFocus();
            return;
        }
        if (changing) return;
        changing = true;
        kaiki.call("v1/calendar.add", { day: selectedDay, title: title, time: timeInput.text.trim() }, function(res, err) {
            changing = false;
            if (err) {
                status.say("Not added: " + err.message, true);
                return;
            }
            status.say("");
            titleInput.text = "";
            timeInput.text = "";
            loadDay();
            loadMonth();
        });
    }

    onSelectedDayChanged: status.say("")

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

    Component.onCompleted: {
        loadMonth();
        loadDay();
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

    // A button of this panel's bars, a little lower than the hub's.
    component BarButton: SettingButton {
        kaiki: panel.kaiki
        implicitHeight: 26
        padding: 8
        activeFocusOnTab: true
    }

    // Top bar: Vault selector & Pomodoro bar
    RowLayout {
        Layout.fillWidth: true
        spacing: 8

        Text {
            text: "Vault"
            color: panel.kaiki.noteColor
            font.family: panel.kaiki.fontUI
            font.pixelSize: 11
        }

        Repeater {
            // By number: a list read again must not take the keyboard away
            // from a button by making it anew.
            model: panel.kaiki.vaults.length
            delegate: BarButton {
                required property int index
                readonly property var vault: panel.kaiki.vaults[index] || ({ name: "", source: "" })
                label: vault.source === "obsidian" ? "Obsidian: " + vault.name : vault.name
                // An Obsidian vault can share the Local vault's name, so the source is compared too.
                on: !!panel.kaiki.activeVault && panel.kaiki.activeVault.name === vault.name && panel.kaiki.activeVault.source === vault.source
                onClicked: panel.setVault(vault)
            }
        }

        Item { Layout.fillWidth: true }

        Text {
            readonly property var st: panel.kaiki.pomodoro
            text: "󱎫 " + (st.phase || "focus") + " " + panel.formatMMSS(st.remaining_sec) + " (" + (st.sessions_today || 0) + ")"
            color: panel.kaiki.fg0
            font.family: panel.kaiki.fontUI
            font.pixelSize: 11
            font.bold: true
        }

        BarButton {
            label: panel.kaiki.pomodoro.status === "running" ? "Pause" : "Start"
            onClicked: panel.pomodoro("v1/pomodoro.toggle", null)
        }

        Repeater {
            model: [
                { label: "Skip", method: "v1/pomodoro.skip", params: null },
                { label: "Reset", method: "v1/pomodoro.reset", params: null },
                { label: "25/5", method: "v1/pomodoro.preset", params: { focus_min: 25, break_min: 5 } },
                { label: "50/10", method: "v1/pomodoro.preset", params: { focus_min: 50, break_min: 10 } }
            ]
            delegate: BarButton {
                required property var modelData
                label: modelData.label
                onClicked: panel.pomodoro(modelData.method, modelData.params)
            }
        }

        // The lengths, the reminder lead and the vault are settings.
        BarButton {
            label: "Settings"
            onClicked: panel.openSettings()
        }
    }

    // Main split: Month grid (left) + Day items (right)
    RowLayout {
        Layout.fillWidth: true
        Layout.fillHeight: true
        spacing: 14

        // Left: Month grid
        Rectangle {
            id: monthGrid
            Layout.preferredWidth: 330
            Layout.fillHeight: true
            radius: panel.kaiki.corner(10)
            color: panel.kaiki.bg0
            border.width: 1
            border.color: activeFocus ? panel.kaiki.accent1 : panel.kaiki.borderIn
            activeFocusOnTab: true

            Keys.onPressed: function(event) {
                if (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) return;
                switch (panel.kaiki.shortcutKey(event)) {
                case Qt.Key_Left:
                case Qt.Key_H: panel.shiftSelectedDay(-1); break;
                case Qt.Key_Right:
                case Qt.Key_L: panel.shiftSelectedDay(1); break;
                case Qt.Key_Up:
                case Qt.Key_K: panel.shiftSelectedDay(-7); break;
                case Qt.Key_Down:
                case Qt.Key_J: panel.shiftSelectedDay(7); break;
                case Qt.Key_Return:
                case Qt.Key_Enter: if (itemsList.count > 0) itemsList.forceActiveFocus(); break;
                default: return;
                }
                event.accepted = true;
            }

            ColumnLayout {
                anchors.fill: parent
                anchors.margins: 12
                spacing: 8

                RowLayout {
                    Layout.fillWidth: true
                    // Not on the way of Tab: the brackets do the same.
                    BarButton {
                        activeFocusOnTab: false
                        label: "←"
                        onClicked: panel.shiftMonth(-1)
                    }
                    Text {
                        text: panel.viewYear + "-" + panel.pad2(panel.viewMonth)
                        color: panel.kaiki.fg0
                        font.family: panel.kaiki.fontUI
                        font.pixelSize: 13
                        font.bold: true
                        horizontalAlignment: Text.AlignHCenter
                        Layout.fillWidth: true
                    }
                    BarButton {
                        activeFocusOnTab: false
                        label: "→"
                        onClicked: panel.shiftMonth(1)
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
                            color: panel.kaiki.noteColor
                            font.family: panel.kaiki.fontUI
                            font.pixelSize: 11
                        }
                    }

                    Repeater {
                        model: panel.gridCells
                        delegate: Rectangle {
                            id: cell
                            required property int modelData
                            readonly property string isoDay: modelData > 0 ? (panel.viewYear + "-" + panel.pad2(panel.viewMonth) + "-" + panel.pad2(modelData)) : ""
                            readonly property bool isSelected: isoDay !== "" && isoDay === panel.selectedDay
                            readonly property var marker: (modelData > 0 && panel.monthMarkers["" + modelData]) || ({})
                            Layout.fillWidth: true
                            implicitHeight: 36
                            radius: panel.kaiki.corner(7)
                            color: modelData === 0 ? "transparent" : (isSelected ? panel.kaiki.accent1 : panel.kaiki.bg2)

                            Text {
                                visible: cell.modelData > 0
                                anchors.centerIn: parent
                                anchors.verticalCenterOffset: -3
                                text: "" + cell.modelData
                                color: cell.isSelected ? panel.kaiki.accent1Fg : panel.kaiki.fg0
                                font.family: panel.kaiki.fontUI
                                font.pixelSize: 11
                                font.bold: cell.isSelected
                            }

                            Rectangle {
                                visible: cell.marker.events > 0 || cell.marker.tasks > 0 || cell.marker.pending > 0
                                width: 5; height: 5; radius: 2.5
                                anchors.horizontalCenter: parent.horizontalCenter
                                anchors.bottom: parent.bottom
                                anchors.bottomMargin: 4
                                color: cell.isSelected ? panel.kaiki.accent1Fg : (cell.marker.pending > 0 ? panel.kaiki.warn : panel.kaiki.ok)
                            }

                            SettingFocusRing {
                                kaiki: panel.kaiki
                                visible: cell.isSelected && monthGrid.activeFocus
                                onAccent: true
                            }

                            MouseArea {
                                enabled: cell.modelData > 0
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    monthGrid.forceActiveFocus();
                                    panel.selectedDay = cell.isoDay;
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
                    color: panel.kaiki.fg0
                    font.family: panel.kaiki.fontUI
                    font.pixelSize: 13
                    font.bold: true
                    Layout.fillWidth: true
                }
                Text {
                    text: panel.dayItems.length + (panel.dayItems.length === 1 ? " item" : " items")
                    color: panel.kaiki.noteColor
                    font.family: panel.kaiki.fontUI
                    font.pixelSize: 11
                }
            }

            SettingList {
                id: itemsList
                Layout.fillWidth: true
                Layout.fillHeight: true
                kaiki: panel.kaiki
                activeFocusOnTab: count > 0
                model: panel.dayItems
                emptyText: "Nothing on this day. A adds a task."
                onActivated: function(row) { panel.changeItem("v1/calendar.toggle", row); }
                onRemoveAsked: function(row) { status.say("Press Delete or ✕ again to delete “" + row.title + "” from the note · Esc cancel"); }
                onRemoveRequested: function(row) { panel.changeItem("v1/calendar.delete", row); }
                // The question went unanswered.
                onRemoveArmedChanged: if (removeArmed < 0 && !status.isError) status.say("")

                delegate: PanelRow {
                    id: itemRow
                    required property var modelData
                    required property int index
                    function take() {
                        itemsList.currentIndex = index;
                        itemsList.forceActiveFocus();
                    }
                    kaiki: panel.kaiki
                    current: ListView.isCurrentItem && itemsList.activeFocus
                    width: ListView.view.width
                    height: 38
                    onClicked: take()

                    RowLayout {
                        anchors.fill: parent
                        anchors.leftMargin: 9
                        anchors.rightMargin: 9
                        spacing: 8

                        Rectangle {
                            implicitWidth: 20
                            implicitHeight: 20
                            radius: panel.kaiki.corner(5)
                            color: itemRow.modelData.done ? panel.kaiki.ok : panel.kaiki.bg2
                            border.width: 1
                            border.color: panel.kaiki.borderIn
                            Text {
                                anchors.centerIn: parent
                                text: itemRow.modelData.done ? "✓" : ""
                                color: panel.kaiki.okFg
                                font.bold: true
                                font.pixelSize: 11
                            }
                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
                                onClicked: {
                                    itemRow.take();
                                    panel.changeItem("v1/calendar.toggle", itemRow.modelData);
                                }
                            }
                        }

                        Text {
                            visible: !!itemRow.modelData.time_str
                            textFormat: Text.PlainText
                            text: itemRow.modelData.time_str || ""
                            color: panel.kaiki.accent1
                            font.family: panel.kaiki.fontUI
                            font.pixelSize: 11
                            font.bold: true
                        }

                        Text {
                            textFormat: Text.PlainText
                            text: itemRow.modelData.title || ""
                            color: itemRow.modelData.done ? panel.kaiki.noteColor : panel.kaiki.fg0
                            font.family: panel.kaiki.fontUI
                            font.pixelSize: 12
                            font.strikeout: !!itemRow.modelData.done
                            elide: Text.ElideRight
                            Layout.fillWidth: true
                        }

                        PanelCross {
                            kaiki: panel.kaiki
                            asking: itemsList.removeArmed === itemRow.index
                            askText: "Delete?"
                            onClicked: {
                                itemRow.take();
                                itemsList.askRemove(itemRow.index, itemRow.modelData);
                            }
                        }
                    }
                }
            }

            // Quick add row. Escape goes back to the month and keeps the text.
            RowLayout {
                Layout.fillWidth: true
                spacing: 8

                PanelField {
                    id: timeInput
                    Layout.preferredWidth: 80
                    kaiki: panel.kaiki
                    placeholderText: "HH:MM"
                    claimsEscape: true
                    onEscaped: monthGrid.forceActiveFocus()
                    onAccepted: panel.addItem()
                }

                PanelField {
                    id: titleInput
                    Layout.fillWidth: true
                    kaiki: panel.kaiki
                    placeholderText: "New task or time block"
                    claimsEscape: true
                    onEscaped: monthGrid.forceActiveFocus()
                    onAccepted: panel.addItem()
                }

                BarButton {
                    Layout.preferredHeight: titleInput.implicitHeight
                    Layout.preferredWidth: 68
                    label: "Add"
                    on: true
                    onClicked: panel.addItem()
                }
            }
        }
    }

    PanelStatus {
        id: status
        Layout.fillWidth: true
        kaiki: panel.kaiki
        hint: timeInput.activeFocus || titleInput.activeFocus ? "Enter add · Tab next · Esc back to the month"
            : itemsList.activeFocus ? "↑↓ select · Enter done or not · Delete delete · Tab next · Esc close"
            : monthGrid.activeFocus ? "Arrows day · [ ] month · T today · Enter tasks · A add · Space timer · S settings · Tab next · Esc close"
            : "Enter press · Tab next · A add · T today · Esc close"
    }
}
