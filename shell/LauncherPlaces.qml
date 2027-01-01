import QtQuick

// Where the eyes of the launcher are, on a 1920×1080 screen, set by hand: a
// grid would be a menu, chance would put two eyes into one place. Each row is
// x, y, width, tilt and, for an application, how wide the lids part.
QtObject {
    id: places

    // The applications, in the order they are filled: the first is the centre.
    readonly property var apps: [
        [960, 520, 300, -2, 0.46], [560, 330, 230, -9, 0.44], [1395, 372, 250, 8, 0.42], [1322, 700, 200, -7, 0.45], [602, 712, 260, 6, 0.40],
        [905, 222, 190, 4, 0.44], [318, 520, 180, -14, 0.44], [1640, 560, 190, 11, 0.45], [372, 800, 160, 9, 0.42], [960, 832, 210, -4, 0.40],
        [1195, 190, 160, -11, 0.45], [1580, 800, 170, -5, 0.44], [300, 262, 170, 12, 0.42], [1652, 240, 160, -6, 0.43]
    ]
    // The ones that only watch.
    readonly property var small: [
        [735, 180, 70, 8], [715, 455, 58, -18], [1175, 330, 64, 14], [430, 430, 54, -8], [470, 610, 74, 12], [800, 690, 61, -6],
        [1130, 690, 70, 18], [1500, 520, 58, -12], [1470, 640, 48, 6], [1240, 560, 54, -20], [170, 390, 67, 10], [180, 650, 61, -12],
        [230, 900, 48, 6], [560, 900, 67, -9], [745, 890, 51, 14], [1180, 900, 64, -6], [1400, 900, 54, 10], [1770, 700, 67, -10],
        [1790, 400, 58, 14], [1500, 190, 48, -8], [1040, 120, 48, 6], [440, 170, 51, -14], [690, 570, 45, 10], [1420, 235, 42, 0]
    ]
    // Shut until you linger on something; then the nearest ones peek.
    readonly property var shy: [
        [790, 350, 54, -10], [1140, 430, 61, 12], [770, 610, 51, 16], [1180, 620, 54, -14], [420, 270, 48, 8], [690, 270, 51, -16],
        [1240, 290, 48, 10], [1540, 330, 54, -8], [1200, 760, 54, 12], [1440, 760, 48, -10], [470, 720, 48, -8], [730, 770, 58, 10],
        [440, 560, 51, 14], [200, 470, 48, -12], [1510, 610, 51, 10], [1750, 500, 54, -14], [500, 830, 48, 12], [240, 760, 51, -8],
        [1090, 790, 51, 8], [1460, 850, 48, -12], [1060, 250, 48, -6], [780, 260, 45, 12], [180, 320, 48, 8], [1760, 290, 48, -10]
    ]

    // The pages share these places mirrored, so that each has an outline of
    // its own and one knows which page this is without reading.
    function on(place, outline) {
        let flipX = outline === 1 || outline === 3, flipY = outline >= 2;
        return { x: flipX ? 1920 - place[0] : place[0], y: flipY ? 1040 - place[1] : place[1], tilt: flipX !== flipY ? -place[3] : place[3] };
    }
}
