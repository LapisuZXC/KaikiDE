import QtQuick
import Quickshell
import Quickshell.Wayland

PanelWindow {
    id: win

    required property var kaiki

    readonly property var clockCfg: (kaiki && kaiki.overlayConfig && kaiki.overlayConfig.clock)
        ? kaiki.overlayConfig.clock
        : ({ enabled: false, style: "stacked", position: "top-right", size: "M" })
    readonly property string styleName: clockCfg.style || "stacked"
    readonly property string posName: clockCfg.position || "top-right"
    readonly property string sizeName: clockCfg.size || "M"
    readonly property string clockFont: (kaiki && kaiki.themeClock && kaiki.themeClock.font)
        ? kaiki.themeClock.font
        : (kaiki ? kaiki.fontMono : "JetBrainsMono Nerd Font")
    readonly property string cjkFont: kaiki ? kaiki.fontCJK : "Noto Sans CJK JP"
    readonly property real sizeScale: sizeName === "S" ? 0.78 : (sizeName === "L" ? 1.24 : 1.0)
    readonly property int baseWidth: styleName === "outline" ? 440
        : (styleName === "editorial" ? 430
        : (styleName === "cyber" ? 420
        : (styleName === "analog" ? 260
        : (styleName === "japanese" ? 410 : 320))))
    readonly property int baseHeight: styleName === "outline" ? 200
        : (styleName === "editorial" ? 195
        : (styleName === "cyber" ? 175
        : (styleName === "analog" ? 295
        : (styleName === "japanese" ? 210 : 290))))
    readonly property color shadowColor: (kaiki && kaiki.themeVariant === "light")
        ? Qt.rgba(0, 0, 0, 0.23)
        : Qt.rgba(0, 0, 0, 0.54)

    // Only these two draw seconds; the others wake once a minute, on the minute.
    readonly property bool showsSeconds: styleName === "cyber" || styleName === "analog"
    readonly property date nowDate: clock.date
    onNowDateChanged: requestCanvasRepaints()

    SystemClock {
        id: clock
        // Off for a moment after a wake-up: turning on reads the time anew.
        property bool rereading: false
        precision: win.showsSeconds ? SystemClock.Seconds : SystemClock.Minutes
        enabled: win.visible && !rereading
    }

    function rereadTime() {
        clock.rereading = true;
        clock.rereading = false;
    }

    function pad2(n) {
        return n < 10 ? ("0" + n) : String(n);
    }

    function formattedDate(d) {
        var days = ["SUNDAY", "MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY"];
        var months = ["JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"];
        return days[d.getDay()] + " · " + pad2(d.getDate()) + " " + months[d.getMonth()];
    }

    function jpWeekday(d) {
        var days = ["日曜日", "月曜日", "火曜日", "水曜日", "木曜日", "金曜日", "土曜日"];
        return days[d.getDay()];
    }

    function jpMonthDay(d) {
        return pad2(d.getMonth() + 1) + "月" + pad2(d.getDate()) + "日";
    }

    function requestCanvasRepaints() {
        if (outlineCanvas.visible) {
            outlineCanvas.requestPaint();
        }
        if (analogCanvas.visible) {
            analogCanvas.requestPaint();
        }
    }

    visible: !!(clockCfg && clockCfg.enabled)
    color: "transparent"
    exclusionMode: ExclusionMode.Ignore
    WlrLayershell.namespace: "desktop-clock"
    WlrLayershell.layer: WlrLayer.Bottom
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    mask: Region {}

    anchors {
        top: posName === "top-left" || posName === "top-center" || posName === "top-right"
        bottom: posName === "bottom-left" || posName === "bottom-right"
        left: posName === "top-left" || posName === "bottom-left"
        right: posName === "top-right" || posName === "bottom-right"
    }

    margins {
        top: (posName === "top-left" || posName === "top-center" || posName === "top-right") ? 54 : 0
        left: (posName === "top-left" || posName === "bottom-left") ? 36 : 0
        right: (posName === "top-right" || posName === "bottom-right") ? 36 : 0
        bottom: posName === "bottom-left" ? 38 : (posName === "bottom-right" ? 118 : 0)
    }

    implicitWidth: Math.max(1, Math.round(baseWidth * sizeScale))
    implicitHeight: Math.max(1, Math.round(baseHeight * sizeScale))

    onStyleNameChanged: requestCanvasRepaints()
    onSizeNameChanged: requestCanvasRepaints()
    onVisibleChanged: {
        if (visible) requestCanvasRepaints();
    }

    Connections {
        target: win.kaiki
        function onFg0Changed() { win.requestCanvasRepaints(); }
        function onFg1Changed() { win.requestCanvasRepaints(); }
        function onAccent1Changed() { win.requestCanvasRepaints(); }
        function onAccent2Changed() { win.requestCanvasRepaints(); }
        function onBg0Changed() { win.requestCanvasRepaints(); }
        function onThemeVariantChanged() { win.requestCanvasRepaints(); }
        function onFontMonoChanged() { win.requestCanvasRepaints(); }
        function onThemeClockChanged() { win.requestCanvasRepaints(); }
        // The clock's timer stood still while the machine slept.
        function onEventReceived(topic, eventType) {
            if (topic === "desktop" && eventType === "resumed") win.rereadTime();
        }
    }

    Item {
        id: stage
        width: win.baseWidth
        height: win.baseHeight
        anchors.centerIn: parent
        scale: win.sizeScale
        transformOrigin: Item.Center

        // 1. Poster Stack
        Item {
            anchors.fill: parent
            visible: win.styleName === "stacked"

            Rectangle {
                x: 24
                y: 26
                width: 6
                height: 204
                radius: 3
                gradient: Gradient {
                    GradientStop { position: 0.0; color: win.kaiki.accent1 }
                    GradientStop { position: 1.0; color: win.kaiki.accent2 }
                }
            }

            Text {
                x: 52
                y: 12
                text: win.pad2(win.nowDate.getHours())
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 104
                font.bold: true
            }
            Text {
                x: 52
                y: 9
                text: win.pad2(win.nowDate.getHours())
                color: win.kaiki.fg0
                font.family: win.clockFont
                font.pixelSize: 104
                font.bold: true
            }

            Text {
                x: 52
                y: 116
                text: win.pad2(win.nowDate.getMinutes())
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 104
                font.bold: true
            }
            Text {
                x: 52
                y: 113
                text: win.pad2(win.nowDate.getMinutes())
                color: win.kaiki.accent1
                font.family: win.clockFont
                font.pixelSize: 104
                font.bold: true
            }

            Text {
                x: 28
                y: 250
                text: win.formattedDate(win.nowDate)
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 15
                font.bold: true
            }
            Text {
                x: 28
                y: 248
                text: win.formattedDate(win.nowDate)
                color: win.kaiki.fg1
                font.family: win.clockFont
                font.pixelSize: 15
                font.bold: true
            }
        }

        // 2. Neon Outline
        Item {
            anchors.fill: parent
            visible: win.styleName === "outline"

            Canvas {
                id: outlineCanvas
                anchors.fill: parent
                visible: win.styleName === "outline"
                onPaint: {
                    var ctx = getContext("2d");
                    ctx.clearRect(0, 0, width, height);
                    var text = win.pad2(win.nowDate.getHours()) + ":" + win.pad2(win.nowDate.getMinutes());
                    ctx.font = "bold 114px '" + win.clockFont.replace(/'/g, "") + "'";
                    ctx.textAlign = "center";
                    ctx.textBaseline = "middle";

                    ctx.lineWidth = 4.5;
                    ctx.strokeStyle = win.shadowColor;
                    ctx.strokeText(text, width / 2, 82);

                    var grad = ctx.createLinearGradient(width * 0.2, 20, width * 0.8, 120);
                    grad.addColorStop(0.0, win.kaiki.accent1);
                    grad.addColorStop(1.0, win.kaiki.accent2);

                    ctx.fillStyle = Qt.rgba(win.kaiki.fg0.r, win.kaiki.fg0.g, win.kaiki.fg0.b, 0.11);
                    ctx.fillText(text, width / 2, 79);

                    ctx.lineWidth = 2.6;
                    ctx.strokeStyle = grad;
                    ctx.strokeText(text, width / 2, 79);
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 156
                text: win.formattedDate(win.nowDate)
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 15
                font.bold: true
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 154
                text: win.formattedDate(win.nowDate)
                color: win.kaiki.fg0
                font.family: win.clockFont
                font.pixelSize: 15
                font.bold: true
            }
        }

        // 3. Editorial
        Item {
            anchors.fill: parent
            visible: win.styleName === "editorial"

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 22
                text: win.pad2(win.nowDate.getHours()) + ":" + win.pad2(win.nowDate.getMinutes())
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 98
                font.bold: true
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 19
                text: win.pad2(win.nowDate.getHours()) + ":" + win.pad2(win.nowDate.getMinutes())
                color: win.kaiki.fg0
                font.family: win.clockFont
                font.pixelSize: 98
                font.bold: true
            }

            Rectangle {
                x: 44
                y: 132
                width: parent.width - 88
                height: 3
                radius: 1.5
                color: win.kaiki.accent1
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 152
                text: win.formattedDate(win.nowDate)
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 15
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 150
                text: win.formattedDate(win.nowDate)
                color: win.kaiki.fg1
                font.family: win.clockFont
                font.pixelSize: 15
            }
        }

        // 4. Cyber HUD
        Item {
            anchors.fill: parent
            visible: win.styleName === "cyber"

            Rectangle {
                x: 10
                y: 12
                width: parent.width - 20
                height: parent.height - 24
                radius: Math.max(8, Math.min(win.kaiki.uiRadius, 14))
                color: Qt.rgba(win.kaiki.bg0.r, win.kaiki.bg0.g, win.kaiki.bg0.b, 0.62)
                border.width: 1.6
                border.color: win.kaiki.accent1
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 28
                text: win.pad2(win.nowDate.getHours()) + ":" + win.pad2(win.nowDate.getMinutes()) + ":" + win.pad2(win.nowDate.getSeconds())
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 64
                font.bold: true
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 26
                text: win.pad2(win.nowDate.getHours()) + ":" + win.pad2(win.nowDate.getMinutes()) + ":" + win.pad2(win.nowDate.getSeconds())
                color: win.kaiki.fg0
                font.family: win.clockFont
                font.pixelSize: 64
                font.bold: true
            }

            Rectangle {
                id: secTrack
                x: 32
                y: 112
                width: parent.width - 64
                height: 7
                radius: 3.5
                color: Qt.rgba(win.kaiki.fg0.r, win.kaiki.fg0.g, win.kaiki.fg0.b, 0.18)

                Rectangle {
                    width: Math.max(height, secTrack.width * (win.nowDate.getSeconds() / 60.0))
                    height: secTrack.height
                    radius: secTrack.radius
                    gradient: Gradient {
                        orientation: Gradient.Horizontal
                        GradientStop { position: 0.0; color: win.kaiki.accent1 }
                        GradientStop { position: 1.0; color: win.kaiki.accent2 }
                    }
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 133
                text: win.formattedDate(win.nowDate)
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 13
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 131
                text: win.formattedDate(win.nowDate)
                color: win.kaiki.fg0
                font.family: win.clockFont
                font.pixelSize: 13
            }
        }

        // 5. Analog Dial
        Item {
            anchors.fill: parent
            visible: win.styleName === "analog"

            Canvas {
                id: analogCanvas
                x: 0
                y: 0
                width: parent.width
                height: 244
                visible: win.styleName === "analog"
                onPaint: {
                    var ctx = getContext("2d");
                    ctx.clearRect(0, 0, width, height);
                    var cx = width / 2;
                    var cy = 122;
                    var radius = 98;

                    ctx.beginPath();
                    ctx.arc(cx, cy, radius, 0, Math.PI * 2);
                    ctx.fillStyle = Qt.rgba(win.kaiki.bg0.r, win.kaiki.bg0.g, win.kaiki.bg0.b, 0.52);
                    ctx.fill();
                    ctx.lineWidth = 2.4;
                    ctx.strokeStyle = Qt.rgba(win.kaiki.fg0.r, win.kaiki.fg0.g, win.kaiki.fg0.b, 0.72);
                    ctx.stroke();

                    ctx.lineCap = "round";
                    for (var i = 0; i < 12; i++) {
                        var ang = -Math.PI / 2 + i * (Math.PI / 6);
                        var inner = (i % 3 === 0) ? (radius - 16) : (radius - 10);
                        ctx.beginPath();
                        ctx.moveTo(cx + Math.cos(ang) * inner, cy + Math.sin(ang) * inner);
                        ctx.lineTo(cx + Math.cos(ang) * (radius - 4), cy + Math.sin(ang) * (radius - 4));
                        ctx.lineWidth = (i % 3 === 0) ? 2.8 : 1.6;
                        ctx.strokeStyle = win.kaiki.fg0;
                        ctx.stroke();
                    }

                    var sec = win.nowDate.getSeconds();
                    var minute = win.nowDate.getMinutes() + sec / 60.0;
                    var hour = (win.nowDate.getHours() % 12) + minute / 60.0;

                    var hourAng = -Math.PI / 2 + hour * (Math.PI / 6);
                    ctx.beginPath();
                    ctx.moveTo(cx, cy);
                    ctx.lineTo(cx + Math.cos(hourAng) * (radius * 0.52), cy + Math.sin(hourAng) * (radius * 0.52));
                    ctx.lineWidth = 4.6;
                    ctx.strokeStyle = win.kaiki.fg0;
                    ctx.stroke();

                    var minAng = -Math.PI / 2 + minute * (Math.PI / 30);
                    ctx.beginPath();
                    ctx.moveTo(cx, cy);
                    ctx.lineTo(cx + Math.cos(minAng) * (radius * 0.74), cy + Math.sin(minAng) * (radius * 0.74));
                    ctx.lineWidth = 3.0;
                    ctx.strokeStyle = win.kaiki.accent2;
                    ctx.stroke();

                    var secAng = -Math.PI / 2 + sec * (Math.PI / 30);
                    ctx.beginPath();
                    ctx.moveTo(cx - Math.cos(secAng) * 14, cy - Math.sin(secAng) * 14);
                    ctx.lineTo(cx + Math.cos(secAng) * (radius * 0.82), cy + Math.sin(secAng) * (radius * 0.82));
                    ctx.lineWidth = 1.6;
                    ctx.strokeStyle = win.kaiki.accent1;
                    ctx.stroke();

                    ctx.beginPath();
                    ctx.arc(cx, cy, 5.0, 0, Math.PI * 2);
                    ctx.fillStyle = win.kaiki.accent1;
                    ctx.fill();
                }
            }

            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 254
                text: win.formattedDate(win.nowDate)
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 14
                font.bold: true
            }
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                y: 252
                text: win.formattedDate(win.nowDate)
                color: win.kaiki.fg0
                font.family: win.clockFont
                font.pixelSize: 14
                font.bold: true
            }
        }

        // 6. Kanji Minimal
        Item {
            anchors.fill: parent
            visible: win.styleName === "japanese"

            Text {
                x: 24
                y: 28
                text: win.pad2(win.nowDate.getHours()) + ":" + win.pad2(win.nowDate.getMinutes())
                color: win.shadowColor
                font.family: win.clockFont
                font.pixelSize: 90
                font.bold: true
            }
            Text {
                x: 24
                y: 25
                text: win.pad2(win.nowDate.getHours()) + ":" + win.pad2(win.nowDate.getMinutes())
                color: win.kaiki.fg0
                font.family: win.clockFont
                font.pixelSize: 90
                font.bold: true
            }

            Text {
                x: 28
                y: 144
                text: win.jpMonthDay(win.nowDate)
                color: win.shadowColor
                font.family: win.cjkFont
                font.pixelSize: 17
            }
            Text {
                x: 28
                y: 142
                text: win.jpMonthDay(win.nowDate)
                color: win.kaiki.accent1
                font.family: win.cjkFont
                font.pixelSize: 17
            }

            Rectangle {
                x: parent.width - 92
                y: 28
                width: 3.5
                height: parent.height - 56
                radius: 1.5
                color: win.kaiki.accent1
            }

            Column {
                x: parent.width - 76
                y: 44
                spacing: 4

                Repeater {
                    model: win.jpWeekday(win.nowDate).split("")
                    delegate: Item {
                        required property string modelData
                        width: 28
                        height: 28

                        Text {
                            x: 0
                            y: 2
                            text: modelData
                            color: win.shadowColor
                            font.family: win.cjkFont
                            font.pixelSize: 22
                        }
                        Text {
                            x: 0
                            y: 0
                            text: modelData
                            color: win.kaiki.fg0
                            font.family: win.cjkFont
                            font.pixelSize: 22
                        }
                    }
                }
            }
        }
    }
}
